package io.w4y.fabrik.android.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.hazeSource
import dev.chrisbanes.haze.rememberHazeState
import io.w4y.fabrik.android.AppInfo
import io.w4y.fabrik.android.di.AppContainer
import io.w4y.fabrik.android.links.ExternalLinkPolicy
import io.w4y.fabrik.android.notifications.NotificationsSettingsSheet
import io.w4y.fabrik.android.notifications.rememberSnoozeTime
import io.w4y.fabrik.core.designsystem.components.FabrikAppMark
import io.w4y.fabrik.core.designsystem.components.FabrikGlassOverlayHost
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationBellButton
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import io.w4y.fabrik.core.designsystem.components.fabrikGlass
import io.w4y.fabrik.core.designsystem.theme.FabrikAccent
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.FabrikTheme
import io.w4y.fabrik.core.designsystem.theme.FabrikThemeMode
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.feature.chat.ui.ChatWorkspaceScreen
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.environments.ui.EnvironmentsCallbacks
import io.w4y.fabrik.feature.environments.ui.EnvironmentsScreen

/** Top-level destinations of the Fabrik app. */
enum class AppRoute {
    ENVIRONMENTS,
    CHAT,
}

/** Root composable applying theme preferences and switching between the two app routes. */
@Composable
fun FabrikApp(
    container: AppContainer,
    route: AppRoute,
    onNavigate: (AppRoute) -> Unit,
    modifier: Modifier = Modifier,
    onWindowThemeChanged: (Boolean) -> Unit = {},
) {
    val themeStore = container.themePreferencesStore
    val themeMode by themeStore.themeMode.collectAsStateWithLifecycle()
    val accent by themeStore.accent.collectAsStateWithLifecycle()
    val notificationPreferences by container.notificationPreferencesStore.preferences.collectAsStateWithLifecycle()
    val osNotificationsReady by container.notificationPermissionMonitor.ready.collectAsStateWithLifecycle()
    val snoozeTime = rememberSnoozeTime(notificationPreferences.snoozedUntilEpochMs)
    val notificationStatus = notificationPreferences.bellStatus(
        nowEpochMs = snoozeTime,
        osPermissionGranted = osNotificationsReady,
    )
    var showNotifications by remember { mutableStateOf(false) }
    FabrikTheme(mode = themeMode, accent = accent) {
        val colors = LocalFabrikColors.current
        SideEffect { onWindowThemeChanged(colors.isDark) }
        val sessionManager = container.activeSessionManager
        val activeSessionId by sessionManager.activeEnvironmentId.collectAsStateWithLifecycle()
        val isDemo by sessionManager.isDemoMode.collectAsStateWithLifecycle()
        val activeConnection by sessionManager.connectionState.collectAsStateWithLifecycle()
        val canReopenChat = activeSessionId != null && (isDemo || activeConnection is ConnectionState.Connected)
        BackHandler(enabled = route == AppRoute.ENVIRONMENTS && canReopenChat) {
            onNavigate(AppRoute.CHAT)
        }
        FabrikGlassOverlayHost(modifier = modifier.fillMaxSize().background(colors.bgBase)) {
            AnimatedContent(
                targetState = route,
                transitionSpec = {
                    val forward = targetState == AppRoute.CHAT
                    val enter = slideInHorizontally(tween(190)) { width ->
                        if (forward) width else -width / 3
                    } + fadeIn(tween(190))
                    val exit = slideOutHorizontally(tween(190)) { width ->
                        if (forward) -width / 3 else width
                    } + fadeOut(tween(150))
                    (enter togetherWith exit).using(SizeTransform(clip = false))
                },
                label = "app-route",
                modifier = Modifier.fillMaxSize(),
            ) { current ->
                when (current) {
                    AppRoute.ENVIRONMENTS -> EnvironmentsRoute(
                        container = container,
                        themeMode = themeMode,
                        accent = accent,
                        onSelectTheme = themeStore::setThemeMode,
                        onSelectAccent = themeStore::setAccent,
                        onNavigate = onNavigate,
                        notificationAction = NotificationHeaderAction(
                            status = notificationStatus,
                            onOpen = { showNotifications = true },
                        ),
                    )

                    AppRoute.CHAT -> ChatRoute(
                        container = container,
                        onNavigate = onNavigate,
                        notificationStatus = notificationStatus,
                        onOpenNotifications = { showNotifications = true },
                    )
                }
            }
            if (showNotifications) {
                NotificationsSettingsSheet(
                    preferences = notificationPreferences,
                    nowMs = snoozeTime,
                    store = container.notificationPreferencesStore,
                    notificationManager = container.notificationManager,
                    onPermissionStateChanged = container::refreshNotificationPermissionState,
                    onDismissRequest = { showNotifications = false },
                )
            }
        }
    }
}

private data class NotificationHeaderAction(
    val status: FabrikNotificationStatus,
    val onOpen: () -> Unit,
)

