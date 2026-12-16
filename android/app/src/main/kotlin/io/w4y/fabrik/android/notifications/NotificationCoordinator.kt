package io.w4y.fabrik.android.notifications

import android.content.Context
import io.w4y.fabrik.android.session.ActiveSessionManager
import io.w4y.fabrik.core.network.ws.ConnectionState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.launch

/**
 * Wires [ActiveSessionManager] state to the notification subsystem:
 * relays chat events into [ChatNotificationObserver], keeps the silent keepalive foreground
 * service running while a real session is connected with notifications active and OS-permitted
 * (starting it while the app is still foreground so Android 12+ never rejects the start), and
 * clears delivered alerts when the app returns to the foreground.
 */
class NotificationCoordinator(
    private val context: Context,
    private val scope: CoroutineScope,
    private val sessionManager: ActiveSessionManager,
    private val preferencesStore: NotificationPreferencesStore,
    private val notificationManager: FabrikNotificationManager,
    private val hasOsPermission: () -> Boolean = notificationManager::canPostNotifications,
    private val nowEpochMs: () -> Long = System::currentTimeMillis,
    private val startKeepAlive: (Context, String) -> Boolean = FabrikConnectionForegroundService::start,
    private val stopKeepAlive: (Context) -> Unit = FabrikConnectionForegroundService::stop,
) {
    private val observer = ChatNotificationObserver(
        preferencesStore = preferencesStore,
        isAppForeground = sessionManager.isAppForeground,
        workspaceState = sessionManager.workspaceState,
        sink = notificationManager,
        nowEpochMs = nowEpochMs,
    )

    private var jobs: List<Job> = emptyList()
    private var keepAliveActive = false
    private var keepAliveEnvironment: String? = null
    private var latestState: KeepAliveState? = null

    /** Begins observing session events and connection/preference changes. Idempotent. */
    fun start() {
        if (jobs.isNotEmpty()) return
        val keepAliveState = combine(
            sessionManager.isAppForeground,
            sessionManager.connectionState,
            sessionManager.activeEnvironmentId,
            sessionManager.isDemoMode,
            preferencesStore.preferences,
        ) { foreground, connection, envId, demo, preferences ->
            KeepAliveState(
                foreground = foreground,
                connected = connection is ConnectionState.Connected,
                environmentId = envId,
                demo = demo,
                environmentName = null,
                preferences = preferences,
            )
        }.combine(sessionManager.workspaceState) { state, workspace ->
            state.copy(environmentName = workspace.environmentName)
        }
        jobs = listOf(
            observer.observe(scope, sessionManager.events),
            scope.launch {
                sessionManager.isAppForeground.collect { foreground ->
                    if (foreground) notificationManager.clearDeliveredAlerts()
                }
            },
            scope.launch {
                keepAliveState.collect(::applyState)
            },
        )
    }

    /** Re-evaluates keepalive after the OS notification permission changes. */
    fun refresh() {
        latestState?.let(::applyState)
    }

    private fun applyState(state: KeepAliveState) {
        latestState = state
        val preferences = state.preferences
        if (!preferences.enabled || preferences.isSnoozed(nowEpochMs())) {
            notificationManager.cancelAlert()
        }
        if (!shouldKeepAlive(state)) {
            stopKeepAliveNow()
            return
        }
        val envName = state.environmentName?.takeIf { it.isNotBlank() } ?: "environment"
        if (keepAliveActive && keepAliveEnvironment == envName) return
        // Android 12+ only allows starting an FGS from the background within a short grace period;
        // starting while the app is visibly foregrounded is always legal.
        if (!state.foreground && !keepAliveActive) return
        if (!startKeepAlive(context, envName)) return
        keepAliveActive = true
        keepAliveEnvironment = envName
    }

    private fun shouldKeepAlive(state: KeepAliveState): Boolean =
        state.connected &&
            state.environmentId != null &&
            !state.demo &&
            state.preferences.enabled &&
            !state.preferences.isSnoozed(nowEpochMs()) &&
            hasOsPermission()

    private fun stopKeepAliveNow() {
        if (!keepAliveActive) return
        stopKeepAlive(context)
        keepAliveActive = false
        keepAliveEnvironment = null
    }

    private data class KeepAliveState(
        val foreground: Boolean,
        val connected: Boolean,
        val environmentId: String?,
        val demo: Boolean,
        val environmentName: String?,
        val preferences: NotificationPreferences,
    )
}
