package com.vitedrop.app.data

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

data class PairedPC(
    val deviceId: String,
    val deviceName: String,
    val ip: String,
    val port: Int,
    val token: String
)

data class IncomingItem(
    val id: String,
    val kind: String, // "text" | "file"
    val title: String,
    val meta: String,
    val text: String = "",
    val uriString: String = "",
    val mimeType: String = "",
    val relativePath: String = "Download/ViteDrop",
    val timestampMs: Long = System.currentTimeMillis()
)

class PairingStore(context: Context) {
    private val prefs = context.getSharedPreferences("vitedrop_prefs", Context.MODE_PRIVATE)

    fun savePairedPC(pc: PairedPC) {
        prefs.edit()
            .putString("pc_id", pc.deviceId)
            .putString("pc_name", pc.deviceName)
            .putString("pc_ip", pc.ip)
            .putInt("pc_port", pc.port)
            .putString("pc_token", pc.token)
            .apply()
    }

    fun getPairedPC(): PairedPC? {
        val ip = prefs.getString("pc_ip", null) ?: return null
        val token = prefs.getString("pc_token", null) ?: return null
        return PairedPC(
            deviceId = prefs.getString("pc_id", "") ?: "",
            deviceName = prefs.getString("pc_name", "Windows 11 PC") ?: "Windows 11 PC",
            ip = ip,
            port = prefs.getInt("pc_port", 45870),
            token = token
        )
    }

    fun updateCachedIP(ip: String, port: Int) {
        val current = getPairedPC() ?: return
        if (current.ip != ip || current.port != port) {
            savePairedPC(current.copy(ip = ip, port = port))
        }
    }

    fun clearPairedPC() {
        prefs.edit()
            .remove("pc_id")
            .remove("pc_name")
            .remove("pc_ip")
            .remove("pc_port")
            .remove("pc_token")
            .apply()
    }

    fun addIncoming(item: IncomingItem) {
        val items = getIncoming().toMutableList()
        items.add(0, item)
        val trimmed = if (items.size > 100) items.take(100) else items
        val arr = JSONArray()
        for (it in trimmed) {
            arr.put(
                JSONObject()
                    .put("id", it.id)
                    .put("kind", it.kind)
                    .put("title", it.title)
                    .put("meta", it.meta)
                    .put("text", it.text)
                    .put("uri", it.uriString)
                    .put("mime", it.mimeType)
                    .put("relPath", it.relativePath)
                    .put("ts", it.timestampMs)
            )
        }
        prefs.edit().putString("incoming_list", arr.toString()).apply()
        onIncomingChanged?.invoke()
    }

    fun getIncoming(): List<IncomingItem> {
        val raw = prefs.getString("incoming_list", null) ?: return emptyList()
        return try {
            val arr = JSONArray(raw)
            List(arr.length()) { i ->
                val obj = arr.getJSONObject(i)
                IncomingItem(
                    id = obj.optString("id"),
                    kind = obj.optString("kind", "text"),
                    title = obj.optString("title"),
                    meta = obj.optString("meta"),
                    text = obj.optString("text"),
                    uriString = obj.optString("uri"),
                    mimeType = obj.optString("mime"),
                    relativePath = obj.optString("relPath", "Download/ViteDrop"),
                    timestampMs = obj.optLong("ts")
                )
            }
        } catch (_: Exception) {
            emptyList()
        }
    }

    fun getThemeMode(): String = prefs.getString("theme_mode", "system") ?: "system"

    fun setThemeMode(mode: String) {
        prefs.edit().putString("theme_mode", mode).apply()
    }

    companion object {
        @Volatile
        var onIncomingChanged: (() -> Unit)? = null
    }
}
