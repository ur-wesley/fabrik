package io.w4y.fabrik.android

import android.Manifest
import android.annotation.SuppressLint
import android.content.Intent
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.view.WindowCompat
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import io.w4y.fabrik.android.di.AppContainer
import io.w4y.fabrik.android.links.DeepLinkRouter
import io.w4y.fabrik.android.notifications.FabrikNotificationManager
import io.w4y.fabrik.android.notifications.readNotificationPermissionSnapshot
import io.w4y.fabrik.android.notifications.shouldAutoRequestNotificationPermission
import io.w4y.fabrik.android.ui.AppRoute
import io.w4y.fabrik.android.ui.FabrikApp

/** Single-activity entry point for the Fabrik Android remote chat client. */
class MainActivity : ComponentActivity() {
    private val container: AppContainer
        get() = (application as FabrikApplication).container

    private var route by mutableStateOf(AppRoute.ENVIRONMENTS)

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        if (granted) container.notificationPreferencesStore.setEnabled(true)
        container.refreshNotificationPermissionState()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val restored = savedInstanceState?.getString(STATE_ROUTE)?.let(::parseRoute)
        route = when {
            restored == AppRoute.ENVIRONMENTS -> AppRoute.ENVIRONMENTS
            restored == AppRoute.CHAT && container.activeSessionManager.activeSession != null ->
                AppRoute.CHAT

            savedInstanceState == null -> handleColdStart(intent)
            else -> coldStartRoute()
        }
        openSessionFromNotification(intent)
        installForegroundObserver()
        setContent {
            FabrikApp(
                container = container,
                route = route,
                onNavigate = { route = it },
                onWindowThemeChanged = ::syncSystemBars,
            )
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        val pairLink = DeepLinkRouter.extractPairLink(intent)
        if (pairLink != null) {
            route = AppRoute.ENVIRONMENTS
            container.environmentsController.handlePairLinkOrQr(pairLink)
            return
        }
        openSessionFromNotification(intent)
    }

    override fun onResume() {
        super.onResume()
        container.refreshNotificationPermissionState()
        requestNotificationPermissionIfNeeded()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putString(STATE_ROUTE, route.name)
        super.onSaveInstanceState(outState)
    }

    /**
     * Shows the Android 13+ POST_NOTIFICATIONS prompt automatically the first time the app is
     * opened with notifications enabled. Marks the request persisted before launching so a denial
     * never turns into a nagging loop.
     */
    @SuppressLint("InlinedApi")
    private fun requestNotificationPermissionIfNeeded() {
        val store = container.notificationPreferencesStore
        val preferences = store.preferences.value
        val snapshot = readNotificationPermissionSnapshot(this)
        val shouldRequest = shouldAutoRequestNotificationPermission(
            sdkInt = Build.VERSION.SDK_INT,
            enabled = preferences.enabled,
            runtimeGranted = snapshot.runtimeGranted,
            hasRequestedOsPermission = preferences.hasRequestedOsPermission,
        )
        if (!shouldRequest) return
        store.setHasRequestedOsPermission(true)
        notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
    }

    private fun handleColdStart(intent: Intent?): AppRoute {
        val pairLink = DeepLinkRouter.extractPairLink(intent)
        if (pairLink != null) {
            container.environmentsController.handlePairLinkOrQr(pairLink)
            return AppRoute.ENVIRONMENTS
        }
        return coldStartRoute()
    }

    private fun coldStartRoute(): AppRoute =
        if (restoreLastEnvironment()) AppRoute.CHAT else AppRoute.ENVIRONMENTS

    private fun restoreLastEnvironment(): Boolean {
        val manager = container.activeSessionManager
        if (manager.activeSession != null) return true
        val repo = container.environmentRepository
        val activeId = repo.activeEnvironmentId.value
        val env = activeId?.let { id -> repo.environments.value.firstOrNull { it.id == id } }
        val config = env?.let { repo.loadConnectionConfig(it.id, container.appVersion) }
        if (env == null || config == null) return false
        manager.connectToEnvironment(env)
        return true
    }

    private fun openSessionFromNotification(intent: Intent?) {
        val sessionId = intent?.getStringExtra(FabrikNotificationManager.EXTRA_SESSION_ID)
            ?.takeIf { it.isNotBlank() } ?: return
        intent.removeExtra(FabrikNotificationManager.EXTRA_SESSION_ID)
        if (!restoreLastEnvironment()) return
        route = AppRoute.CHAT
        container.activeSessionManager.selectSession(sessionId)
    }

    private fun installForegroundObserver() {
        lifecycle.addObserver(
            object : DefaultLifecycleObserver {
                override fun onStart(owner: LifecycleOwner) {
                    container.activeSessionManager.onAppForeground()
                }

                override fun onStop(owner: LifecycleOwner) {
                    container.activeSessionManager.onAppBackgrounded()
                }
            },
        )
    }

    private fun syncSystemBars(isDark: Boolean) {
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        controller.isAppearanceLightStatusBars = !isDark
        controller.isAppearanceLightNavigationBars = !isDark
    }

    private fun parseRoute(raw: String): AppRoute? =
        AppRoute.entries.firstOrNull { it.name == raw }

    private companion object {
        const val STATE_ROUTE = "fabrik_route"
    }
}
