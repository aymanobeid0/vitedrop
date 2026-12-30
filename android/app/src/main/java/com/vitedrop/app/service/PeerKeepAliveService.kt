package com.vitedrop.app.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import com.vitedrop.app.R
import com.vitedrop.app.data.PairingStore
import com.vitedrop.app.net.PeerSocketManager
import com.vitedrop.app.ui.MainActivity

/**
 * Silent foreground service that keeps the ViteDrop WebSocket alive when the screen turns off.
 */
class PeerKeepAliveService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        createChannel()
        val pc = PairingStore(this).getPairedPC()
        if (pc == null) {
            stopSelf(startId)
            return START_NOT_STICKY
        }

        val notif = buildSilentNotification(pc.deviceName)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIF_ID, notif)
        }

        PeerSocketManager.ensureConnected(applicationContext)
        return START_STICKY
    }

    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val ch = NotificationChannel(CHANNEL_ID, "ViteDrop Connection", NotificationManager.IMPORTANCE_MIN).apply {
                setShowBadge(false)
            }
            nm.createNotificationChannel(ch)
        }
    }

    private fun buildSilentNotification(pcName: String): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        val pi = PendingIntent.getActivity(
            this,
            NOTIF_ID,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_vitedrop_small)
            .setContentTitle("ViteDrop ready")
            .setContentText("Connected to $pcName")
            .setOngoing(true)
            .setSilent(true)
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setContentIntent(pi)
            .build()
    }

    companion object {
        private const val CHANNEL_ID = "vitedrop_keepalive"
        private const val NOTIF_ID = 4588

        fun start(context: Context) {
            if (PairingStore(context).getPairedPC() == null) return
            val intent = Intent(context, PeerKeepAliveService::class.java)
            runCatching {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    context.startForegroundService(intent)
                } else {
                    context.startService(intent)
                }
            }
        }

        fun stop(context: Context) {
            runCatching {
                context.stopService(Intent(context, PeerKeepAliveService::class.java))
            }
        }
    }
}
