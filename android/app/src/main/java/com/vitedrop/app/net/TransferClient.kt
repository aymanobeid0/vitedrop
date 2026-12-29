package com.vitedrop.app.net

import android.content.ContentValues
import android.content.Context
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.OpenableColumns
import com.vitedrop.app.data.PairedPC
import com.vitedrop.app.ui.FileOpenHelper
import kotlinx.coroutines.delay
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.InputStream
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

data class UploadProgress(
    val fileName: String,
    val bytesSent: Long,
    val totalBytes: Long,
    val percent: Int,
    val speedMBs: Double
)

data class SavedFile(
    val uri: Uri,
    val mimeType: String,
    val relativePath: String
)

object TransferClient {
    private const val CHUNK_SIZE = 4 * 1024 * 1024 // 4 MB
    private val JSON_MEDIA = "application/json; charset=utf-8".toMediaType()
    private val OCTET_MEDIA = "application/octet-stream".toMediaType()

    val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        .pingInterval(20, TimeUnit.SECONDS)
        .build()

    fun sendText(pc: PairedPC, text: String): Result<Boolean> {
        return try {
            val payload = JSONObject()
                .put("text", text)
                .put("sender", Build.MODEL ?: "Android")
            val req = Request.Builder()
                .url("http://${pc.ip}:${pc.port}/api/text")
                .header("Authorization", "Bearer ${pc.token}")
                .post(payload.toString().toRequestBody(JSON_MEDIA))
                .build()
            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    return Result.failure(RuntimeException("Server returned HTTP ${resp.code}"))
                }
                Result.success(true)
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    suspend fun sendFile(
        context: Context,
        pc: PairedPC,
        uri: Uri,
        onProgress: (UploadProgress) -> Unit
    ): Result<String> {
        val resolver = context.contentResolver
        val (fileName, fileSize) = queryMeta(context, uri)
        val mimeType = resolver.getType(uri) ?: "application/octet-stream"
        val startMs = System.currentTimeMillis()

        val sha256 = resolver.openInputStream(uri)?.use { computeSha256(it) } ?: ""

        // Step A: Init resumable upload
        val initBody = JSONObject()
            .put("fileName", fileName)
            .put("fileSize", fileSize)
            .put("mimeType", mimeType)
            .put("sha256", sha256)
            .put("chunkSize", CHUNK_SIZE)
            .put("sender", Build.MODEL ?: "Android")

        val initReq = Request.Builder()
            .url("http://${pc.ip}:${pc.port}/api/transfers/init")
            .header("Authorization", "Bearer ${pc.token}")
            .post(initBody.toString().toRequestBody(JSON_MEDIA))
            .build()

        val (transferId, receivedSet) = httpClient.newCall(initReq).execute().use { resp ->
            if (!resp.isSuccessful) {
                return Result.failure(RuntimeException("Init failed: HTTP ${resp.code}"))
            }
            val obj = JSONObject(resp.body?.string() ?: "{}")
            val id = obj.getString("transferId")
            val arr = obj.optJSONArray("receivedChunks")
            val set = mutableSetOf<Int>()
            if (arr != null) {
                for (i in 0 until arr.length()) set.add(arr.getInt(i))
            }
            id to set
        }

        // Step B: Stream 4 MB chunks with automatic retry
        val totalChunks = if (fileSize <= 0L) 0 else ((fileSize + CHUNK_SIZE - 1) / CHUNK_SIZE).toInt()
        var sentBytes = 0L
        val buffer = ByteArray(CHUNK_SIZE)

        resolver.openInputStream(uri)?.use { input ->
            for (idx in 0 until totalChunks) {
                val read = readFully(input, buffer)
                if (read <= 0) break
                if (receivedSet.contains(idx)) {
                    sentBytes += read
                    continue
                }
                val chunkBytes = if (read == buffer.size) buffer else buffer.copyOf(read)
                var uploaded = false
                var lastErr: Exception? = null
                for (attempt in 1..3) {
                    try {
                        val putReq = Request.Builder()
                            .url("http://${pc.ip}:${pc.port}/api/transfers/$transferId/chunks/$idx")
                            .header("Authorization", "Bearer ${pc.token}")
                            .put(chunkBytes.toRequestBody(OCTET_MEDIA))
                            .build()
                        httpClient.newCall(putReq).execute().use { resp ->
                            if (!resp.isSuccessful) {
                                throw RuntimeException("Chunk $idx HTTP ${resp.code}")
                            }
                            uploaded = true
                        }
                        if (uploaded) break
                    } catch (e: Exception) {
                        lastErr = e
                        delay(300L * attempt)
                    }
                }
                if (!uploaded) {
                    return Result.failure(lastErr ?: RuntimeException("Chunk $idx failed"))
                }
                sentBytes += read
                val elapsedSec = ((System.currentTimeMillis() - startMs) / 1000.0).coerceAtLeast(0.001)
                val speed = (sentBytes / (1024.0 * 1024.0)) / elapsedSec
                val pct = if (fileSize > 0) ((sentBytes * 100) / fileSize).toInt().coerceIn(0, 100) else 100
                onProgress(UploadProgress(fileName, sentBytes, fileSize, pct, speed))
            }
        } ?: return Result.failure(RuntimeException("Cannot open shared file"))

        // Step C: Complete & verify on PC
        val completeReq = Request.Builder()
            .url("http://${pc.ip}:${pc.port}/api/transfers/$transferId/complete")
            .header("Authorization", "Bearer ${pc.token}")
            .post("{}".toRequestBody(JSON_MEDIA))
            .build()

        return httpClient.newCall(completeReq).execute().use { resp ->
            if (!resp.isSuccessful) {
                Result.failure(RuntimeException("Complete failed: HTTP ${resp.code}"))
            } else {
                Result.success(fileName)
            }
        }
    }

    fun downloadOutbound(
        context: Context,
        pc: PairedPC,
        id: String,
        fileName: String,
        mimeType: String,
        downloadUrl: String,
        expectedSize: Long = 0L,
        onProgress: (UploadProgress) -> Unit = {}
    ): Result<SavedFile> {
        val req = Request.Builder()
            .url("http://${pc.ip}:${pc.port}$downloadUrl")
            .header("Authorization", "Bearer ${pc.token}")
            .get()
            .build()

        return try {
            httpClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    return Result.failure(RuntimeException("Download HTTP ${resp.code}"))
                }
                val body = resp.body ?: return Result.failure(RuntimeException("Empty body"))
                val totalBytes = if (expectedSize > 0L) expectedSize else body.contentLength().coerceAtLeast(0L)
                val saved = saveToMediaStore(context, fileName, mimeType, body.byteStream(), totalBytes, onProgress)
                    ?: return Result.failure(RuntimeException("Could not save file"))

                // Ack outbound offer
                runCatching {
                    val ackReq = Request.Builder()
                        .url("http://${pc.ip}:${pc.port}/api/outbound/$id/ack")
                        .header("Authorization", "Bearer ${pc.token}")
                        .post("{}".toRequestBody(JSON_MEDIA))
                        .build()
                    httpClient.newCall(ackReq).execute().close()
                }
                Result.success(saved)
            }
        } catch (e: Exception) {
            Result.failure(e)
        }
    }

    private fun saveToMediaStore(
        context: Context,
        fileName: String,
        mimeType: String,
        input: InputStream,
        totalBytes: Long,
        onProgress: (UploadProgress) -> Unit
    ): SavedFile? {
        val resolver = context.contentResolver
        val cleanMime = FileOpenHelper.cleanMimeType(fileName, mimeType)
        val (collection, relPath) = when {
            cleanMime.startsWith("image/") -> MediaStore.Images.Media.EXTERNAL_CONTENT_URI to "Pictures/ViteDrop"
            cleanMime.startsWith("video/") -> MediaStore.Video.Media.EXTERNAL_CONTENT_URI to "Movies/ViteDrop"
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q -> MediaStore.Downloads.EXTERNAL_CONTENT_URI to "Download/ViteDrop"
            else -> MediaStore.Files.getContentUri("external") to "Download/ViteDrop"
        }
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, fileName)
            put(MediaStore.MediaColumns.MIME_TYPE, cleanMime)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                put(MediaStore.MediaColumns.RELATIVE_PATH, relPath)
                put(MediaStore.MediaColumns.IS_PENDING, 1)
            }
        }
        val uri = resolver.insert(collection, values) ?: return null
        val startMs = System.currentTimeMillis()
        var bytesWritten = 0L
        var lastEmitMs = 0L
        val written = runCatching {
            resolver.openOutputStream(uri)?.use { out ->
                val buf = ByteArray(64 * 1024)
                while (true) {
                    val n = input.read(buf)
                    if (n <= 0) break
                    out.write(buf, 0, n)
                    bytesWritten += n
                    val now = System.currentTimeMillis()
                    if (now - lastEmitMs >= 120L) {
                        lastEmitMs = now
                        val elapsedSec = ((now - startMs) / 1000.0).coerceAtLeast(0.001)
                        val speed = (bytesWritten / (1024.0 * 1024.0)) / elapsedSec
                        val pct = if (totalBytes > 0L) ((bytesWritten * 100) / totalBytes).toInt().coerceIn(0, 100) else 0
                        onProgress(UploadProgress(fileName, bytesWritten, totalBytes, pct, speed))
                    }
                }
                val elapsedSec = ((System.currentTimeMillis() - startMs) / 1000.0).coerceAtLeast(0.001)
                val speed = (bytesWritten / (1024.0 * 1024.0)) / elapsedSec
                onProgress(UploadProgress(fileName, bytesWritten, if (totalBytes > 0L) totalBytes else bytesWritten, 100, speed))
            } ?: error("Cannot open output stream")
        }
        if (written.isFailure) {
            runCatching { resolver.delete(uri, null, null) }
            return null
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val done = ContentValues().apply {
                put(MediaStore.MediaColumns.IS_PENDING, 0)
            }
            resolver.update(uri, done, null, null)
        }
        return SavedFile(uri, cleanMime, relPath)
    }

    private fun queryMeta(context: Context, uri: Uri): Pair<String, Long> {
        var name = "vitedrop_${System.currentTimeMillis()}"
        var size = -1L
        context.contentResolver.query(uri, null, null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) {
                val nIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val sIdx = cursor.getColumnIndex(OpenableColumns.SIZE)
                if (nIdx >= 0) name = cursor.getString(nIdx) ?: name
                if (sIdx >= 0) size = cursor.getLong(sIdx)
            }
        }
        if (size < 0L) {
            size = context.contentResolver.openAssetFileDescriptor(uri, "r")?.use { it.length } ?: 0L
        }
        return name to size.coerceAtLeast(0L)
    }

    private fun readFully(input: InputStream, buf: ByteArray): Int {
        var total = 0
        while (total < buf.size) {
            val n = input.read(buf, total, buf.size - total)
            if (n < 0) break
            total += n
        }
        return total
    }

    private fun computeSha256(input: InputStream): String {
        val md = MessageDigest.getInstance("SHA-256")
        val buf = ByteArray(64 * 1024)
        while (true) {
            val n = input.read(buf)
            if (n <= 0) break
            md.update(buf, 0, n)
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }
}
