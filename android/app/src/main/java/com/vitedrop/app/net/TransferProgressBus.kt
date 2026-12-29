package com.vitedrop.app.net

import android.os.Handler
import android.os.Looper

data class LiveProgress(
    val active: Boolean,
    val direction: String, // "in" | "out"
    val fileName: String,
    val bytesDone: Long,
    val totalBytes: Long,
    val percent: Int,
    val speedMBs: Double,
    val status: String = "running", // "running" | "done" | "error"
    val message: String = "",
    val itemIndex: Int = 1,
    val itemTotal: Int = 1
)

object TransferProgressBus {
    private val mainHandler = Handler(Looper.getMainLooper())

    @Volatile
    var latest: LiveProgress? = null
        private set

    @Volatile
    var onProgress: ((LiveProgress?) -> Unit)? = null

    fun emit(progress: LiveProgress) {
        latest = progress
        mainHandler.post { onProgress?.invoke(progress) }
    }

    fun clear() {
        latest = null
        mainHandler.post { onProgress?.invoke(null) }
    }
}
