package io.w4y.fabrik.android.notifications

import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import java.time.Instant
import java.time.ZoneId
import java.time.ZoneOffset
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class NotificationPreferencesTest {
    @Test
    fun foregroundSuppressesEveryKind() {
        val preferences = NotificationPreferences()
        NotificationEventKind.entries.forEach { kind ->
            assertFalse(
                preferences.shouldNotify(
                    nowEpochMs = 1_000L,
                    isAppForeground = true,
                    kind = kind,
                ),
                "Expected foreground to suppress $kind",
            )
        }
    }

    @Test
    fun backgroundNotifiesEveryKindWhenEnabledAndSnoozeIsClear() {
        val preferences = NotificationPreferences()
        NotificationEventKind.entries.forEach { kind ->
            assertTrue(
                preferences.shouldNotify(
                    nowEpochMs = 1_000L,
                    isAppForeground = false,
                    kind = kind,
                ),
                "Expected background to notify for $kind",
            )
        }
    }

    @Test
    fun disabledSuppressesEveryKindWhenBackgrounded() {
        val preferences = NotificationPreferences(enabled = false)
        NotificationEventKind.entries.forEach { kind ->
            assertFalse(preferences.shouldNotify(1_000L, isAppForeground = false, kind = kind))
        }
    }

    @Test
    fun activeSnoozeSuppressesAndExpiredSnoozeAllowsNotifications() {
        val preferences = NotificationPreferences(snoozedUntilEpochMs = 10_000L)
        assertTrue(preferences.isSnoozed(9_999L))
        assertFalse(preferences.isSnoozed(10_000L))
        assertFalse(
            preferences.shouldNotify(
                nowEpochMs = 5_000L,
                isAppForeground = false,
                kind = NotificationEventKind.REPLY_DONE,
            ),
        )
        assertTrue(
            preferences.shouldNotify(
                nowEpochMs = 10_000L,
                isAppForeground = false,
                kind = NotificationEventKind.REPLY_DONE,
            ),
        )
    }

    @Test
    fun eachKindToggleIsIndependent() {
        val noReply = NotificationPreferences(notifyReplyDone = false)
        assertFalse(noReply.shouldNotify(0L, false, NotificationEventKind.REPLY_DONE))
        assertTrue(noReply.shouldNotify(0L, false, NotificationEventKind.NEEDS_ATTENTION))
        assertTrue(noReply.shouldNotify(0L, false, NotificationEventKind.TURN_ERROR))

        val noAttention = NotificationPreferences(notifyNeedsAttention = false)
        assertTrue(noAttention.shouldNotify(0L, false, NotificationEventKind.REPLY_DONE))
        assertFalse(noAttention.shouldNotify(0L, false, NotificationEventKind.NEEDS_ATTENTION))
        assertTrue(noAttention.shouldNotify(0L, false, NotificationEventKind.TURN_ERROR))

        val noError = NotificationPreferences(notifyTurnError = false)
        assertTrue(noError.shouldNotify(0L, false, NotificationEventKind.REPLY_DONE))
        assertTrue(noError.shouldNotify(0L, false, NotificationEventKind.NEEDS_ATTENTION))
        assertFalse(noError.shouldNotify(0L, false, NotificationEventKind.TURN_ERROR))
    }

    @Test
    fun untilTomorrowMorningEveningRollsToNextDayEightAm() {
        val now = Instant.parse("2026-01-10T22:30:00Z").toEpochMilli()
        val expected = Instant.parse("2026-01-11T08:00:00Z").toEpochMilli()
        assertEquals(expected, computeUntilTomorrowMorningEpochMs(now, ZoneOffset.UTC))
    }

    @Test
    fun untilTomorrowMorningBeforeEightUsesSameMorning() {
        val now = Instant.parse("2026-01-10T06:00:00Z").toEpochMilli()
        val expected = Instant.parse("2026-01-10T08:00:00Z").toEpochMilli()
        assertEquals(expected, computeUntilTomorrowMorningEpochMs(now, ZoneOffset.UTC))
    }

    @Test
    fun untilTomorrowMorningExactlyAtEightUsesNextDay() {
        val now = Instant.parse("2026-01-10T08:00:00Z").toEpochMilli()
        val expected = Instant.parse("2026-01-11T08:00:00Z").toEpochMilli()
        assertEquals(expected, computeUntilTomorrowMorningEpochMs(now, ZoneOffset.UTC))
    }

    @Test
    fun untilTomorrowMorningRespectsLocalZoneAndOffset() {
        val berlin = ZoneId.of("Europe/Berlin")
        val now = Instant.parse("2026-01-10T22:00:00Z").toEpochMilli()
        val expected = Instant.parse("2026-01-11T07:00:00Z").toEpochMilli()
        assertEquals(expected, computeUntilTomorrowMorningEpochMs(now, berlin))
    }

    @Test
    fun inMemoryStoreTracksSnoozeAndKindToggles() {
        val store = InMemoryNotificationPreferencesStore()
        assertTrue(store.preferences.value.enabled)

        store.snoozeFor(durationMs = 3_600_000L, nowEpochMs = 1_000L)
        assertEquals(3_601_000L, store.preferences.value.snoozedUntilEpochMs)
        assertTrue(store.preferences.value.isSnoozed(1_001L))
        assertEquals(FabrikNotificationStatus.SNOOZED, store.preferences.value.bellStatus(1_001L))

        store.setNotifyReplyDone(false)
        store.setNotifyNeedsAttention(false)
        store.setNotifyTurnError(false)
        val updated = store.preferences.value
        assertFalse(updated.notifyReplyDone)
        assertFalse(updated.notifyNeedsAttention)
        assertFalse(updated.notifyTurnError)

        store.clearSnooze()
        assertEquals(FabrikNotificationStatus.ACTIVE, store.preferences.value.bellStatus(1_001L))
        store.setEnabled(false)
        assertEquals(FabrikNotificationStatus.OFF, store.preferences.value.bellStatus(1_001L))
        assertEquals(FabrikNotificationStatus.OFF, store.preferences.value.bellStatus(999_999_999L))
    }

    @Test
    fun requestedOsPermissionFlagDefaultsFalseAndPersistsChanges() {
        val store = InMemoryNotificationPreferencesStore()
        assertFalse(store.preferences.value.hasRequestedOsPermission)

        store.setHasRequestedOsPermission(true)
        assertTrue(store.preferences.value.hasRequestedOsPermission)

        store.setHasRequestedOsPermission(false)
        assertFalse(store.preferences.value.hasRequestedOsPermission)
    }

    @Test
    fun bellReturnsToActiveAtTheSnoozeDeadline() {
        val preferences = NotificationPreferences(snoozedUntilEpochMs = 10_000L)
        assertEquals(FabrikNotificationStatus.SNOOZED, preferences.bellStatus(9_999L, osPermissionGranted = true))
        assertEquals(FabrikNotificationStatus.ACTIVE, preferences.bellStatus(10_000L, osPermissionGranted = true))
    }

    @Test
    fun bellShowsOffWhenOsPermissionIsMissingEvenIfFabrikIsEnabled() {
        val preferences = NotificationPreferences(
            enabled = true,
            snoozedUntilEpochMs = 10_000L,
        )
        assertEquals(
            FabrikNotificationStatus.OFF,
            preferences.bellStatus(nowEpochMs = 5_000L, osPermissionGranted = false),
        )
        assertEquals(
            FabrikNotificationStatus.SNOOZED,
            preferences.bellStatus(nowEpochMs = 5_000L, osPermissionGranted = true),
        )
    }
}
