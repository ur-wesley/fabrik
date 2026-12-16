package io.w4y.fabrik.android.notifications

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.content.ContextCompat

/**
 * Lightweight data-sync foreground service that keeps the WebSocket session alive while the app
 * is backgrounded and notifications are enabled. Shows only a silent minimal ongoing notice.
 *
 * Start is best-effort: Android 12+ may reject a background start, in which case the service
 * stops itself instead of crashing the app.
 */
class FabrikConnectionForegroundService : Service() {
    private lateinit var notificationManager: FabrikNotificationManager

    override fun onCreate() {
        super.onCreate()
        notificationManager = FabrikNotificationManager(this)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val envName = intent?.getStringExtra(EXTRA_ENV_NAME).orEmpty()
        val notification = notificationManager.buildKeepAliveNotification(envName)
        val started = runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                startForeground(
                    FabrikNotificationManager.NOTIFICATION_ID_KEEPALIVE,
                    notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC,
                )
            } else {
                startForeground(FabrikNotificationManager.NOTIFICATION_ID_KEEPALIVE, notification)
            }
        }.isSuccess
        if (!started) {
            stopSelf()
            return START_NOT_STICKY
        }
        return START_NOT_STICKY
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        private const val EXTRA_ENV_NAME = "io.w4y.fabrik.android.extra.ENV_NAME"

        /** Starts (or refreshes) the keepalive service; false when Android refuses the start. */
        fun start(context: Context, environmentName: String): Boolean = runCatching {
            val intent = Intent(context, FabrikConnectionForegroundService::class.java).apply {
                putExtra(EXTRA_ENV_NAME, environmentName)
            }
            ContextCompat.startForegroundService(context, intent)
        }.isSuccess

        /** Stops the keepalive service and removes its ongoing notice. */
        fun stop(context: Context) {
            runCatching {
                context.stopService(Intent(context, FabrikConnectionForegroundService::class.java))
            }
        }
    }
}
