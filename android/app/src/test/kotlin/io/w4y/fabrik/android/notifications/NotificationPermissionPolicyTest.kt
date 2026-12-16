package io.w4y.fabrik.android.notifications

import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class NotificationPermissionPolicyTest {
    @Test
    fun autoPromptRequestsOnceOnAndroid13PlusWhenNotificationsAreEnabled() {
        assertTrue(
            shouldAutoRequestNotificationPermission(
                sdkInt = 34,
                enabled = true,
                runtimeGranted = false,
                hasRequestedOsPermission = false,
            ),
        )
        assertFalse(
            shouldAutoRequestNotificationPermission(
                sdkInt = 34,
                enabled = true,
                runtimeGranted = false,
                hasRequestedOsPermission = true,
            ),
            "A previous denial must never trigger an automatic prompt loop",
        )
        assertFalse(
            shouldAutoRequestNotificationPermission(
                sdkInt = 34,
                enabled = true,
                runtimeGranted = true,
                hasRequestedOsPermission = false,
            ),
        )
        assertFalse(
            shouldAutoRequestNotificationPermission(
                sdkInt = 34,
                enabled = false,
                runtimeGranted = false,
                hasRequestedOsPermission = false,
            ),
        )
        assertFalse(
            shouldAutoRequestNotificationPermission(
                sdkInt = 32,
                enabled = true,
                runtimeGranted = false,
                hasRequestedOsPermission = false,
            ),
            "Android 12 and older have no POST_NOTIFICATIONS runtime prompt",
        )
    }

    @Test
    fun missingOsPermissionForcesTheOffBellAndBlocksTestAlerts() {
        val preferences = NotificationPreferences()
        assertEquals(
            FabrikNotificationStatus.OFF,
            preferences.bellStatus(nowEpochMs = 1_000L, osPermissionGranted = false),
        )
        assertEquals(
            FabrikNotificationStatus.ACTIVE,
            preferences.bellStatus(nowEpochMs = 1_000L, osPermissionGranted = true),
        )

        val missingRuntime = snapshot(sdkInt = 34, runtimeGranted = false)
        assertFalse(canSendTestNotification(missingRuntime))
        assertFalse(missingRuntime.systemReady)
        assertTrue(missingRuntime.needsRuntimePermission)

        val systemOff = snapshot(sdkInt = 34, runtimeGranted = true, systemEnabled = false)
        assertFalse(canSendTestNotification(systemOff))

        val ready = snapshot(sdkInt = 34, runtimeGranted = true, systemEnabled = true)
        assertTrue(canSendTestNotification(ready))
        assertTrue(ready.systemReady)
        assertFalse(ready.needsRuntimePermission)
    }

    @Test
    fun permissionActionAsksRuntimePromptUntilPermanentlyDeniedThenOpensSettings() {
        val freshInstall = snapshot(sdkInt = 34, runtimeGranted = false, shouldShowRationale = false)
        assertEquals(
            NotificationPermissionAction.REQUEST_PERMISSION,
            notificationPermissionAction(freshInstall, hasRequestedOsPermission = false),
        )
        assertEquals(
            NotificationPermissionAction.REQUEST_PERMISSION,
            notificationPermissionAction(
                freshInstall.copy(shouldShowRationale = true),
                hasRequestedOsPermission = true,
            ),
        )
        assertEquals(
            NotificationPermissionAction.OPEN_SYSTEM_SETTINGS,
            notificationPermissionAction(freshInstall, hasRequestedOsPermission = true),
        )

        val systemDisabled = snapshot(sdkInt = 34, runtimeGranted = true, systemEnabled = false)
        assertEquals(
            NotificationPermissionAction.OPEN_SYSTEM_SETTINGS,
            notificationPermissionAction(systemDisabled, hasRequestedOsPermission = true),
        )

        val ready = snapshot(sdkInt = 34, runtimeGranted = true, systemEnabled = true)
        assertEquals(
            NotificationPermissionAction.NONE,
            notificationPermissionAction(ready, hasRequestedOsPermission = true),
        )
    }

    @Test
    fun preAndroid13OnlyNeedsSystemNotificationsEnabled() {
        assertTrue(canPostNotifications(sdkInt = 32, runtimeGranted = false, systemNotificationsEnabled = true))
        assertFalse(canPostNotifications(sdkInt = 32, runtimeGranted = false, systemNotificationsEnabled = false))
        val ready = snapshot(sdkInt = 32, runtimeGranted = false, systemEnabled = true)
        assertFalse(ready.needsRuntimePermission)
        assertEquals(
            NotificationPermissionAction.NONE,
            notificationPermissionAction(ready, hasRequestedOsPermission = false),
        )
    }

    @Test
    fun permanentDenialDistinguishesFreshInstallFromDeniedPrompt() {
        assertFalse(
            isNotificationPermissionPermanentlyDenied(
                sdkInt = 34,
                runtimeGranted = false,
                hasRequestedOsPermission = false,
                shouldShowRationale = false,
            ),
        )
        assertTrue(
            isNotificationPermissionPermanentlyDenied(
                sdkInt = 34,
                runtimeGranted = false,
                hasRequestedOsPermission = true,
                shouldShowRationale = false,
            ),
        )
        assertFalse(
            isNotificationPermissionPermanentlyDenied(
                sdkInt = 34,
                runtimeGranted = true,
                hasRequestedOsPermission = true,
                shouldShowRationale = false,
            ),
        )
    }

    private fun snapshot(
        sdkInt: Int,
        runtimeGranted: Boolean,
        systemEnabled: Boolean = true,
        shouldShowRationale: Boolean = false,
    ): NotificationPermissionSnapshot = NotificationPermissionSnapshot(
        sdkInt = sdkInt,
        runtimeGranted = runtimeGranted,
        systemNotificationsEnabled = systemEnabled,
        shouldShowRationale = shouldShowRationale,
    )
}
