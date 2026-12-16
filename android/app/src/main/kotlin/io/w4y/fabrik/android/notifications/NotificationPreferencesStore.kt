package io.w4y.fabrik.android.notifications

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Kinds of background-worthy chat events. */
enum class NotificationEventKind {
    REPLY_DONE,
    NEEDS_ATTENTION,
    TURN_ERROR,
}

/**
 * Pure notification policy: enabled flag, optional snooze deadline and per-kind toggles.
 * Every decision method is side-effect free and unit-tested.
 */
data class NotificationPreferences(
    val enabled: Boolean = true,
    val snoozedUntilEpochMs: Long? = null,
    val notifyReplyDone: Boolean = true,
    val notifyNeedsAttention: Boolean = true,
    val notifyTurnError: Boolean = true,
    val hasRequestedOsPermission: Boolean = false,
) {
    /** True while [nowEpochMs] is strictly before the active snooze deadline. */
    fun isSnoozed(nowEpochMs: Long): Boolean {
        val until = snoozedUntilEpochMs ?: return false
        return nowEpochMs < until
    }

    /** True only when the app is backgrounded and this exact [kind] is allowed right now. */
    fun shouldNotify(
        nowEpochMs: Long,
        isAppForeground: Boolean,
        kind: NotificationEventKind,
    ): Boolean {
        if (isAppForeground || !enabled || isSnoozed(nowEpochMs)) return false
        return when (kind) {
            NotificationEventKind.REPLY_DONE -> notifyReplyDone
            NotificationEventKind.NEEDS_ATTENTION -> notifyNeedsAttention
            NotificationEventKind.TURN_ERROR -> notifyTurnError
        }
    }

    /** Header bell presentation at [nowEpochMs]. Missing OS permission shows the muted bell. */
    fun bellStatus(
        nowEpochMs: Long,
        osPermissionGranted: Boolean = true,
    ): FabrikNotificationStatus = when {
        !enabled || !osPermissionGranted -> FabrikNotificationStatus.OFF
        isSnoozed(nowEpochMs) -> FabrikNotificationStatus.SNOOZED
        else -> FabrikNotificationStatus.ACTIVE
    }
}

/** Observable storage for [NotificationPreferences]. */
interface NotificationPreferencesStore {
    /** Current preferences. */
    val preferences: StateFlow<NotificationPreferences>

    /** Master switch for background notifications. */
    fun setEnabled(enabled: Boolean)

    /** Snoozes notifications for [durationMs] starting at [nowEpochMs]. */
    fun snoozeFor(durationMs: Long, nowEpochMs: Long)

    /** Snoozes notifications until [epochMs]. */
    fun snoozeUntil(epochMs: Long)

    /** Clears any active snooze immediately. */
    fun clearSnooze()

    /** Toggles reply-finished alerts. */
    fun setNotifyReplyDone(enabled: Boolean)

    /** Toggles permission/question alerts. */
    fun setNotifyNeedsAttention(enabled: Boolean)

    /** Toggles turn-error alerts. */
    fun setNotifyTurnError(enabled: Boolean)

    /** Records that the Android 13+ runtime permission prompt was shown once. */
    fun setHasRequestedOsPermission(requested: Boolean)
}

/**
 * Computes the next 8:00 AM in [zoneId] after [nowEpochMs]: today when it is still before 8:00,
 * otherwise the following morning.
 */
fun computeUntilTomorrowMorningEpochMs(nowEpochMs: Long, zoneId: ZoneId): Long {
    val now: ZonedDateTime = Instant.ofEpochMilli(nowEpochMs).atZone(zoneId)
    val todayMorning = now.toLocalDate().atTime(MORNING_HOUR, 0).atZone(zoneId)
    val target = if (todayMorning.toInstant().isAfter(now.toInstant())) {
        todayMorning
    } else {
        now.toLocalDate().plusDays(1).atTime(MORNING_HOUR, 0).atZone(zoneId)
    }
    return target.toInstant().toEpochMilli()
}

/** [NotificationPreferencesStore] persisted in private SharedPreferences. */
class SharedPrefsNotificationPreferencesStore(context: Context) : NotificationPreferencesStore {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private val _preferences = MutableStateFlow(read())
    override val preferences: StateFlow<NotificationPreferences> = _preferences.asStateFlow()

    override fun setEnabled(enabled: Boolean) = update { it.copy(enabled = enabled) }

    override fun snoozeFor(durationMs: Long, nowEpochMs: Long) {
        val safeDuration = durationMs.coerceAtLeast(0L)
        update { it.copy(snoozedUntilEpochMs = nowEpochMs + safeDuration) }
    }

