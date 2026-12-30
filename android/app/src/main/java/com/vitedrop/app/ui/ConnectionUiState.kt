package com.vitedrop.app.ui

import java.util.Locale

enum class ScreenState {
    UNPAIRED,
    CONNECTED,
    LOST
}

object ConnectionUiState {
    fun resolveScreenState(hasPairedPC: Boolean, isOnline: Boolean): ScreenState = when {
        !hasPairedPC -> ScreenState.UNPAIRED
        isOnline -> ScreenState.CONNECTED
        else -> ScreenState.LOST
    }

    fun formatRelativeTime(timestampMs: Long, nowMs: Long = System.currentTimeMillis()): String {
        if (timestampMs <= 0L) return ""
        val diffSec = ((nowMs - timestampMs) / 1000L).coerceAtLeast(0L)
        return when {
            diffSec < 60L -> "Just now"
            diffSec < 3600L -> "${diffSec / 60L} min ago"
            diffSec < 86400L -> "${diffSec / 3600L} hr ago"
            else -> "${diffSec / 86400L} d ago"
        }
    }

    fun classifyIncomingKind(kind: String, title: String, mimeType: String): String {
        val k = kind.lowercase()
        val m = mimeType.lowercase()
        val t = title.lowercase()
        if (k == "text") {
            return "link"
        }
        if (m.startsWith("image/") || m.startsWith("video/")) {
            return "image"
        }
        if (t.endsWith(".jpg") || t.endsWith(".jpeg") || t.endsWith(".png") || t.endsWith(".webp") || t.endsWith(".mp4")) {
            return "image"
        }
        return "file"
    }

    fun formatProgressMeta(direction: String, percent: Int, totalBytes: Long, speedMBs: Double): String {
        val verb = if (direction == "out") "Sending" else "Receiving"
        val sizeStr = if (totalBytes < 1024L * 1024L) {
            String.format(Locale.US, "%.1f KB", totalBytes / 1024.0)
        } else {
            String.format(Locale.US, "%.1f MB", totalBytes / (1024.0 * 1024.0))
        }
        return String.format(Locale.US, "%s, %d%% of %s • %.1f MB/s", verb, percent, sizeStr, speedMBs)
    }
}
