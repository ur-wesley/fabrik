package io.w4y.fabrik.feature.chat.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.Scaffold
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.rememberHazeState
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.feature.chat.ui.renderings.StickyTodoBar
import io.w4y.fabrik.feature.chat.viewmodel.ChatSidebarActions
import io.w4y.fabrik.feature.chat.viewmodel.ChatTopBarActions
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiCoordinator
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import java.time.Instant
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Entry point for the t3code-style chat workspace.
 *
 * Renders the sidebar drawer, floating frosted top bar with connection banner, scroll-anchored
 * transcript, interactive prompts, queue strip, composer and picker dialogs from immutable state
 * plus [ChatWorkspaceActions].
 */
@Composable
fun ChatWorkspaceScreen(
    state: ChatWorkspaceState,
    connectionState: ConnectionState,
    actions: ChatWorkspaceActions,
    modifier: Modifier = Modifier,
    onOpenEnvironments: () -> Unit = {},
    onReconnect: () -> Unit = {},
    onOpenExternalLink: (String) -> Unit = {},
    onOpenNotifications: (() -> Unit)? = null,
    notificationStatus: FabrikNotificationStatus = FabrikNotificationStatus.ACTIVE,
) {
    val colors = LocalFabrikColors.current
    val coordinator = remember(state.environmentId, state.selectedSessionId) { ChatUiCoordinator() }
    val extras = coordinator.extras
    val workspace = state.forDisplay(connectionState)
    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    val drawerShape = RoundedCornerShape(topEnd = 24.dp, bottomEnd = 24.dp)
    BackHandler(enabled = workspace.selectedSessionId != null && !drawerState.isOpen) {
        actions.onOpenHome()
    }
    BackHandler(enabled = drawerState.isOpen) {
        scope.launch { drawerState.close() }
    }
    val sidebarActions = ChatSidebarActions(
        onOpenHome = {
            actions.onOpenHome()
            scope.launch { drawerState.close() }
        },
        onSelectSession = { session ->
            actions.onSelectSession(session.id)
            scope.launch { drawerState.close() }
        },
        onToggleProject = actions.onToggleProject,
        onNewChat = coordinator::openNewChat,
        onRenameSession = coordinator::openRename,
        onArchiveSession = { session -> actions.onArchiveSession(session.id, session.archivedAt.isBlank()) },
        onDeleteSession = coordinator::openDelete,
        onOpenEnvironments = {
            scope.launch { drawerState.close() }
            onOpenEnvironments()
        },
    )
    WorkspaceTime {
        ModalNavigationDrawer(
            drawerState = drawerState,
            modifier = modifier.fillMaxSize(),
            drawerContent = {
                ModalDrawerSheet(
                    modifier = Modifier.fillMaxHeight().widthIn(max = 380.dp).fillMaxWidth(0.9f),
                    drawerShape = drawerShape,
                    drawerContainerColor = colors.bgSunken,
                    drawerContentColor = colors.textFg,
                    drawerTonalElevation = 0.dp,
                    windowInsets = WindowInsets(0, 0, 0, 0),
                ) {
                    ChatSidebarDrawer(
                        state = workspace,
                        connectionState = connectionState,
                        searchQuery = extras.drawerSearchQuery,
                        onSearchQueryChange = coordinator::setSearchQuery,
                        actions = sidebarActions,
                    )
                }
            },
        ) {
            ChatWorkspaceScaffold(
                state = workspace,
                connectionState = connectionState,
                actions = actions,
                coordinator = coordinator,
                onOpenDrawer = { scope.launch { drawerState.open() } },
                onOpenEnvironments = onOpenEnvironments,
                onReconnect = onReconnect,
                onOpenExternalLink = onOpenExternalLink,
                onOpenNotifications = onOpenNotifications,
                notificationStatus = notificationStatus,
            )
        }
    }
    ChatWorkspaceDialogs(
        state = workspace,
        session = workspace.thread?.session,
        extras = extras,
        coordinator = coordinator,
        actions = actions,
    )
}

