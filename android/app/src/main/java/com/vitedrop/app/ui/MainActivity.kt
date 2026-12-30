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
import androidx.appcompat.app.AlertDialog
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

    private lateinit var stateUnpaired: View
    private lateinit var stateConnected: View
    private lateinit var stateLost: View

    private lateinit var heroPhoneUnpaired: View
    private lateinit var heroPcUnpaired: View
    private lateinit var connectorTrackUnpaired: View
    private lateinit var pulseDotUnpaired: View

    private lateinit var heroPhoneConnected: View
    private lateinit var heroPcConnected: View
    private lateinit var connectorTrackConnected: View
    private lateinit var pulseDotConnected: View

    private lateinit var txtPcName: TextView
    private lateinit var txtPcStatus: TextView
    private lateinit var txtLostTitle: TextView
    private lateinit var cardProgress: View
    private lateinit var txtProgTitle: TextView
    private lateinit var txtProgMeta: TextView
    private lateinit var progressBar: ProgressBar
    private lateinit var btnSendMedia: View
    private lateinit var btnSendFiles: View
    private lateinit var btnSendClipboard: View

    private var currentScreen: ScreenState? = null
    private var hasAnimatedCards = false

    private val qrLauncher = registerForActivityResult(ScanContract()) { result ->
        val contents = result.contents ?: return@registerForActivityResult
        val pc = DiscoveryClient.parseQrPayload(contents)
        if (pc == null) {
            Toast.makeText(this, "Invalid ViteDrop QR code", Toast.LENGTH_LONG).show()
            return@registerForActivityResult
        }
        store.savePairedPC(pc)
        PeerKeepAliveService.start(this)
        PeerSocketManager.ensureConnected(this, force = true)
        renderScreen(pc, true, 0L)
        Toast.makeText(this, "Paired with ${pc.deviceName}", Toast.LENGTH_SHORT).show()
    }

    private val mediaPicker = registerForActivityResult(
        ActivityResultContracts.PickMultipleVisualMedia(20)
    ) { uris: List<Uri> ->
        if (uris.isNotEmpty()) {
            TransferForegroundService.enqueue(this, uris)
            Toast.makeText(this, "Sending ${uris.size} photo(s)…", Toast.LENGTH_SHORT).show()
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
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, windowInsets ->
            val sys = windowInsets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout()
            )
            val ime = windowInsets.getInsets(WindowInsetsCompat.Type.ime())
            val extraTop = (6 * resources.displayMetrics.density).toInt()
            v.setPadding(sys.left, sys.top + extraTop, sys.right, maxOf(sys.bottom, ime.bottom))
            windowInsets
        }

        bindViews()
        wireThemeToggle()
        wireActions()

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

        PairingStore.onIncomingChanged = {
            runOnUiThread { adapter.submitList(store.getIncoming()) }
        }
        PeerSocketManager.onStatusChanged = { online, latency, pc ->
            runOnUiThread { renderScreen(pc, online, latency) }
        }
        TransferProgressBus.onProgress = { prog ->
            runOnUiThread { renderProgress(prog) }
        }

        requestNotificationsIfNeeded()
        adapter.submitList(store.getIncoming())
        renderScreen(store.getPairedPC(), PeerSocketManager.connected, PeerSocketManager.latencyMs)
        renderProgress(TransferProgressBus.latest)
    }

    private fun bindViews() {
        stateUnpaired = findViewById(R.id.stateUnpaired)
        stateConnected = findViewById(R.id.stateConnected)
        stateLost = findViewById(R.id.stateLost)

        heroPhoneUnpaired = findViewById(R.id.heroPhoneUnpaired)
        heroPcUnpaired = findViewById(R.id.heroPcUnpaired)
        connectorTrackUnpaired = findViewById(R.id.connectorTrackUnpaired)
        pulseDotUnpaired = findViewById(R.id.pulseDotUnpaired)

        heroPhoneConnected = findViewById(R.id.heroPhoneConnected)
        heroPcConnected = findViewById(R.id.heroPcConnected)
        connectorTrackConnected = findViewById(R.id.connectorTrackConnected)
        pulseDotConnected = findViewById(R.id.pulseDotConnected)

        txtPcName = findViewById(R.id.txtPcName)
        txtPcStatus = findViewById(R.id.txtPcStatus)
        txtLostTitle = findViewById(R.id.txtLostTitle)
        cardProgress = findViewById(R.id.cardProgress)
        txtProgTitle = findViewById(R.id.txtProgTitle)
        txtProgMeta = findViewById(R.id.txtProgMeta)
        progressBar = findViewById(R.id.progressBar)

        btnSendMedia = findViewById(R.id.btnSendMedia)
        btnSendFiles = findViewById(R.id.btnSendFiles)
        btnSendClipboard = findViewById(R.id.btnSendClipboard)
    }

    private fun wireThemeToggle() {
        val btnTheme = findViewById<ImageView>(R.id.btnThemeToggle)
        val isDarkNow = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        btnTheme.setImageResource(if (isDarkNow) R.drawable.ic_sun else R.drawable.ic_moon)
        UiAnimator.attach3DPress(btnTheme)
        btnTheme.setOnClickListener {
            val nextMode = if (isDarkNow) "light" else "dark"
            store.setThemeMode(nextMode)
            AppCompatDelegate.setDefaultNightMode(
                if (nextMode == "light") AppCompatDelegate.MODE_NIGHT_NO else AppCompatDelegate.MODE_NIGHT_YES
            )
        }
    }

    private fun wireActions() {
        val btnScanPrimary = findViewById<View>(R.id.btnScanQrPrimary)
        val btnTryAgain = findViewById<View>(R.id.btnTryAgain)
        val btnDisconnect = findViewById<View>(R.id.btnDisconnect)
        val btnSendText = findViewById<View>(R.id.btnSendText)
        val inputSendText = findViewById<EditText>(R.id.inputSendText)

        listOf(
            btnScanPrimary,
            btnTryAgain,
            btnDisconnect,
            btnSendMedia,
            btnSendFiles,
            btnSendClipboard,
            btnSendText,
            findViewById(R.id.brandMark)
        ).forEach(UiAnimator::attach3DPress)

        btnScanPrimary.setOnClickListener { startQrScan() }
        findViewById<View>(R.id.btnPairDifferentPc).setOnClickListener { startQrScan() }
        findViewById<View>(R.id.btnCantConnect).setOnClickListener { showConnectHelpDialog() }

        btnDisconnect.setOnClickListener {
            PeerSocketManager.disconnect()
            PeerKeepAliveService.stop(this)
            store.clearPairedPC()
            hasAnimatedCards = false
            renderScreen(null, false, 0L)
        }

        btnTryAgain.setOnClickListener {
            Toast.makeText(this, "Reconnecting…", Toast.LENGTH_SHORT).show()
            PeerSocketManager.ensureConnected(this, force = true)
        }

        btnSendMedia.setOnClickListener {
            mediaPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
        }
        btnSendFiles.setOnClickListener {
            filePicker.launch(arrayOf("*/*"))
        }
        btnSendClipboard.setOnClickListener { sendClipboard() }
        btnSendText.setOnClickListener { sendCustomText(inputSendText) }
        findViewById<View>(R.id.btnDismissProgress).setOnClickListener {
            cardProgress.visibility = View.GONE
        }
    }

    override fun onResume() {
        super.onResume()
        adapter.submitList(store.getIncoming())
        TransferProgressBus.onProgress = { prog ->
            runOnUiThread { renderProgress(prog) }
        }
        renderProgress(TransferProgressBus.latest)
        val pc = store.getPairedPC()
        renderScreen(pc, PeerSocketManager.connected, PeerSocketManager.latencyMs)
        if (pc != null) {
            PeerKeepAliveService.start(this)
            PeerSocketManager.ensureConnected(this)
        }
    }

    override fun onPause() {
        super.onPause()
        UiAnimator.stopAll()
    }

    override fun onDestroy() {
        super.onDestroy()
        UiAnimator.stopAll()
        PairingStore.onIncomingChanged = null
        PeerSocketManager.onStatusChanged = null
        TransferProgressBus.onProgress = null
    }

    private fun renderScreen(pc: PairedPC?, online: Boolean, latencyMs: Long) {
        val next = ConnectionUiState.resolveScreenState(pc != null, online)
        if (pc != null) {
            txtPcName.text = pc.deviceName
            txtPcStatus.text = if (latencyMs > 0) "Connected over Wi-Fi • ${latencyMs}ms" else "Connected over Wi-Fi"
            txtLostTitle.text = "Can’t reach ${pc.deviceName}"
        }

        if (currentScreen == next) return
        currentScreen = next

        when (next) {
            ScreenState.UNPAIRED -> {
                UiAnimator.animateScreenTransition(stateUnpaired, listOf(stateConnected, stateLost))
                UiAnimator.startFloatingHero(
                    heroPhoneUnpaired, heroPcUnpaired, connectorTrackUnpaired, pulseDotUnpaired
                )
            }

            ScreenState.CONNECTED -> {
                UiAnimator.animateScreenTransition(stateConnected, listOf(stateUnpaired, stateLost))
                UiAnimator.startFloatingHero(
                    heroPhoneConnected, heroPcConnected, connectorTrackConnected, pulseDotConnected
                )
                if (!hasAnimatedCards) {
                    hasAnimatedCards = true
                    UiAnimator.animateStaggeredCards(listOf(btnSendMedia, btnSendFiles, btnSendClipboard))
                }
            }

            ScreenState.LOST -> {
                UiAnimator.stopAll()
                UiAnimator.animateScreenTransition(stateLost, listOf(stateUnpaired, stateConnected))
            }
        }
    }

    private fun renderProgress(prog: LiveProgress?) {
        if (prog == null || !prog.active) {
            cardProgress.visibility = View.GONE
            return
        }
        cardProgress.visibility = View.VISIBLE
        txtProgTitle.text = prog.fileName
        txtProgMeta.text = ConnectionUiState.formatProgressMeta(
            prog.direction, prog.percent, prog.totalBytes, prog.speedMBs
        )
        progressBar.progress = prog.percent
    }

    private fun startQrScan() {
        val opts = ScanOptions().apply {
            setCaptureActivity(PortraitCaptureActivity::class.java)
            setPrompt("Scan the QR code in ViteDrop on your PC")
            setBeepEnabled(false)
            setOrientationLocked(true)
        }
        qrLauncher.launch(opts)
    }

    private fun showConnectHelpDialog() {
        AlertDialog.Builder(this)
            .setTitle("Can’t connect to PC?")
            .setMessage(
                "1. Open ViteDrop on your Windows 11 PC.\n" +
                    "2. Make sure both devices are on the same Wi-Fi.\n" +
                    "3. Approve the Windows Firewall prompt (ports 45870/TCP & 45871/UDP).\n" +
                    "4. Turn off VPN temporarily if enabled."
            )
            .setPositiveButton("Got it", null)
            .show()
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
                resolved == null -> "PC not reachable. Check Wi-Fi."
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
                "PC not reachable. Check Wi-Fi."
            } else {
                val res = TransferClient.sendText(resolved.pc, text)
                if (res.isSuccess) "Clipboard sent to ${resolved.pc.deviceName}" else "Error: ${res.exceptionOrNull()?.message}"
            }
            withContext(Dispatchers.Main) {
                Toast.makeText(this@MainActivity, msg, Toast.LENGTH_SHORT).show()
            }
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
        UiAnimator.attach3DPress(v)
        return VH(v)
    }

    override fun onBindViewHolder(holder: VH, position: Int) {
        val item = items[position]
        val kind = ConnectionUiState.classifyIncomingKind(item.kind, item.title, item.mimeType)
        val iconRes = when (kind) {
            "image" -> R.drawable.ic_photo
            "link" -> R.drawable.ic_link
            else -> R.drawable.ic_file
        }
        holder.icon.setImageResource(iconRes)
        holder.title.text = item.title
        val relTime = ConnectionUiState.formatRelativeTime(item.timestampMs)
        val baseMeta = if (kind == "link") "Link" else item.meta.ifBlank { "Saved" }
        holder.meta.text = if (relTime.isNotBlank()) "$baseMeta, $relTime" else baseMeta
        holder.badge.text = if (kind == "link") "Copy" else "Open"
        holder.itemView.setOnClickListener { onClick(item) }
    }

    override fun getItemCount(): Int = items.size

    class VH(v: View) : RecyclerView.ViewHolder(v) {
        val icon: ImageView = v.findViewById(R.id.itemIcon)
        val title: TextView = v.findViewById(R.id.itemTitle)
        val meta: TextView = v.findViewById(R.id.itemMeta)
        val badge: TextView = v.findViewById(R.id.itemBadge)
    }
}
