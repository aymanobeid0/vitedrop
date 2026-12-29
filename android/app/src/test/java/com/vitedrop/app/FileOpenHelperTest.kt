package com.vitedrop.app

import com.vitedrop.app.ui.FileOpenHelper
import org.junit.Assert.assertEquals
import org.junit.Test

class FileOpenHelperTest {
    @Test
    fun stripsCharsetFromMimeType() {
        assertEquals("text/plain", FileOpenHelper.cleanMimeType("notes.txt", "text/plain; charset=utf-8"))
    }

    @Test
    fun infersImageMimeFromExtension() {
        assertEquals("image/jpeg", FileOpenHelper.cleanMimeType("photo.jpg", "application/octet-stream"))
        assertEquals("video/mp4", FileOpenHelper.cleanMimeType("clip.mp4", ""))
        assertEquals("application/pdf", FileOpenHelper.cleanMimeType("brief.pdf", null))
    }

    @Test
    fun buildsExactViteDropFolderDocumentUri() {
        assertEquals(
            "content://com.android.externalstorage.documents/document/primary%3ADownload%2FViteDrop",
            FileOpenHelper.folderDocumentUriString("Download/ViteDrop")
        )
        assertEquals(
            "content://com.android.externalstorage.documents/document/primary%3APictures%2FViteDrop",
            FileOpenHelper.folderDocumentUriString("Pictures/ViteDrop")
        )
    }
}
