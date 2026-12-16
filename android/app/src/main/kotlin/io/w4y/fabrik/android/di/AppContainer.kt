package io.w4y.fabrik.android.di

import android.content.Context
import io.w4y.fabrik.android.links.DeepLinkRouter
import io.w4y.fabrik.android.notifications.FabrikNotificationManager
import io.w4y.fabrik.android.notifications.NotificationCoordinator
import io.w4y.fabrik.android.notifications.NotificationPermissionMonitor
import io.w4y.fabrik.android.notifications.NotificationPreferencesStore
import io.w4y.fabrik.android.notifications.SharedPrefsNotificationPreferencesStore
import io.w4y.fabrik.android.session.ActiveSessionManager
import io.w4y.fabrik.android.session.RemoteSessionFactory
import io.w4y.fabrik.android.session.defaultRemoteSessionFactory
import io.w4y.fabrik.android.theme.SharedPrefsThemePreferencesStore
import io.w4y.fabrik.android.theme.ThemePreferencesStore
import io.w4y.fabrik.android.ui.SharedPrefsModelFavoritesStore
import io.w4y.fabrik.core.network.pairing.FabrikPairingClient
import io.w4y.fabrik.feature.environments.discovery.AndroidLanDiscoverySource
import io.w4y.fabrik.feature.environments.discovery.EnvironmentDiscoverySource
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import io.w4y.fabrik.feature.environments.store.EnvironmentStore
import io.w4y.fabrik.feature.environments.store.EnvironmentTokenVault
import io.w4y.fabrik.feature.environments.store.SharedPrefsEnvironmentStore
import io.w4y.fabrik.feature.environments.store.TinkEnvironmentTokenVault
import io.w4y.fabrik.feature.environments.viewmodel.DefaultPairingService
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsController
import io.w4y.fabrik.feature.environments.viewmodel.PairingService
import kotlinx.coroutines.CoroutineScope

/**
 * Manual constructor-injection container for the whole app.
 *
 * Owned by [io.w4y.fabrik.android.FabrikApplication] so the session, pairing controller and theme
 * preferences survive activity recreation without any DI framework.
 */
class AppContainer(
    context: Context,
    private val appScope: CoroutineScope,
    val appVersion: String,
    sessionFactory: RemoteSessionFactory = defaultRemoteSessionFactory(),
) {
    private val appContext: Context = context.applicationContext

    val environmentStore: EnvironmentStore = SharedPrefsEnvironmentStore(appContext)

    val tokenVault: EnvironmentTokenVault = TinkEnvironmentTokenVault(appContext)

    val environmentRepository: EnvironmentRepository = EnvironmentRepository(environmentStore, tokenVault)

    val pairingService: PairingService = DefaultPairingService(FabrikPairingClient())

    val discoverySource: EnvironmentDiscoverySource = AndroidLanDiscoverySource(
        context = appContext,
        repository = environmentRepository,
    )

    val environmentsController: EnvironmentsController = EnvironmentsController(
        repository = environmentRepository,
        pairingService = pairingService,
        discoverySource = discoverySource,
        scope = appScope,
    )

    val themePreferencesStore: ThemePreferencesStore = SharedPrefsThemePreferencesStore(appContext)

    val deepLinkRouter: DeepLinkRouter = DeepLinkRouter

    val activeSessionManager: ActiveSessionManager = ActiveSessionManager(
        repository = environmentRepository,
        sessionFactory = sessionFactory,
        scope = appScope,
        appVersion = appVersion,
    )

    val notificationPreferencesStore: NotificationPreferencesStore =
        SharedPrefsNotificationPreferencesStore(appContext)

    val modelFavoritesStore: io.w4y.fabrik.feature.chat.viewmodel.ModelFavoritesStore =
        SharedPrefsModelFavoritesStore(appContext)

    val notificationManager: FabrikNotificationManager = FabrikNotificationManager(appContext)

    val notificationPermissionMonitor: NotificationPermissionMonitor =
        NotificationPermissionMonitor(appContext)

    val notificationCoordinator: NotificationCoordinator = NotificationCoordinator(
        context = appContext,
        scope = appScope,
        sessionManager = activeSessionManager,
        preferencesStore = notificationPreferencesStore,
        notificationManager = notificationManager,
        hasOsPermission = { notificationPermissionMonitor.ready.value },
    ).also { it.start() }

    /** Re-reads OS notification permission after a prompt or a return from system settings. */
    fun refreshNotificationPermissionState() {
        notificationPermissionMonitor.refresh()
        notificationCoordinator.refresh()
    }
}
