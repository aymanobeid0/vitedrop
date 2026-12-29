package com.vitedrop.app.net

import com.vitedrop.app.data.PairedPC
import com.vitedrop.app.data.PairingStore
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.util.concurrent.TimeUnit

data class ResolvedPC(val pc: PairedPC, val latencyMs: Long)

object DiscoveryClient {
    private const val UDP_PORT = 45871
    private const val PROBE = "VITEDROP_DISCOVER_V1"

    private val pingClient = OkHttpClient.Builder()
        .connectTimeout(450, TimeUnit.MILLISECONDS)
        .readTimeout(450, TimeUnit.MILLISECONDS)
        .build()

    fun parseQrPayload(raw: String): PairedPC? {
        return try {
            val obj = JSONObject(raw)
            if (obj.optString("app") != "vitedrop") return null
            val ip = obj.optString("ip")
            val token = obj.optString("token")
            if (ip.isBlank() || token.isBlank()) return null
            PairedPC(
                deviceId = obj.optString("deviceId"),
                deviceName = obj.optString("deviceName", "Windows 11 PC"),
                ip = ip,
                port = obj.optInt("port", 45870),
                token = token
            )
        } catch (_: Exception) {
            null
        }
    }

    /** Layer 1: Direct cached IP ping with short timeout. */
    fun pingDirect(ip: String, port: Int): Long? {
        val start = System.nanoTime()
        return try {
            val req = Request.Builder()
                .url("http://$ip:$port/api/ping")
                .get()
                .build()
            pingClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return null
                val body = resp.body?.string() ?: return null
                val obj = JSONObject(body)
                if (obj.optString("app") != "vitedrop") return null
                ((System.nanoTime() - start) / 1_000_000L).coerceAtLeast(1L)
            }
        } catch (_: Exception) {
            null
        }
    }

    /** Layer 2: UDP broadcast fallback when DHCP reassigns the PC's IP. */
    fun discoverUdp(expectedDeviceId: String = ""): Pair<String, Int>? {
        var socket: DatagramSocket? = null
        return try {
            socket = DatagramSocket().apply {
                broadcast = true
                soTimeout = 1200
            }
            val data = PROBE.toByteArray(Charsets.UTF_8)
            val broadcastAddr = InetAddress.getByName("255.255.255.255")
            socket.send(DatagramPacket(data, data.size, broadcastAddr, UDP_PORT))

            val buf = ByteArray(2048)
            val reply = DatagramPacket(buf, buf.size)
            val deadline = System.currentTimeMillis() + 1400
            while (System.currentTimeMillis() < deadline) {
                socket.receive(reply)
                val obj = JSONObject(String(reply.data, 0, reply.length, Charsets.UTF_8))
                if (obj.optString("app") != "vitedrop") continue
                val foundId = obj.optString("deviceId")
                if (expectedDeviceId.isNotBlank() && foundId.isNotBlank() && foundId != expectedDeviceId) {
                    continue
                }
                val ip = obj.optString("ip").ifBlank { reply.address.hostAddress ?: continue }
                val port = obj.optInt("port", 45870)
                return ip to port
            }
            null
        } catch (_: Exception) {
            null
        } finally {
            socket?.close()
        }
    }

    /** Tries cached IP first, then falls back to UDP discovery and updates cached IP. */
    fun resolvePC(store: PairingStore): ResolvedPC? {
        val pc = store.getPairedPC() ?: return null
        pingDirect(pc.ip, pc.port)?.let { latency ->
            return ResolvedPC(pc, latency)
        }
        val discovered = discoverUdp(pc.deviceId) ?: return null
        val updated = pc.copy(ip = discovered.first, port = discovered.second)
        store.updateCachedIP(updated.ip, updated.port)
        val latency = pingDirect(updated.ip, updated.port) ?: 2L
        return ResolvedPC(updated, latency)
    }
}
