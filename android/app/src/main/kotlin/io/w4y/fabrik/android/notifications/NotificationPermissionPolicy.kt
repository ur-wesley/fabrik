package io.w4y.fabrik.android.notifications

/** Android 13 (API 33) introduced the POST_NOTIFICATIONS runtime permission. */
const val POST_NOTIFICATIONS_SDK_INT = 33

/** What the settings UI should offer when OS notifications are not fully available. */
enum class NotificationPermissionAction {
    NONE,
    REQUEST_PERMISSION,
    OPEN_SYSTEM_SETTINGS,
}

/** Immutable OS notification permission snapshot, pure so every decision is unit-testable. */
data class NotificationPermissionSnapshot(
    val sdkInt: Int,
    val runtimeGranted: Boolean,
    val systemNotificationsEnabled: Boolean,
    val shouldShowRationale: Boolean,
) {
    /** True while Android 13+ still requires POST_NOTIFICATIONS to be granted at runtime. */
    val needsRuntimePermission: Boolean
        get() = sdkInt >= POST_NOTIFICATIONS_SDK_INT && !runtimeGranted

    /** True when Fabrik can post notifications right now. */
    val systemReady: Boolean
        get() = canPostNotifications(sdkInt, runtimeGranted, systemNotificationsEnabled)
}

/** True when the runtime permission is satisfied and the user has notifications enabled. */
fun canPostNotifications(
    sdkInt: Int,
    runtimeGranted: Boolean,
    systemNotificationsEnabled: Boolean,
): Boolean = (sdkInt < POST_NOTIFICATIONS_SDK_INT || runtimeGranted) && systemNotificationsEnabled

/**
 * True when Android will no longer show the runtime prompt, so Settings is the only path.
 * A fresh install also reports `shouldShowRationale == false`, so [hasRequestedOsPermission]
 * distinguishes "never asked" from "permanently denied".
 */
fun isNotificationPermissionPermanentlyDenied(
    sdkInt: Int,
    runtimeGranted: Boolean,
    hasRequestedOsPermission: Boolean,
    shouldShowRationale: Boolean,
): Boolean = sdkInt >= POST_NOTIFICATIONS_SDK_INT &&
    !runtimeGranted &&
    hasRequestedOsPermission &&
    !shouldShowRationale

/** True when the app should show the one-time Android 13+ runtime prompt automatically. */
fun shouldAutoRequestNotificationPermission(
    sdkInt: Int,
    enabled: Boolean,
    runtimeGranted: Boolean,
    hasRequestedOsPermission: Boolean,
): Boolean = sdkInt >= POST_NOTIFICATIONS_SDK_INT &&
    enabled &&
    !runtimeGranted &&
    !hasRequestedOsPermission

/** Picks the permission CTA: runtime prompt while askable, system settings otherwise. */
fun notificationPermissionAction(
    snapshot: NotificationPermissionSnapshot,
    hasRequestedOsPermission: Boolean,
): NotificationPermissionAction = when {
    snapshot.systemReady -> NotificationPermissionAction.NONE
    snapshot.needsRuntimePermission && !isNotificationPermissionPermanentlyDenied(
        snapshot.sdkInt,
        snapshot.runtimeGranted,
        hasRequestedOsPermission,
        snapshot.shouldShowRationale,
    ) -> NotificationPermissionAction.REQUEST_PERMISSION

    else -> NotificationPermissionAction.OPEN_SYSTEM_SETTINGS
}

/** True when the one-tap sample alert can be posted right now. */
fun canSendTestNotification(snapshot: NotificationPermissionSnapshot): Boolean =
    snapshot.systemReady