    override fun snoozeUntil(epochMs: Long) = update { it.copy(snoozedUntilEpochMs = epochMs) }

    override fun clearSnooze() = update { it.copy(snoozedUntilEpochMs = null) }

    override fun setNotifyReplyDone(enabled: Boolean) = update { it.copy(notifyReplyDone = enabled) }

    override fun setNotifyNeedsAttention(enabled: Boolean) =
        update { it.copy(notifyNeedsAttention = enabled) }

    override fun setNotifyTurnError(enabled: Boolean) = update { it.copy(notifyTurnError = enabled) }

    override fun setHasRequestedOsPermission(requested: Boolean) =
        update { it.copy(hasRequestedOsPermission = requested) }

    private fun update(transform: (NotificationPreferences) -> NotificationPreferences) {
        val next = transform(_preferences.value)
        _preferences.value = next
        persist(next)
    }

    private fun read(): NotificationPreferences {
        val snoozedUntil = prefs.getLong(KEY_SNOOZED_UNTIL, 0L).takeIf { it > 0L }
        return NotificationPreferences(
            enabled = prefs.getBoolean(KEY_ENABLED, true),
            snoozedUntilEpochMs = snoozedUntil,
            notifyReplyDone = prefs.getBoolean(KEY_REPLY_DONE, true),
            notifyNeedsAttention = prefs.getBoolean(KEY_NEEDS_ATTENTION, true),
            notifyTurnError = prefs.getBoolean(KEY_TURN_ERROR, true),
            hasRequestedOsPermission = prefs.getBoolean(KEY_HAS_REQUESTED_OS_PERMISSION, false),
        )
    }

    private fun persist(value: NotificationPreferences) {
        prefs.edit {
            putBoolean(KEY_ENABLED, value.enabled)
            val until = value.snoozedUntilEpochMs
            if (until != null && until > 0L) {
                putLong(KEY_SNOOZED_UNTIL, until)
            } else {
                remove(KEY_SNOOZED_UNTIL)
            }
            putBoolean(KEY_REPLY_DONE, value.notifyReplyDone)
            putBoolean(KEY_NEEDS_ATTENTION, value.notifyNeedsAttention)
            putBoolean(KEY_TURN_ERROR, value.notifyTurnError)
            putBoolean(KEY_HAS_REQUESTED_OS_PERMISSION, value.hasRequestedOsPermission)
        }
    }

    private companion object {
        const val PREFS_NAME = "fabrik_notifications"
        const val KEY_ENABLED = "enabled"
        const val KEY_SNOOZED_UNTIL = "snoozed_until_epoch_ms"
        const val KEY_REPLY_DONE = "notify_reply_done"
        const val KEY_NEEDS_ATTENTION = "notify_needs_attention"
        const val KEY_TURN_ERROR = "notify_turn_error"
        const val KEY_HAS_REQUESTED_OS_PERMISSION = "has_requested_os_permission"
    }
}

/** In-memory [NotificationPreferencesStore] for tests and previews. */
class InMemoryNotificationPreferencesStore(
    initial: NotificationPreferences = NotificationPreferences(),
) : NotificationPreferencesStore {
    private val _preferences = MutableStateFlow(initial)
    override val preferences: StateFlow<NotificationPreferences> = _preferences.asStateFlow()

    override fun setEnabled(enabled: Boolean) {
        _preferences.value = _preferences.value.copy(enabled = enabled)
    }

    override fun snoozeFor(durationMs: Long, nowEpochMs: Long) {
        _preferences.value = _preferences.value.copy(
            snoozedUntilEpochMs = nowEpochMs + durationMs.coerceAtLeast(0L),
        )
    }

    override fun snoozeUntil(epochMs: Long) {
        _preferences.value = _preferences.value.copy(snoozedUntilEpochMs = epochMs)
    }

    override fun clearSnooze() {
        _preferences.value = _preferences.value.copy(snoozedUntilEpochMs = null)
    }

    override fun setNotifyReplyDone(enabled: Boolean) {
        _preferences.value = _preferences.value.copy(notifyReplyDone = enabled)
    }

    override fun setNotifyNeedsAttention(enabled: Boolean) {
        _preferences.value = _preferences.value.copy(notifyNeedsAttention = enabled)
    }

    override fun setNotifyTurnError(enabled: Boolean) {
        _preferences.value = _preferences.value.copy(notifyTurnError = enabled)
    }

    override fun setHasRequestedOsPermission(requested: Boolean) {
        _preferences.value = _preferences.value.copy(hasRequestedOsPermission = requested)
    }
}

private const val MORNING_HOUR = 8