@Composable
private fun ChatWorkspaceScaffold(
    state: ChatWorkspaceState,
    connectionState: ConnectionState,
    actions: ChatWorkspaceActions,
    coordinator: ChatUiCoordinator,
    onOpenDrawer: () -> Unit,
    onOpenEnvironments: () -> Unit = {},
    onReconnect: () -> Unit = {},
    onOpenExternalLink: (String) -> Unit = {},
    onOpenNotifications: (() -> Unit)? = null,
    notificationStatus: FabrikNotificationStatus = FabrikNotificationStatus.ACTIVE,
) {
    val colors = LocalFabrikColors.current
    val thread = state.thread
    val selectedSession = thread?.session
    val contentHazeState = rememberHazeState()
    val statusBarTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    var headerHeight by remember { mutableIntStateOf(0) }
    val transcriptTopPadding = if (headerHeight == 0) statusBarTop + 76.dp else {
        with(LocalDensity.current) { headerHeight.toDp() } + 12.dp
    }
    val forkMessageId = thread?.messages
        ?.lastOrNull { it.id.isNotBlank() && !it.id.startsWith("local-") }
        ?.id
    val canCreate = state.canCreateChat
    var choosingProject by remember(state.environmentId, state.selectedSessionId, canCreate) { mutableStateOf(false) }
    if (choosingProject) {
        ChatProjectPicker(
            projects = state.projects,
            onDismiss = { choosingProject = false },
            onChoose = { repo ->
                choosingProject = false
                coordinator.openNewChat(repo)
            },
        )
    }
    val topBarActions = ChatTopBarActions(
        onOpenDrawer = onOpenDrawer,
        onNewChat = {
            val repo = selectedProjectRepo(state)
            when {
                !canCreate -> onOpenDrawer()
                thread != null && repo != null -> coordinator.openNewChat(repo)
                else -> choosingProject = true
            }
        },
        onRename = { selectedSession?.let(coordinator::openRename) },
        onFork = { forkMessageId?.let(actions.onForkSession) },
        onCompact = actions.onCompactSession,
        onArchive = {
            selectedSession?.let { actions.onArchiveSession(it.id, it.archivedAt.isBlank()) }
        },
        onDelete = { selectedSession?.let(coordinator::openDelete) },
        onOpenEnvironments = onOpenEnvironments,
    )
    Scaffold(
        modifier = Modifier.fillMaxSize(),
        containerColor = colors.bgBase,
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        bottomBar = {
            if (thread != null) key(state.environmentId, thread.session.id) {
                Column(modifier = Modifier.fillMaxWidth()) {
                    StickyTodoBar(todos = thread.latestTodos)
                    ChatComposer(
                        state = state,
                        thread = thread,
                        actions = actions,
                        onOpenModelPicker = coordinator::openModelPicker,
                        onOpenThinkingPicker = coordinator::openThinkingPicker,
                        onOpenAccessModePicker = coordinator::openAccessModePicker,
                    )
                }
            }
        },
    ) { innerPadding ->
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            WorkspaceBody(
                state = state,
                actions = actions,
                onOpenDrawer = onOpenDrawer,
                onOpenExternalLink = onOpenExternalLink,
                onNewChat = topBarActions.onNewChat.takeIf { canCreate },
                contentHazeState = contentHazeState,
                transcriptTopPadding = transcriptTopPadding,
                modifier = Modifier.fillMaxSize(),
            )
            Column(
                modifier = Modifier.align(Alignment.TopCenter).fillMaxWidth()
                    .onSizeChanged { headerHeight = it.height },
            ) {
                ChatTopBar(
                    state = state,
                    connectionState = connectionState,
                    actions = topBarActions,
                    hazeState = contentHazeState,
                    modifier = Modifier.fillMaxWidth(),
                    onOpenNotifications = onOpenNotifications,
                    notificationStatus = notificationStatus,
                )
                ChatConnectionBanner(
                    connectionState = connectionState,
                    onReconnect = onReconnect,
                    onOpenEnvironments = onOpenEnvironments,
                    hazeState = contentHazeState,
                )
            }
        }
    }
}

