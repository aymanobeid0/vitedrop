package com.vitedrop.app.ui

import android.app.DownloadManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.webkit.MimeTypeMap
import android.widget.Toast
import java.net.URLEncoder

object FileOpenHelper {
    private val extensionFallback = mapOf(
        "jpg" to "image/jpeg",
        "jpeg" to "image/jpeg",
        "png" to "image/png",
        "webp" to "image/webp",
        "gif" to "image/gif",
        "heic" to "image/heic",
        "mp4" to "video/mp4",
        "mov" to "video/quicktime",
        "mkv" to "video/x-matroska",
        "webm" to "video/webm",
        "mp3" to "audio/mpeg",
        "wav" to "audio/wav",
        "pdf" to "application/pdf",
        "txt" to "text/plain",
        "md" to "text/plain",
        "json" to "application/json",
        "zip" to "application/zip",
        "apk" to "application/vnd.android.package-archive"
    )

    fun cleanMimeType(fileName: String, rawMime: String?): String {
        val base = rawMime?.substringBefore(';')?.trim()?.lowercase().orEmpty()
        if (base.isNotEmpty() && base != "application/octet-stream" && base != "*/*") {
            return base
        }
        val ext = fileName.substringAfterLast('.', "").lowercase()
        if (ext.isNotEmpty()) {
            val mapped = runCatching { MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext) }.getOrNull()
            if (!mapped.isNullOrBlank()) return mapped.lowercase()
            extensionFallback[ext]?.let { return it }
        }
        return "application/octet-stream"
    }

    fun folderDocumentUriString(relativePath: String): String {
        val clean = relativePath.trim().trim('/')
        val docId = "primary:$clean"
        val encoded = URLEncoder.encode(docId, "UTF-8")
        return "content://com.android.externalstorage.documents/document/$encoded"
    }

    fun buildViewFileIntent(uri: Uri, mimeType: String): Intent {
        return Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, mimeType.ifBlank { "*/*" })
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        }
    }

    fun buildOpenFolderIntent(relativePath: String): Intent {
        val folderUri = Uri.parse(folderDocumentUriString(relativePath))
        return Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(folderUri, DocumentsContract.Document.MIME_TYPE_DIR)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
    }

    fun openSavedFile(context: Context, uri: Uri, mimeType: String, relativePath: String) {
        val cleanMime = cleanMimeType(uri.lastPathSegment ?: "", mimeType)
        val viewIntent = buildViewFileIntent(uri, cleanMime)
        if (runCatching { context.startActivity(viewIntent) }.isSuccess) {
            return
        }
        openFolder(context, relativePath)
    }

    fun openFolder(context: Context, relativePath: String) {
        val folderIntent = buildOpenFolderIntent(relativePath.ifBlank { "Download/ViteDrop" })
        if (runCatching { context.startActivity(folderIntent) }.isSuccess) {
            return
        }
        val downloadsIntent = Intent(DownloadManager.ACTION_VIEW_DOWNLOADS).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        runCatching { context.startActivity(downloadsIntent) }
            .onFailure {
                Toast.makeText(context, "Saved in $relativePath", Toast.LENGTH_LONG).show()
            }
    }
}
