package io.w4y.fabrik.android.notifications

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.w4y.fabrik.android.FabrikApplication

/**
 * Handles the quick actions on chat alert notifications: snooze for one hour or deactivate
 * background notifications. Explicit, non-exported broadcast receiver.
 */
class NotificationActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as? FabrikApplication ?: return
        val store = app.container.notificationPreferencesStore
        val manager = FabrikNotificationManager(context)
        when (intent.action) {
            ACTION_SNOOZE_1H -> {
                store.snoozeFor(ONE_HOUR_MS, System.currentTimeMillis())
                manager.cancelAlert()
            }

            ACTION_DEACTIVATE -> {
                store.setEnabled(false)
                manager.cancelAlert()
                FabrikConnectionForegroundService.stop(context)
            }
        }
    }

    companion object {
        const val ACTION_SNOOZE_1H = "io.w4y.fabrik.android.notifications.action.SNOOZE_1H"
        const val ACTION_DEACTIVATE = "io.w4y.fabrik.android.notifications.action.DEACTIVATE"
        const val ONE_HOUR_MS = 60L * 60L * 1000L
    }
}