@Composable
private fun WorkspaceBody(
    state: ChatWorkspaceState,
    actions: ChatWorkspaceActions,
    onOpenDrawer: () -> Unit,
    onOpenExternalLink: (String) -> Unit,
    onNewChat: (() -> Unit)?,
    contentHazeState: HazeState,
    transcriptTopPadding: Dp,
    modifier: Modifier = Modifier,
) {
    val thread = state.thread
    Column(modifier = modifier) {
        val workspaceError = state.errorBanner?.takeIf { it.isNotBlank() }
        if (workspaceError != null) {
            ChatBanner(
                message = workspaceError,
                title = "Workspace error",
                tone = StatusTone.DANGER,
                icon = Icons.Rounded.ErrorOutline,
                actionLabel = "Dismiss",
                onAction = { actions.onDismissError(null) },
                modifier = Modifier.padding(
                    start = 12.dp,
                    end = 12.dp,
                    top = transcriptTopPadding,
                    bottom = 6.dp,
                ),
            )
        }
        val inset = if (workspaceError == null) transcriptTopPadding else 8.dp
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            if (thread == null) {
                Box(Modifier.padding(top = inset)) {
                    ChatHome(state, actions.onSelectSession, onOpenDrawer, onNewChat, actions.onRefresh)
                }
            } else key(state.environmentId) {
                ChatTranscriptList(
                    thread = thread,
                    actions = actions,
                    modifier = Modifier.fillMaxSize(),
                    onOpenExternalLink = onOpenExternalLink,
                    hazeState = contentHazeState,
                    topContentPadding = inset,
                    chatEnabled = state.canChat && state.isConnected,
                    connected = state.isConnected,
                )
            }
        }
        if (thread != null && state.canChat && state.isConnected) key(state.environmentId, thread.session.id) {
            Column(Modifier.heightIn(max = 260.dp).verticalScroll(rememberScrollState())) {
                InteractivePromptSection(
                    thread = thread,
                    actions = actions,
                    modifier = Modifier.padding(top = 6.dp),
                )
                ChatQueueStrip(
                    thread = thread,
                    actions = actions,
                    modifier = Modifier.padding(start = 12.dp, end = 12.dp, top = 6.dp, bottom = 4.dp),
                )
            }
        }
    }
}

private fun selectedProjectRepo(state: ChatWorkspaceState): String? {
    val selectedId = state.selectedSessionId ?: return null
    val group = state.projects.firstOrNull { item -> item.sessions.any { it.id == selectedId } }
    return group?.project?.repoPath?.takeIf { it.isNotBlank() }
}

internal val ChatWorkspaceState.canCreateChat: Boolean
    get() = isConnected && canChat && projects.any { !it.project.repoPath.isNullOrBlank() }

internal fun ChatWorkspaceState.forDisplay(connection: ConnectionState): ChatWorkspaceState {
    val connected = isConnected && connection is ConnectionState.Connected
    return copy(
        thread = thread?.takeIf { it.session.id == selectedSessionId },
        isConnected = connected,
        activeSessionIds = if (connected) activeSessionIds else emptySet(),
    )
}

internal val LocalWorkspaceTime = compositionLocalOf { Instant.now() }

/** Share one clock between visible rows. Recompute immediately after returning to the app. */
@Composable
private fun WorkspaceTime(content: @Composable () -> Unit) {
    val owner = LocalLifecycleOwner.current
    val now by produceState(Instant.now(), owner) {
        owner.lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                value = Instant.now()
                delay(60_000L)
            }
        }
    }
    CompositionLocalProvider(LocalWorkspaceTime provides now, content = content)
}
