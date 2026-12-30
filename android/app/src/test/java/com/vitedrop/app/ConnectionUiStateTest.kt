package com.vitedrop.app

import com.vitedrop.app.ui.ConnectionUiState
import com.vitedrop.app.ui.ScreenState
import org.junit.Assert.assertEquals
import org.junit.Test

class ConnectionUiStateTest {
    @Test
    fun resolvesAllThreeScreens() {
        assertEquals(ScreenState.UNPAIRED, ConnectionUiState.resolveScreenState(hasPairedPC = false, isOnline = false))
        assertEquals(ScreenState.UNPAIRED, ConnectionUiState.resolveScreenState(hasPairedPC = false, isOnline = true))
        assertEquals(ScreenState.CONNECTED, ConnectionUiState.resolveScreenState(hasPairedPC = true, isOnline = true))
        assertEquals(ScreenState.LOST, ConnectionUiState.resolveScreenState(hasPairedPC = true, isOnline = false))
    }

    @Test
    fun formatsRelativeTimeClearly() {
        val now = 1_000_000_000L
        assertEquals("Just now", ConnectionUiState.formatRelativeTime(now - 20_000L, now))
        assertEquals("2 min ago", ConnectionUiState.formatRelativeTime(now - 125_000L, now))
        assertEquals("3 hr ago", ConnectionUiState.formatRelativeTime(now - 3 * 3_600_000L, now))
        assertEquals("2 d ago", ConnectionUiState.formatRelativeTime(now - 2 * 86_400_000L, now))
    }

    @Test
    fun classifiesIncomingItemsForIcons() {
        assertEquals("link", ConnectionUiState.classifyIncomingKind("text", "https://example.com/notes", ""))
        assertEquals("image", ConnectionUiState.classifyIncomingKind("file", "Holiday.jpg", "image/jpeg"))
        assertEquals("image", ConnectionUiState.classifyIncomingKind("file", "clip.mp4", ""))
        assertEquals("file", ConnectionUiState.classifyIncomingKind("file", "Report.pdf", "application/pdf"))
    }

    @Test
    fun formatsProgressMetaWithEscapedPercent() {
        assertEquals(
            "Receiving, 64% of 2.5 MB • 82.4 MB/s",
            ConnectionUiState.formatProgressMeta("in", 64, (2.5 * 1024 * 1024).toLong(), 82.4)
        )
        assertEquals(
            "Sending, 50% of 512.0 KB • 10.0 MB/s",
            ConnectionUiState.formatProgressMeta("out", 50, 512L * 1024L, 10.0)
        )
    }
}
