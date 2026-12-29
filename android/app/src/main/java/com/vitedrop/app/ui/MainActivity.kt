package com.vitedrop.app.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.ImageView
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.appcompat.app.AppCompatDelegate
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import com.vitedrop.app.R
import com.vitedrop.app.data.IncomingItem
import com.vitedrop.app.data.PairedPC
import com.vitedrop.app.data.PairingStore
import com.vitedrop.app.net.DiscoveryClient
import com.vitedrop.app.net.LiveProgress
import com.vitedrop.app.net.PeerSocketManager
import com.vitedrop.app.net.TransferClient
import com.vitedrop.app.net.TransferProgressBus
import com.vitedrop.app.service.PeerKeepAliveService
import com.vitedrop.app.service.TransferForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class MainActivity : AppCompatActivity() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var store: PairingStore
    private lateinit var adapter: IncomingAdapter

    private lateinit var txtPcName: TextView
    private lateinit var txtPcEndpoint: TextView
    private lateinit var badgeStatus: TextView
    private lateinit var cardProgress: View
    private lateinit var txtProgTitle: TextView
    private lateinit var txtProgPct: TextView
    private lateinit var progressBar: ProgressBar
    private lateinit var txtProgBytes: TextView
    private lateinit var txtProgSpeed: TextView

    private val qrLauncher = registerForActivityResult(ScanContract()) { result ->
        val contents = result.contents ?: return@registerForActivityResult
        val pc = DiscoveryClient.parseQrPayload(contents)
        if (pc == null) {
            Toast.makeText(this, "Invalid ViteDrop QR code", Toast.LENGTH_LONG).show()
            return@registerForActivityResult
        }
        store.savePairedPC(pc)
        renderPcCard(pc, false, 0L)
        PeerKeepAliveService.start(this)
        PeerSocketManager.ensureConnected(this, force = true)
        Toast.makeText(this, "Paired with ${pc.deviceName}", Toast.LENGTH_SHORT).show()
    }

    private val mediaPicker = registerForActivityResult(
        ActivityResultContracts.PickMultipleVisualMedia(20)
    ) { uris: List<Uri> ->
        if (uris.isNotEmpty()) {
            TransferForegroundService.enqueue(this, uris)
            Toast.makeText(this, "Sending ${uris.size} item(s)…", Toast.LENGTH_SHORT).show()
        }
    }

    private val filePicker = registerForActivityResult(
        ActivityResultContracts.OpenMultipleDocuments()
    ) { uris: List<Uri> ->
        if (uris.isNotEmpty()) {
            TransferForegroundService.enqueue(this, uris)
            Toast.makeText(this, "Sending ${uris.size} file(s)…", Toast.LENGTH_SHORT).show()
        }
    }

    private val notifPermLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        store = PairingStore(this)
        when (store.getThemeMode()) {
            "light" -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_NO)
            "dark" -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_YES)
            else -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM)
        }
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        val root = findViewById<View>(R.id.rootContainer)
        val baseLeft = root.paddingLeft
        val baseTop = root.paddingTop
        val baseRight = root.paddingRight
        val baseBottom = root.paddingBottom
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, windowInsets ->
            val insets = windowInsets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
            )
            val extraTop = (20 * resources.displayMetrics.density).toInt()
            v.setPadding(
                baseLeft + insets.left,
                baseTop + insets.top + extraTop,
                baseRight + insets.right,
                baseBottom + insets.bottom
            )
            windowInsets
        }

        txtPcName = findViewById(R.id.txtPcName)
        txtPcEndpoint = findViewById(R.id.txtPcEndpoint)
        badgeStatus = findViewById(R.id.badgeStatus)
        cardProgress = findViewById(R.id.cardProgress)
        txtProgTitle = findViewById(R.id.txtProgTitle)
        txtProgPct = findViewById(R.id.txtProgPct)
        progressBar = findViewById(R.id.progressBar)
        txtProgBytes = findViewById(R.id.txtProgBytes)
        txtProgSpeed = findViewById(R.id.txtProgSpeed)

        adapter = IncomingAdapter { item ->
            if (item.kind == "text" && item.text.isNotBlank()) {
                val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                cm.setPrimaryClip(ClipData.newPlainText("ViteDrop", item.text))
                Toast.makeText(this, "Copied to clipboard", Toast.LENGTH_SHORT).show()
            } else if (item.uriString.isNotBlank()) {
                FileOpenHelper.openSavedFile(this, Uri.parse(item.uriString), item.mimeType, item.relativePath)
            } else {
                FileOpenHelper.openFolder(this, item.relativePath)
            }
        }

        val recycler = findViewById<RecyclerView>(R.id.recyclerIncoming)
        recycler.layoutManager = LinearLayoutManager(this)
        recycler.adapter = adapter

        val btnTheme = findViewById<ImageView>(R.id.btnThemeToggle)
        val isDarkNow = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        btnTheme.setImageResource(if (isDarkNow) R.drawable.ic_sun else R.drawable.ic_moon)
        btnTheme.setOnClickListener {
            val nextMode = if (isDarkNow) "light" else "dark"
            store.setThemeMode(nextMode)
            AppCompatDelegate.setDefaultNightMode(
                if (nextMode == "light") AppCompatDelegate.MODE_NIGHT_NO else AppCompatDelegate.MODE_NIGHT_YES
            )
        }

        findViewById<View>(R.id.btnPairQr).setOnClickListener { startQrScan() }
        findViewById<View>(R.id.btnReconnect).setOnClickListener { PeerSocketManager.ensureConnected(this, force = true) }

        findViewById<View>(R.id.btnSendMedia).setOnClickListener {
            mediaPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
        }
        findViewById<View>(R.id.btnSendFiles).setOnClickListener {
            filePicker.launch(arrayOf("*/*"))
        }
        findViewById<View>(R.id.btnSendClipboard).setOnClickListener { sendClipboard() }
        val inputSendText = findViewById<EditText>(R.id.inputSendText)
        findViewById<View>(R.id.btnSendText).setOnClickListener {
            sendCustomText(inputSendText)
        }

        PairingStore.onIncomingChanged = {
            runOnUiThread { adapter.submitList(store.getIncoming()) }
        }
        PeerSocketManager.onStatusChanged = { online, latency, pc ->
            runOnUiThread { renderPcCard(pc, online, latency) }
        }
        TransferProgressBus.onProgress = { prog ->
            runOnUiThread { renderProgress(prog) }
        }

        requestNotificationsIfNeeded()
        renderPcCard(store.getPairedPC(), PeerSocketManager.connected, PeerSocketManager.latencyMs)
        renderProgress(TransferProgressBus.latest)
        adapter.submitList(store.getIncoming())
    }

    override fun onResume() {
        super.onResume()
        adapter.submitList(store.getIncoming())
        TransferProgressBus.onProgress = { prog ->
            runOnUiThread { renderProgress(prog) }
        }
        renderProgress(TransferProgressBus.latest)
        PeerKeepAliveService.start(this)
        PeerSocketManager.ensureConnected(this)
    }

    override fun onDestroy() {
        super.onDestroy()
        PairingStore.onIncomingChanged = null
        PeerSocketManager.onStatusChanged = null
        TransferProgressBus.onProgress = null
    }

    private fun renderProgress(prog: LiveProgress?) {
        if (prog == null || !prog.active) {
            cardProgress.visibility = View.GONE
            return
        }
        cardProgress.visibility = View.VISIBLE
        val verb = if (prog.direction == "out") "Sending" else "Receiving"
        txtProgTitle.text = "$verb ${prog.fileName}"
        txtProgPct.text = "${prog.percent}%"
        progressBar.progress = prog.percent
        txtProgBytes.text = "${formatMB(prog.bytesDone)} / ${formatMB(prog.totalBytes)}"
        txtProgSpeed.text = "%.1f MB/s".format(prog.speedMBs)
    }

    private fun formatMB(bytes: Long): String {
        if (bytes < 1024 * 1024) return "%.1f KB".format(bytes / 1024.0)
        return "%.1f MB".format(bytes / (1024.0 * 1024.0))
    }

    private fun startQrScan() {
        val opts = ScanOptions().apply {
            setCaptureActivity(PortraitCaptureActivity::class.java)
            setPrompt("Scan the QR code in ViteDrop on Windows 11")
            setBeepEnabled(false)
            setOrientationLocked(true)
        }
        qrLauncher.launch(opts)
    }

    private fun sendCustomText(input: EditText) {
        val text = input.text?.toString()?.trim().orEmpty()
        if (text.isBlank()) {
            Toast.makeText(this, "Type or paste text first", Toast.LENGTH_SHORT).show()
            return
        }
        scope.launch {
            val resolved = DiscoveryClient.resolvePC(store)
            val ok = resolved != null && TransferClient.sendText(resolved.pc, text).isSuccess
            val msg = when {
                resolved == null -> "PC not reachable. Check Wi-Fi or Pair QR."
                ok -> "Sent to ${resolved.pc.deviceName}"
                else -> "Send failed"
            }
            withContext(Dispatchers.Main) {
                if (ok) input.text?.clear()
                Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
            }
        }
    }

    private fun sendClipboard() {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val text = cm.primaryClip?.getItemAt(0)?.coerceToText(this)?.toString().orEmpty()
        if (text.isBlank()) {
            Toast.makeText(this, "Clipboard is empty", Toast.LENGTH_SHORT).show()
            return
        }
        scope.launch {
            val resolved = DiscoveryClient.resolvePC(store)
            val msg = if (resolved == null) {
                "PC not reachable. Check Wi-Fi or Pair QR."
            } else {
                val res = TransferClient.sendText(resolved.pc, text)
                if (res.isSuccess) "Clipboard sent to ${resolved.pc.deviceName}" else "Error: ${res.exceptionOrNull()?.message}"
            }
            withContext(Dispatchers.Main) {
                Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
            }
        }
    }

    private fun renderPcCard(pc: PairedPC?, online: Boolean, latencyMs: Long) {
        if (pc == null) {
            txtPcName.text = "No PC paired yet"
            txtPcEndpoint.text = "Tap Pair QR to link Windows 11"
            badgeStatus.text = "Unpaired"
            badgeStatus.setBackgroundResource(R.drawable.bg_pill_idle)
            badgeStatus.setTextColor(ContextCompat.getColor(this, R.color.vd_muted))
            return
        }
        txtPcName.text = pc.deviceName
        txtPcEndpoint.text = "${pc.ip}:${pc.port}"
        if (online) {
            badgeStatus.text = if (latencyMs > 0) "${latencyMs}ms" else "Online"
            badgeStatus.setBackgroundResource(R.drawable.bg_pill_ok)
            badgeStatus.setTextColor(ContextCompat.getColor(this, R.color.vd_ok))
        } else {
            badgeStatus.text = "Offline"
            badgeStatus.setBackgroundResource(R.drawable.bg_pill_idle)
            badgeStatus.setTextColor(ContextCompat.getColor(this, R.color.vd_muted))
        }
    }

    private fun requestNotificationsIfNeeded() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            if (!granted) notifPermLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

private class IncomingAdapter(
    private val onClick: (IncomingItem) -> Unit
) : RecyclerView.Adapter<IncomingAdapter.VH>() {
    private var items: List<IncomingItem> = emptyList()

    fun submitList(list: List<IncomingItem>) {
        items = list
        notifyDataSetChanged()
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
        val v = LayoutInflater.from(parent.context).inflate(R.layout.item_incoming, parent, false)
        return VH(v)
    }

    override fun onBindViewHolder(holder: VH, position: Int) {
        val item = items[position]
        holder.title.text = item.title
        holder.meta.text = item.meta
        holder.badge.text = if (item.kind == "text") "Copy" else "Open"
        holder.itemView.setOnClickListener { onClick(item) }
    }

    override fun getItemCount(): Int = items.size

    class VH(v: View) : RecyclerView.ViewHolder(v) {
        val title: TextView = v.findViewById(R.id.itemTitle)
        val meta: TextView = v.findViewById(R.id.itemMeta)
        val badge: TextView = v.findViewById(R.id.itemBadge)
    }
}
