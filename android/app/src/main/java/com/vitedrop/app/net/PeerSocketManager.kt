package com.vitedrop.app.net

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import androidx.core.app.NotificationCompat
import com.vitedrop.app.R
import com.vitedrop.app.data.IncomingItem
import com.vitedrop.app.data.PairedPC
import com.vitedrop.app.data.PairingStore
import com.vitedrop.app.ui.FileOpenHelper
import com.vitedrop.app.ui.MainActivity
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.net.URLEncoder
import java.util.Collections
import java.util.LinkedHashSet
import java.util.concurrent.atomic.AtomicBoolean

object PeerSocketManager {
    private const val CHANNEL_ID = "vitedrop_incoming"
    private const val MIN_BACKOFF_MS = 2000L
    private const val MAX_BACKOFF_MS = 15000L

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val mainHandler = Handler(Looper.getMainLooper())
    private val connecting = AtomicBoolean(false)
    private val seenEventIds: MutableSet<String> = Collections.synchronizedSet(LinkedHashSet())

    @Volatile
    private var socket: WebSocket? = null

    @Volatile
    private var activeEndpoint: String? = null

    @Volatile
    private var reconnectDelayMs: Long = MIN_BACKOFF_MS

    @Volatile
    private var reconnectScheduled: Runnable? = null

    @Volatile
    private var autoReconnect: Boolean = true

    @Volatile
    var connected: Boolean = false
        private set

    @Volatile
    var latencyMs: Long = 0L
        private set

    @Volatile
    var onStatusChanged: ((Boolean, Long, PairedPC?) -> Unit)? = null

    fun ensureConnected(context: Context, force: Boolean = false) {
        val appCtx = context.applicationContext
        autoReconnect = true
        createChannel(appCtx)
        cancelScheduledReconnect()

        val store = PairingStore(appCtx)
        val cached = store.getPairedPC()
        if (cached == null) {
            connected = false
            activeEndpoint = null
            mainHandler.post { onStatusChanged?.invoke(false, 0L, null) }
            return
        }

        val endpointKey = "${cached.ip}:${cached.port}:${cached.token}"
        if (!force && connected && activeEndpoint == endpointKey && socket != null) {
            mainHandler.post { onStatusChanged?.invoke(true, latencyMs, cached) }
            return
        }

        if (!force && !connecting.compareAndSet(false, true)) {
            return
        }
        if (force) {
            connecting.set(true)
            reconnectDelayMs = MIN_BACKOFF_MS
        }

        scope.launch {
            try {
                val resolved = DiscoveryClient.resolvePC(store)
                if (resolved == null) {
                    connected = false
                    activeEndpoint = null
                    connecting.set(false)
                    mainHandler.post { onStatusChanged?.invoke(false, 0L, store.getPairedPC()) }
                    scheduleReconnect(appCtx)
                    return@launch
                }
                latencyMs = resolved.latencyMs
                openSocket(appCtx, store, resolved.pc)
            } catch (_: Exception) {
                connected = false
                activeEndpoint = null
                connecting.set(false)
                mainHandler.post { onStatusChanged?.invoke(false, 0L, store.getPairedPC()) }
                scheduleReconnect(appCtx)
            }
        }
    }

    fun disconnect() {
        autoReconnect = false
        cancelScheduledReconnect()
        socket?.close(1000, "manual")
        socket = null
        activeEndpoint = null
        connected = false
        connecting.set(false)
    }

    private fun cancelScheduledReconnect() {
        reconnectScheduled?.let { mainHandler.removeCallbacks(it) }
        reconnectScheduled = null
    }

    private fun scheduleReconnect(context: Context) {
        if (!autoReconnect) return
        if (PairingStore(context).getPairedPC() == null) return
        cancelScheduledReconnect()
        val delay = reconnectDelayMs
        reconnectDelayMs = (reconnectDelayMs * 2).coerceAtMost(MAX_BACKOFF_MS)
        val task = Runnable { ensureConnected(context) }
        reconnectScheduled = task
        mainHandler.postDelayed(task, delay)
    }

