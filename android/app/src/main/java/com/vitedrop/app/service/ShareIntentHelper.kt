package com.vitedrop.app.service

import android.content.ClipData
import android.content.Intent
import android.net.Uri
import android.os.Build

object ShareIntentHelper {
    /** Deduplicates string URI keys while preserving original order (JVM-testable). */
    fun dedupeKeys(items: List<String>): List<String> {
        val seen = LinkedHashSet<String>()
        for (item in items) {
            if (item.isNotBlank()) seen.add(item)
        }
        return seen.toList()
    }

    /** Extracts shared URIs from EXTRA_STREAM and ClipData across SEND and SEND_MULTIPLE intents. */
    fun extractSharedUris(intent: Intent?): List<Uri> {
        if (intent == null) return emptyList()
        val found = LinkedHashMap<String, Uri>()

        fun addUri(uri: Uri?) {
            if (uri != null) {
                found.putIfAbsent(uri.toString(), uri)
            }
        }

        when (intent.action) {
            Intent.ACTION_SEND -> {
                val single = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableExtra(Intent.EXTRA_STREAM)
                }
                addUri(single)
            }

            Intent.ACTION_SEND_MULTIPLE -> {
                val multi = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM)
                }
                multi?.forEach(::addUri)
            }
        }

        val clip = intent.clipData
        if (clip != null) {
            for (i in 0 until clip.itemCount) {
                addUri(clip.getItemAt(i).uri)
            }
        }

        // Also check EXTRA_URIS when forwarded internally to TransferForegroundService.
        val extraUris = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableArrayListExtra(TransferForegroundService.EXTRA_URIS, Uri::class.java)
        } else {
            @Suppress("DEPRECATION")
            intent.getParcelableArrayListExtra<Uri>(TransferForegroundService.EXTRA_URIS)
        }
        extraUris?.forEach(::addUri)

        return found.values.toList()
    }

    /**
     * Attaches URIs via Intent.clipData + FLAG_GRANT_READ_URI_PERMISSION so Android propagates
     * temporary read grants across startForegroundService() calls.
     */
    fun attachUrisWithReadPermission(intent: Intent, uris: List<Uri>) {
        if (uris.isEmpty()) return
        val clip = ClipData.newRawUri("vitedrop", uris[0])
        for (i in 1 until uris.size) {
            clip.addItem(ClipData.Item(uris[i]))
        }
        intent.clipData = clip
        intent.putParcelableArrayListExtra(TransferForegroundService.EXTRA_URIS, ArrayList(uris))
        intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
}