@Composable
private fun EnvironmentsRoute(
    container: AppContainer,
    themeMode: FabrikThemeMode,
    accent: FabrikAccent,
    onSelectTheme: (FabrikThemeMode) -> Unit,
    onSelectAccent: (FabrikAccent) -> Unit,
    onNavigate: (AppRoute) -> Unit,
    notificationAction: NotificationHeaderAction,
) {
    val colors = LocalFabrikColors.current
    val environmentsController = container.environmentsController
    val state by environmentsController.state.collectAsStateWithLifecycle()
    val contentHazeState = rememberHazeState()
    val callbacks = remember(environmentsController) {
        EnvironmentsCallbacks.from(environmentsController).copy(
            onRemoveEnvironment = { envId ->
                environmentsController.removeEnvironment(envId)
                container.activeSessionManager.onEnvironmentRemoved(envId)
            },
        )
    }
    Box(modifier = Modifier.fillMaxSize().background(colors.bgBase)) {
        EnvironmentsScreen(
            state = state,
            callbacks = callbacks,
            onConnected = { environment ->
                val connected = container.activeSessionManager.connectToEnvironment(environment)
                if (connected) {
                    onNavigate(AppRoute.CHAT)
                } else {
                    environmentsController.showConnectionError(
                        title = "Credentials missing",
                        detail = "Saved token for this environment is unavailable. Please pair again.",
                    )
                }
            },
            onOpenDebugMock = {
                container.activeSessionManager.connectToDemo()
                onNavigate(AppRoute.CHAT)
            },
            topContentPadding = 68.dp,
            modifier = Modifier.fillMaxSize().hazeSource(state = contentHazeState),
        )
        AnimatedVisibility(
            visible = !state.showQrScanner,
            enter = fadeIn(tween(160)),
            exit = fadeOut(tween(120)),
            modifier = Modifier.align(Alignment.TopCenter),
        ) {
            EnvironmentsTopBar(
                themeMode = themeMode,
                accent = accent,
                onSelectTheme = onSelectTheme,
                onSelectAccent = onSelectAccent,
                hazeState = contentHazeState,
                notificationAction = notificationAction,
            )
        }
    }
}

@Composable
private fun EnvironmentsTopBar(
    themeMode: FabrikThemeMode,
    accent: FabrikAccent,
    onSelectTheme: (FabrikThemeMode) -> Unit,
    onSelectAccent: (FabrikAccent) -> Unit,
    hazeState: HazeState,
    notificationAction: NotificationHeaderAction,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    Column(
        modifier = modifier
            .fillMaxWidth()
            .fabrikGlass(RectangleShape, blurRadius = 22.dp, hazeState = hazeState, drawBorder = false)
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .padding(horizontal = 14.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            FabrikAppMark(size = 32.dp)
            Text(
                text = AppInfo.DISPLAY_NAME,
                style = FabrikTextStyles.Display.copy(fontSize = 25.sp, lineHeight = 32.sp),
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f).padding(start = 6.dp),
            )
            FabrikNotificationBellButton(
                status = notificationAction.status,
                onClick = notificationAction.onOpen,
            )
            AppearanceMenu(themeMode, accent, onSelectTheme, onSelectAccent)
        }
        HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
    }
}

@Composable
private fun ChatRoute(
    container: AppContainer,
    onNavigate: (AppRoute) -> Unit,
    notificationStatus: FabrikNotificationStatus,
    onOpenNotifications: () -> Unit,
) {
    val manager = container.activeSessionManager
    val workspace by manager.workspaceState.collectAsStateWithLifecycle()
    val connection by manager.connectionState.collectAsStateWithLifecycle()
    val controller = manager.activeController
    val context = LocalContext.current
    val favoriteModels by container.modelFavoritesStore.favorites.collectAsStateWithLifecycle()
    val actions = remember(controller, favoriteModels) {
        if (controller != null) {
            buildChatWorkspaceActions(
                controller = controller,
                favoriteModelKeys = favoriteModels,
                onToggleFavoriteModel = container.modelFavoritesStore::toggle,
            )
        } else {
            ChatWorkspaceActions()
        }
    }
    if (controller == null) {
        LaunchedEffect(Unit) { onNavigate(AppRoute.ENVIRONMENTS) }
        val colors = LocalFabrikColors.current
        Box(
            modifier = Modifier.fillMaxSize().background(colors.bgBase),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = "Opening environments…",
                style = FabrikTextStyles.Body,
                color = colors.textMuted,
            )
        }
        return
    }
    ChatWorkspaceScreen(
        state = workspace,
        connectionState = connection,
        actions = actions,
        modifier = Modifier.fillMaxSize(),
        onOpenEnvironments = { onNavigate(AppRoute.ENVIRONMENTS) },
        onReconnect = manager::reconnectNow,
        onOpenExternalLink = { url -> ExternalLinkPolicy.openExternalLink(context, url) },
        onOpenNotifications = onOpenNotifications,
        notificationStatus = notificationStatus,
    )
}
