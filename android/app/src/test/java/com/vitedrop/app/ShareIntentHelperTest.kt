package com.vitedrop.app

import com.vitedrop.app.net.LiveProgress
import com.vitedrop.app.service.ShareIntentHelper
import com.vitedrop.app.service.TransferForegroundService
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ShareIntentHelperTest {
    @Test
    fun dedupesUriKeysWhilePreservingOrder() {
        val result = ShareIntentHelper.dedupeKeys(
            listOf("content://a/1", "content://b/2", "content://a/1", "", "   ", "content://c/3")
        )
        assertEquals(listOf("content://a/1", "content://b/2", "content://c/3"), result)
    }

    @Test
    fun handlesEmptyListSafely() {
        assertTrue(ShareIntentHelper.dedupeKeys(emptyList()).isEmpty())
        assertTrue(ShareIntentHelper.extractSharedUris(null).isEmpty())
    }

    @Test
    fun liveProgressDefaultsToRunningStatus() {
        val p = LiveProgress(
            active = true,
            direction = "out",
            fileName = "clip.mp4",
            bytesDone = 1024,
            totalBytes = 2048,
            percent = 50,
            speedMBs = 82.4
        )
        assertEquals("running", p.status)
        assertEquals(1, p.itemIndex)
        assertEquals(1, p.itemTotal)
    }

    @Test
    fun formatsProgressSubtitleWithEscapedPercent() {
        assertEquals(
            "84.2 MB/s • 65%",
            TransferForegroundService.formatProgressSubtitle(84.2, 65)
        )
    }
}
