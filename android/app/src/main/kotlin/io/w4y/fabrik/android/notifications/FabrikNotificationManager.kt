package io.w4y.fabrik.android.notifications

import android.annotation.SuppressLint
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import io.w4y.fabrik.android.MainActivity
import io.w4y.fabrik.android.R

/**
 * Posts Android notifications for background chat activity and the silent connection keepalive.
 *
 * All posting paths are permission-checked and failure-tolerant: a revoked notification
 * permission or an OEM notification restriction never throws into the chat pipeline.
 */
class FabrikNotificationManager(context: Context) : ChatNotificationSink {
    private val appContext: Context = context.applicationContext

    init {
        ensureChannels()
    }

    /** Creates the high-importance chat-alert and silent keepalive channels on API 26+. */
    fun ensureChannels() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val manager = notificationManager() ?: return
        // Channel importance is immutable after creation, so migrate to a fresh high-importance id.
        manager.deleteNotificationChannel(LEGACY_CHANNEL_CHAT_ALERTS)
        val alerts = NotificationChannel(
            CHANNEL_CHAT_ALERTS,
            CHANNEL_CHAT_ALERTS_NAME,
            NotificationManager.IMPORTANCE_HIGH,
        ).apply {
            description = "Alerts when a reply is ready, a prompt needs you, or a turn fails."
            setShowBadge(true)
            enableVibration(true)
            lockscreenVisibility = Notification.VISIBILITY_PRIVATE
        }
        val keepAlive = NotificationChannel(
            CHANNEL_CONNECTION_KEEPALIVE,
            CHANNEL_CONNECTION_KEEPALIVE_NAME,
            NotificationManager.IMPORTANCE_MIN,
        ).apply {
            description = "Silent keepalive while Fabrik stays connected in the background."
            setShowBadge(false)
            setSound(null, null)
            enableVibration(false)
        }
        manager.createNotificationChannels(listOf(alerts, keepAlive))
    }

    /** True when the OS allows Fabrik to post notifications right now. */
    fun canPostNotifications(): Boolean = readNotificationPermissionSnapshot(appContext).systemReady

    override fun notify(
        sessionId: String,
        title: String,
        kind: NotificationEventKind,
        message: String,
    ) {
        if (!canPostNotifications()) return
        val text = message.ifBlank { defaultMessage(kind) }
        postAlert(buildAlertNotification(sessionId, title, text))
    }

    /** Posts an immediate sample alert so the user can verify sound, banner and actions. */
    fun postTestNotification(): Boolean {
        if (!canPostNotifications()) return false
        val notification = buildAlertNotification(
            sessionId = TEST_SESSION_ID,
            title = TEST_TITLE,
            text = TEST_MESSAGE,
        )
        return postAlert(notification)
    }

    private fun buildAlertNotification(sessionId: String, title: String, text: String): Notification =
        NotificationCompat.Builder(appContext, CHANNEL_CHAT_ALERTS)
            .setSmallIcon(R.drawable.ic_launcher_monochrome)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setAutoCancel(true)
            .setContentIntent(openSessionPendingIntent(sessionId))
            .addAction(
                0,
                ACTION_LABEL_SNOOZE,
                actionPendingIntent(NotificationActionReceiver.ACTION_SNOOZE_1H, REQUEST_SNOOZE_1H),
            )
            .addAction(
                0,
                ACTION_LABEL_TURN_OFF,
                actionPendingIntent(NotificationActionReceiver.ACTION_DEACTIVATE, REQUEST_DEACTIVATE),
            )
            .build()

    /** Removes the currently posted chat alert (if any). */
    fun cancelAlert() {
        runCatching {
            NotificationManagerCompat.from(appContext).cancel(NOTIFICATION_ID_ALERT)
        }
    }

    /** Clears delivered chat alerts when the app returns to the foreground. */
    fun clearDeliveredAlerts() {
        cancelAlert()
    }

    /** Builds the silent ongoing notice shown while the connection keepalive service runs. */
    fun buildKeepAliveNotification(environmentName: String): Notification {
        val envLabel = environmentName.trim().ifBlank { "environment" }
        return NotificationCompat.Builder(appContext, CHANNEL_CONNECTION_KEEPALIVE)
            .setSmallIcon(R.drawable.ic_launcher_monochrome)
            .setContentTitle(appContext.getString(R.string.app_name))
            .setContentText("Connected to $envLabel")
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setOngoing(true)
            .setSilent(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setContentIntent(openAppPendingIntent())
            .addAction(
                0,
                ACTION_LABEL_TURN_OFF,
                actionPendingIntent(NotificationActionReceiver.ACTION_DEACTIVATE, REQUEST_DEACTIVATE),
            )
            .build()
    }

    @SuppressLint("MissingPermission")
    private fun postAlert(notification: Notification): Boolean = runCatching {
        NotificationManagerCompat.from(appContext).notify(NOTIFICATION_ID_ALERT, notification)
    }.isSuccess

    private fun notificationManager(): NotificationManager? =
        appContext.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager

    private fun openSessionPendingIntent(sessionId: String): PendingIntent {
        val intent = Intent(appContext, MainActivity::class.java).apply {
            action = ACTION_OPEN_SESSION
            putExtra(EXTRA_SESSION_ID, sessionId)
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(appContext, REQUEST_OPEN_SESSION, intent, PENDING_FLAGS)
    }

    private fun openAppPendingIntent(): PendingIntent {
        val intent = Intent(appContext, MainActivity::class.java).apply {
            action = ACTION_OPEN_APP
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        return PendingIntent.getActivity(appContext, REQUEST_OPEN_APP, intent, PENDING_FLAGS)
    }

    private fun actionPendingIntent(action: String, requestCode: Int): PendingIntent {
        val intent = Intent(appContext, NotificationActionReceiver::class.java).apply {
            this.action = action
        }
        return PendingIntent.getBroadcast(appContext, requestCode, intent, PENDING_FLAGS)
    }

    companion object {
        const val CHANNEL_CHAT_ALERTS = "fabrik_chat_alerts_v2"
        const val CHANNEL_CONNECTION_KEEPALIVE = "fabrik_connection_keepalive"
        const val NOTIFICATION_ID_ALERT = 4100
        const val NOTIFICATION_ID_KEEPALIVE = 4101
        const val EXTRA_SESSION_ID = "io.w4y.fabrik.android.extra.SESSION_ID"
        const val TEST_TITLE = "Fabrik test notification"
        const val TEST_MESSAGE =
            "Alerts work. Use Snooze 1h or Turn off below to try the notification actions."

        private const val LEGACY_CHANNEL_CHAT_ALERTS = "fabrik_chat_alerts"
        private const val TEST_SESSION_ID = "test"
        private const val CHANNEL_CHAT_ALERTS_NAME = "Chat updates"
        private const val CHANNEL_CONNECTION_KEEPALIVE_NAME = "Background connection"
        private const val ACTION_OPEN_SESSION = "io.w4y.fabrik.android.action.OPEN_SESSION"
        private const val ACTION_OPEN_APP = "io.w4y.fabrik.android.action.OPEN_APP"
        private const val ACTION_LABEL_SNOOZE = "Snooze 1h"
        private const val ACTION_LABEL_TURN_OFF = "Turn off"
        private const val REQUEST_OPEN_SESSION = 4102
        private const val REQUEST_OPEN_APP = 4103
        private const val REQUEST_SNOOZE_1H = 4104
        private const val REQUEST_DEACTIVATE = 4105
        private const val PENDING_FLAGS =
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE

        /** Default privacy-safe message for a kind when no specific message was provided. */
        fun defaultMessage(kind: NotificationEventKind): String = when (kind) {
            NotificationEventKind.REPLY_DONE -> "Reply ready"
            NotificationEventKind.NEEDS_ATTENTION -> "Needs your attention"
            NotificationEventKind.TURN_ERROR -> "Turn failed"
        }
    }
}
