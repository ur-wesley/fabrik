package io.w4y.fabrik.android.notifications

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Settings
import androidx.core.app.ActivityCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Reads the live OS notification permission state into a testable [NotificationPermissionSnapshot]. */
@SuppressLint("InlinedApi")
fun readNotificationPermissionSnapshot(context: Context): NotificationPermissionSnapshot {
    val sdkInt = Build.VERSION.SDK_INT
    val runtimeGranted = sdkInt < POST_NOTIFICATIONS_SDK_INT ||
        ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.POST_NOTIFICATIONS,
        ) == PackageManager.PERMISSION_GRANTED
    val activity = context.findActivity()
    val shouldShowRationale = activity != null &&
        sdkInt >= POST_NOTIFICATIONS_SDK_INT &&
        ActivityCompat.shouldShowRequestPermissionRationale(
            activity,
            Manifest.permission.POST_NOTIFICATIONS,
        )
    return NotificationPermissionSnapshot(
        sdkInt = sdkInt,
        runtimeGranted = runtimeGranted,
        systemNotificationsEnabled = NotificationManagerCompat.from(context).areNotificationsEnabled(),
        shouldShowRationale = shouldShowRationale,
    )
}

/** Opens this app's Android notification settings page, best-effort. */
fun openAppNotificationSettings(context: Context) {
    val intent = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
        .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    runCatching { context.startActivity(intent) }
}

/** Walks [ContextWrapper] chains to the hosting [Activity], if any. */
tailrec fun Context.findActivity(): Activity? = when (this) {
    is Activity -> this
    is ContextWrapper -> baseContext.findActivity()
    else -> null
}

/** Observable OS notification readiness used by the header bell and keepalive coordinator. */
class NotificationPermissionMonitor(context: Context) {
    private val appContext: Context = context.applicationContext
    private val _ready = MutableStateFlow(computeReady())

    /** True when the OS currently allows Fabrik to post notifications. */
    val ready: StateFlow<Boolean> = _ready.asStateFlow()

    /** Re-reads the OS state and returns whether notifications can be posted now. */
    fun refresh(): Boolean {
        val nowReady = computeReady()
        _ready.value = nowReady
        return nowReady
    }

    private fun computeReady(): Boolean {
        val snapshot = readNotificationPermissionSnapshot(appContext)
        return canPostNotifications(
            sdkInt = snapshot.sdkInt,
            runtimeGranted = snapshot.runtimeGranted,
            systemNotificationsEnabled = snapshot.systemNotificationsEnabled,
        )
    }
}
