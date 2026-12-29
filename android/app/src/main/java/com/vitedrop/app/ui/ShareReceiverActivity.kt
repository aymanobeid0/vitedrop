package com.vitedrop.app.ui

import android.content.Intent
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.View
import android.widget.ProgressBar
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import androidx.appcompat.app.AppCompatDelegate
import androidx.core.content.ContextCompat
import com.vitedrop.app.R
import com.vitedrop.app.data.PairingStore
import com.vitedrop.app.net.DiscoveryClient
import com.vitedrop.app.net.LiveProgress
import com.vitedrop.app.net.TransferClient
import com.vitedrop.app.net.TransferProgressBus
import com.vitedrop.app.service.ShareIntentHelper
import com.vitedrop.app.service.TransferForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class ShareReceiverActivity : AppCompatActivity() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val mainHandler = Handler(Looper.getMainLooper())

    private lateinit var shareSubtitle: TextView
    private lateinit var shareStatusPill: TextView
    private lateinit var shareFileName: TextView
    private lateinit var sharePct: TextView
    private lateinit var shareProgressBar: ProgressBar
    private lateinit var shareBytes: TextView
    private lateinit var shareSpeed: TextView
    private lateinit var btnBackground: TextView
    private lateinit var btnClose: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        val store = PairingStore(this)
        when (store.getThemeMode()) {
            "light" -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_NO)
            "dark" -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_YES)
            else -> AppCompatDelegate.setDefaultNightMode(AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM)
        }
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_share_popup)

        shareSubtitle = findViewById(R.id.shareSubtitle)
        shareStatusPill = findViewById(R.id.shareStatusPill)
        shareFileName = findViewById(R.id.shareFileName)
        sharePct = findViewById(R.id.sharePct)
        shareProgressBar = findViewById(R.id.shareProgressBar)
        shareBytes = findViewById(R.id.shareBytes)
        shareSpeed = findViewById(R.id.shareSpeed)
        btnBackground = findViewById(R.id.btnShareBackground)
        btnClose = findViewById(R.id.btnShareClose)

        btnBackground.setOnClickListener { finish() }
        btnClose.setOnClickListener { finish() }

        val pc = store.getPairedPC()
        if (pc == null) {
            showState(
                pill = "Unpaired",
                isOk = false,
                fileName = "No Windows 11 PC paired",
                subtitle = "Pair with QR code first",
                message = "Tap Open ViteDrop to pair your PC."
            )
            btnBackground.text = "Open ViteDrop"
            btnBackground.setOnClickListener {
                startActivity(Intent(this, MainActivity::class.java))
                finish()
            }
            return
        }

        shareSubtitle.text = "Sending to ${pc.deviceName}"

        val uris = ShareIntentHelper.extractSharedUris(intent)
        val sharedText = intent?.getStringExtra(Intent.EXTRA_TEXT)

        if (uris.isNotEmpty()) {
            shareFileName.text = if (uris.size > 1) "Preparing ${uris.size} items…" else "Preparing file…"
            TransferProgressBus.onProgress = { prog ->
                runOnUiThread { renderProgress(prog) }
            }
            runCatching {
                TransferForegroundService.enqueue(this, uris)
            }.onFailure { err ->
                showState(
                    pill = "Error",
                    isOk = false,
                    fileName = "Could not start transfer",
                    subtitle = "Permission or service error",
                    message = err.message ?: "Try opening ViteDrop directly"
                )
            }
        } else if (!sharedText.isNullOrBlank()) {
            btnBackground.visibility = View.GONE
            sendTextWithPopup(store, sharedText)
        } else {
            showState(
                pill = "Empty",
                isOk = false,
                fileName = "No shared content found",
                subtitle = "Try sharing again",
                message = "Supported: photos, videos, files, text & links."
            )
        }
    }

    override fun onDestroy() {
        super.onDestroy()
        TransferProgressBus.onProgress = null
    }

    private fun renderProgress(prog: LiveProgress?) {
        if (prog == null) return
        when (prog.status) {
            "running" -> {
                shareProgressBar.isIndeterminate = false
                shareProgressBar.progress = prog.percent
                shareStatusPill.text = "Sending"
                shareStatusPill.setBackgroundResource(R.drawable.bg_pill_idle)
                shareStatusPill.setTextColor(ContextCompat.getColor(this, R.color.vd_muted))
                val prefix = if (prog.itemTotal > 1) "${prog.itemIndex}/${prog.itemTotal} • " else ""
                shareFileName.text = "$prefix${prog.fileName}"
                sharePct.text = "${prog.percent}%"
                shareBytes.text = "${formatSize(prog.bytesDone)} / ${formatSize(prog.totalBytes)}"
                shareSpeed.text = "%.1f MB/s".format(prog.speedMBs)
            }

            "done" -> {
                showState(
                    pill = "Done",
                    isOk = true,
                    fileName = prog.fileName,
                    subtitle = "Transfer completed",
                    message = prog.message
                )
                shareProgressBar.isIndeterminate = false
                shareProgressBar.progress = 100
                sharePct.text = "100%"
                btnBackground.visibility = View.GONE
                mainHandler.postDelayed({ finish() }, 1200L)
            }

            "error" -> {
                showState(
                    pill = "Error",
                    isOk = false,
                    fileName = prog.fileName,
                    subtitle = "Transfer failed",
                    message = prog.message
                )
                shareProgressBar.isIndeterminate = false
                btnBackground.visibility = View.GONE
            }
        }
    }

    private fun sendTextWithPopup(store: PairingStore, text: String) {
        shareFileName.text = text
        shareBytes.text = "Sending text…"
        scope.launch {
            val resolved = DiscoveryClient.resolvePC(store)
            val result = if (resolved == null) {
                Result.failure(RuntimeException("PC unreachable on Wi-Fi"))
            } else {
                TransferClient.sendText(resolved.pc, text)
            }
            withContext(Dispatchers.Main) {
                if (result.isSuccess) {
                    showState(
                        pill = "Done",
                        isOk = true,
                        fileName = text,
                        subtitle = "Copied to PC clipboard",
                        message = "Ready for Ctrl+V on Windows 11"
                    )
                    shareProgressBar.isIndeterminate = false
                    shareProgressBar.progress = 100
                    sharePct.text = "100%"
                    mainHandler.postDelayed({ finish() }, 1100L)
                } else {
                    showState(
                        pill = "Error",
                        isOk = false,
                        fileName = "Text not sent",
                        subtitle = "Connection failed",
                        message = result.exceptionOrNull()?.message ?: "Check Wi-Fi"
                    )
                    shareProgressBar.isIndeterminate = false
                }
            }
        }
    }

    private fun showState(pill: String, isOk: Boolean, fileName: String, subtitle: String, message: String) {
        shareStatusPill.text = pill
        if (isOk) {
            shareStatusPill.setBackgroundResource(R.drawable.bg_pill_ok)
            shareStatusPill.setTextColor(ContextCompat.getColor(this, R.color.vd_ok))
        } else {
            shareStatusPill.setBackgroundResource(R.drawable.bg_pill_idle)
            shareStatusPill.setTextColor(ContextCompat.getColor(this, R.color.vd_warn))
        }
        shareSubtitle.text = subtitle
        shareFileName.text = fileName
        shareBytes.text = message
        shareSpeed.text = ""
    }

    private fun formatSize(bytes: Long): String {
        if (bytes < 1024) return "$bytes B"
        if (bytes < 1024 * 1024) return "%.1f KB".format(bytes / 1024.0)
        return "%.1f MB".format(bytes / (1024.0 * 1024.0))
    }
}
