package com.vitedrop.app.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import com.vitedrop.app.R
import com.vitedrop.app.data.PairingStore
import com.vitedrop.app.net.DiscoveryClient
import com.vitedrop.app.net.LiveProgress
import com.vitedrop.app.net.TransferClient
import com.vitedrop.app.net.TransferProgressBus
import com.vitedrop.app.ui.MainActivity
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.util.Locale

class TransferForegroundService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        createChannel()

        // ALWAYS call startForeground immediately before any early return to avoid
        // ForegroundServiceDidNotStartInTimeException crashes on Android 12–16.
        val uris = ShareIntentHelper.extractSharedUris(intent)
        val initialText = if (uris.isEmpty()) "No files found" else "Connecting to Windows 11 PC…"
        val initialNotif = buildProgressNotif("ViteDrop Transfer", initialText, 0, true)
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(NOTIF_ID, initialNotif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
            } else {
                startForeground(NOTIF_ID, initialNotif)
            }
        }

        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if (uris.isEmpty()) {
            TransferProgressBus.emit(
                LiveProgress(
                    active = false,
                    direction = "out",
                    fileName = "Nothing to send",
                    bytesDone = 0L,
                    totalBytes = 0L,
                    percent = 0,
                    speedMBs = 0.0,
                    status = "error",
                    message = "Could not read shared file URI"
                )
            )
            postDoneNotif(nm, "ViteDrop transfer failed", "Could not read shared file.")
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf(startId)
            return START_NOT_STICKY
        }

        scope.launch {
            try {
                val store = PairingStore(applicationContext)
                val resolved = DiscoveryClient.resolvePC(store)
                if (resolved == null) {
                    val msg = "PC not reachable on Wi-Fi. Open ViteDrop or Pair QR."
                    TransferProgressBus.emit(
                        LiveProgress(
                            active = false,
                            direction = "out",
                            fileName = "${uris.size} item(s)",
                            bytesDone = 0L,
                            totalBytes = 0L,
                            percent = 0,
                            speedMBs = 0.0,
                            status = "error",
                            message = msg,
                            itemTotal = uris.size
                        )
                    )
                    postDoneNotif(nm, "ViteDrop transfer failed", msg)
                    return@launch
                }

                val pc = resolved.pc
                var okCount = 0
                var failMsg: String? = null

                uris.forEachIndexed { index, uri ->
                    val res = TransferClient.sendFile(applicationContext, pc, uri) { prog ->
                        val title = if (uris.size > 1) {
                            "Sending ${index + 1}/${uris.size}: ${prog.fileName}"
                        } else {
                            "Sending ${prog.fileName}"
                        }
                        val sub = formatProgressSubtitle(prog.speedMBs, prog.percent)
                        nm.notify(NOTIF_ID, buildProgressNotif(title, sub, prog.percent, false))
                        TransferProgressBus.emit(
                            LiveProgress(
                                active = true,
                                direction = "out",
                                fileName = prog.fileName,
                                bytesDone = prog.bytesSent,
                                totalBytes = prog.totalBytes,
                                percent = prog.percent,
                                speedMBs = prog.speedMBs,
                                status = "running",
                                itemIndex = index + 1,
                                itemTotal = uris.size
                            )
                        )
                    }
                    res.onSuccess { okCount++ }
                        .onFailure { failMsg = it.message ?: "Transfer error" }
                }

                if (failMsg == null) {
                    val msg = "Sent $okCount item(s) to ${pc.deviceName}"
                    TransferProgressBus.emit(
                        LiveProgress(
                            active = false,
                            direction = "out",
                            fileName = "$okCount item(s) sent",
                            bytesDone = 1L,
                            totalBytes = 1L,
                            percent = 100,
                            speedMBs = 0.0,
                            status = "done",
                            message = msg,
                            itemIndex = uris.size,
                            itemTotal = uris.size
                        )
                    )
                    postDoneNotif(nm, msg, "Saved in ViteDrop Inbox")
                } else {
                    val msg = "Sent $okCount/${uris.size}: $failMsg"
                    TransferProgressBus.emit(
                        LiveProgress(
                            active = false,
                            direction = "out",
                            fileName = "Transfer incomplete",
                            bytesDone = 0L,
                            totalBytes = 0L,
                            percent = 0,
                            speedMBs = 0.0,
                            status = "error",
                            message = msg,
                            itemTotal = uris.size
                        )
                    )
                    postDoneNotif(nm, "ViteDrop transfer error", msg)
                }
            } catch (t: Throwable) {
                val msg = t.message ?: "Unexpected transfer error"
                TransferProgressBus.emit(
                    LiveProgress(
                        active = false,
                        direction = "out",
                        fileName = "Transfer failed",
                        bytesDone = 0L,
                        totalBytes = 0L,
                        percent = 0,
                        speedMBs = 0.0,
                        status = "error",
                        message = msg
                    )
                )
                postDoneNotif(nm, "ViteDrop transfer failed", msg)
            } finally {
                stopForeground(STOP_FOREGROUND_REMOVE)
                stopSelf(startId)
            }
        }

        return START_NOT_STICKY
    }

    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "ViteDrop Transfers", NotificationManager.IMPORTANCE_LOW)
            )
            nm.createNotificationChannel(
                NotificationChannel(DONE_CHANNEL_ID, "ViteDrop Alerts", NotificationManager.IMPORTANCE_DEFAULT)
            )
        }
    }

    private fun buildProgressNotif(title: String, text: String, progress: Int, indeterminate: Boolean): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        val pi = PendingIntent.getActivity(
            this,
            NOTIF_ID,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vitedrop_small)
            .setContentTitle(title)
            .setContentText(text)
            .setOnlyAlertOnce(true)
            .setOngoing(true)
            .setContentIntent(pi)
            .setProgress(100, progress, indeterminate)
            .build()
    }

    private fun postDoneNotif(nm: NotificationManager, title: String, text: String) {
        val notif = NotificationCompat.Builder(this, DONE_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vitedrop_small)
            .setContentTitle(title)
            .setContentText(text)
            .setAutoCancel(true)
            .build()
        nm.notify(NOTIF_ID + 1, notif)
    }

    companion object {
        private const val CHANNEL_ID = "vitedrop_transfers"
        private const val DONE_CHANNEL_ID = "vitedrop_done"
        private const val NOTIF_ID = 4587
        const val EXTRA_URIS = "extra_uris"

        fun formatProgressSubtitle(speedMBs: Double, percent: Int): String =
            String.format(Locale.US, "%.1f MB/s • %d%%", speedMBs, percent)

        fun enqueue(context: Context, uris: List<Uri>) {
            if (uris.isEmpty()) return
            uris.forEach { uri ->
                runCatching {
                    context.grantUriPermission(
                        context.packageName,
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION
                    )
                }
            }
            val intent = Intent(context, TransferForegroundService::class.java)
            ShareIntentHelper.attachUrisWithReadPermission(intent, uris)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }
    }
}