    private fun openSocket(context: Context, store: PairingStore, pc: PairedPC) {
        val prev = socket
        socket = null
        prev?.close(1000, "replace")

        val endpointKey = "${pc.ip}:${pc.port}:${pc.token}"
        val device = URLEncoder.encode(Build.MODEL ?: "Android", "UTF-8")
        val url = "ws://${pc.ip}:${pc.port}/api/ws?token=${pc.token}&device=$device"
        val req = Request.Builder().url(url).build()

        lateinit var newSocket: WebSocket
        newSocket = TransferClient.httpClient.newWebSocket(req, object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (socket !== newSocket) {
                    webSocket.close(1000, "stale")
                    return
                }
                connected = true
                activeEndpoint = endpointKey
                connecting.set(false)
                reconnectDelayMs = MIN_BACKOFF_MS
                cancelScheduledReconnect()
                mainHandler.post { onStatusChanged?.invoke(true, latencyMs, pc) }
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                if (socket !== newSocket) return
                handleIncomingEvent(context, store, pc, text)
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                if (socket !== newSocket) return
                connected = false
                activeEndpoint = null
                connecting.set(false)
                mainHandler.post { onStatusChanged?.invoke(false, 0L, store.getPairedPC()) }
                scheduleReconnect(context)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                if (socket !== newSocket) return
                connected = false
                activeEndpoint = null
                connecting.set(false)
                mainHandler.post { onStatusChanged?.invoke(false, 0L, store.getPairedPC()) }
                scheduleReconnect(context)
            }
        })
        socket = newSocket
    }

    private fun markEventSeen(id: String): Boolean {
        if (id.isBlank()) return true
        synchronized(seenEventIds) {
            if (!seenEventIds.add(id)) return false
            if (seenEventIds.size > 200) {
                val it = seenEventIds.iterator()
                if (it.hasNext()) {
                    it.next()
                    it.remove()
                }
            }
            return true
        }
    }

    private fun handleIncomingEvent(context: Context, store: PairingStore, pc: PairedPC, raw: String) {
        runCatching {
            val obj = JSONObject(raw)
            val id = obj.optString("id")
            if (!markEventSeen(id)) return

            when (obj.optString("type")) {
                "text" -> {
                    val text = obj.optString("text")
                    mainHandler.post {
                        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                        cm.setPrimaryClip(ClipData.newPlainText("ViteDrop", text))
                    }
                    store.addIncoming(
                        IncomingItem(
                            id = id,
                            kind = "text",
                            title = text,
                            meta = "Copied from ${pc.deviceName}",
                            text = text
                        )
                    )
                    notifyIncoming(context, "Text from ${pc.deviceName}", text)
                }

                "file_offer" -> {
                    val fileName = obj.getString("fileName")
                    val mimeType = obj.optString("mimeType", "application/octet-stream")
                    val downloadUrl = obj.getString("downloadUrl")
                    val sizeBytes = obj.optLong("fileSize", 0L)
                    scope.launch {
                        try {
                            val res = TransferClient.downloadOutbound(
                                context = context,
                                pc = pc,
                                id = id,
                                fileName = fileName,
                                mimeType = mimeType,
                                downloadUrl = downloadUrl,
                                expectedSize = sizeBytes
                            ) { prog ->
                                TransferProgressBus.emit(
                                    LiveProgress(
                                        active = true,
                                        direction = "in",
                                        fileName = prog.fileName,
                                        bytesDone = prog.bytesSent,
                                        totalBytes = prog.totalBytes,
                                        percent = prog.percent,
                                        speedMBs = prog.speedMBs
                                    )
                                )
                            }
                            res.onSuccess { saved ->
                                val where = "Saved to ${saved.relativePath}"
                                store.addIncoming(
                                    IncomingItem(
                                        id = id,
                                        kind = "file",
                                        title = fileName,
                                        meta = "${formatSize(sizeBytes)} • $where",
                                        uriString = saved.uri.toString(),
                                        mimeType = saved.mimeType,
                                        relativePath = saved.relativePath
                                    )
                                )
                                notifyIncoming(context, "Received $fileName", where, saved.uri, saved.mimeType, saved.relativePath)
                            }
                        } finally {
                            mainHandler.postDelayed({ TransferProgressBus.clear() }, 1200L)
                        }
                    }
                }
            }
        }
    }

    private fun createChannel(context: Context) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "ViteDrop Incoming", NotificationManager.IMPORTANCE_HIGH)
            )
        }
    }

    private fun notifyIncoming(
        context: Context,
        title: String,
        message: String,
        fileUri: Uri? = null,
        mimeType: String? = null,
        relativePath: String = "Download/ViteDrop"
    ) {
        val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val notifId = (System.currentTimeMillis() and 0x7FFF).toInt()
        val builder = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vitedrop_small)
            .setContentTitle(title)
            .setContentText(message)
            .setAutoCancel(true)

        if (fileUri != null) {
            val viewIntent = FileOpenHelper.buildViewFileIntent(fileUri, mimeType ?: "*/*")
            val folderIntent = FileOpenHelper.buildOpenFolderIntent(relativePath)
            val primaryIntent = if (viewIntent.resolveActivity(context.packageManager) != null) {
                viewIntent
            } else {
                folderIntent
            }
            val contentPI = PendingIntent.getActivity(
                context,
                notifId,
                primaryIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            val folderPI = PendingIntent.getActivity(
                context,
                notifId + 10000,
                folderIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            builder.setContentIntent(contentPI)
            builder.addAction(0, "Open Folder", folderPI)
        } else {
            val appIntent = Intent(context, MainActivity::class.java).apply {
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            }
            val contentPI = PendingIntent.getActivity(
                context,
                notifId,
                appIntent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
            builder.setContentIntent(contentPI)
        }

        nm.notify(notifId, builder.build())
    }

    private fun formatSize(bytes: Long): String {
        if (bytes < 1024) return "$bytes B"
        if (bytes < 1024 * 1024) return "%.1f KB".format(bytes / 1024.0)
        return "%.1f MB".format(bytes / (1024.0 * 1024.0))
    }
}
