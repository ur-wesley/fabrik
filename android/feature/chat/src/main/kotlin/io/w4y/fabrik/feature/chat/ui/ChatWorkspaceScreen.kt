package io.w4y.fabrik.feature.chat.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChatBubbleOutline
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.rememberHazeState
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.components.FabrikEmptyState
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.feature.chat.ui.renderings.StickyTodoBar
import io.w4y.fabrik.feature.chat.viewmodel.ChatSidebarActions
import io.w4y.fabrik.feature.chat.viewmodel.ChatTopBarActions
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiCoordinator
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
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
    val coordinator = remember { ChatUiCoordinator() }
    val extras = coordinator.extras
    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    val drawerShape = RoundedCornerShape(topEnd = 24.dp, bottomEnd = 24.dp)
    BackHandler(enabled = drawerState.isOpen) {
        scope.launch { drawerState.close() }
    }
    val sidebarActions = ChatSidebarActions(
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
    ModalNavigationDrawer(
        drawerState = drawerState,
        modifier = modifier.fillMaxSize(),
        drawerContent = {
            ModalDrawerSheet(
                modifier = Modifier.fillMaxHeight().fillMaxWidth(0.88f).widthIn(max = 340.dp),
                drawerShape = drawerShape,
                drawerContainerColor = colors.bgSunken,
                drawerContentColor = colors.textFg,
                drawerTonalElevation = 0.dp,
                windowInsets = WindowInsets(0, 0, 0, 0),
            ) {
                ChatSidebarDrawer(
                    state = state,
                    connectionState = connectionState,
                    searchQuery = extras.drawerSearchQuery,
                    onSearchQueryChange = coordinator::setSearchQuery,
                    actions = sidebarActions,
                )
            }
        },
    ) {
        ChatWorkspaceScaffold(
            state = state,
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
    ChatWorkspaceDialogs(
        state = state,
        session = state.thread?.session,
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
    val transcriptTopPadding = statusBarTop + 69.dp
    val forkMessageId = thread?.messages
        ?.lastOrNull { it.id.isNotBlank() && !it.id.startsWith("local-") }
        ?.id
    val topBarActions = ChatTopBarActions(
        onOpenDrawer = onOpenDrawer,
        onNewChat = {
            (selectedProjectRepo(state) ?: firstProjectRepo(state))?.let(coordinator::openNewChat)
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
            if (thread != null) {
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
                thread = thread,
                actions = actions,
                onOpenDrawer = onOpenDrawer,
                onOpenExternalLink = onOpenExternalLink,
                contentHazeState = contentHazeState,
                transcriptTopPadding = transcriptTopPadding,
                modifier = Modifier.fillMaxSize(),
            )
            Column(
                modifier = Modifier.align(Alignment.TopCenter).fillMaxWidth(),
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
    thread: ThreadState?,
    actions: ChatWorkspaceActions,
    onOpenDrawer: () -> Unit,
    onOpenExternalLink: (String) -> Unit,
    contentHazeState: HazeState,
    transcriptTopPadding: Dp,
    modifier: Modifier = Modifier,
) {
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
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            if (thread == null) {
                NoThreadState(state = state, onOpenDrawer = onOpenDrawer)
            } else {
                ChatTranscriptList(
                    thread = thread,
                    actions = actions,
                    modifier = Modifier.fillMaxSize(),
                    onOpenExternalLink = onOpenExternalLink,
                    hazeState = contentHazeState,
                    topContentPadding = transcriptTopPadding,
                    chatEnabled = state.canChat,
                )
            }
        }
        if (thread != null) {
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

@Composable
private fun NoThreadState(state: ChatWorkspaceState, onOpenDrawer: () -> Unit) {
    val colors = LocalFabrikColors.current
    if (state.isLoadingWorkspace) {
        Column(
            modifier = Modifier.fillMaxSize(),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            CircularProgressIndicator(color = colors.accent, modifier = Modifier.size(28.dp), strokeWidth = 2.dp)
            Text(
                text = "Loading workspace…",
                style = FabrikTextStyles.Body,
                color = colors.textMuted,
                modifier = Modifier.padding(top = 12.dp),
            )
        }
    } else {
        NoThreadEmptyState(hasProjects = state.projects.isNotEmpty(), onOpenDrawer = onOpenDrawer)
    }
}

@Composable
private fun NoThreadEmptyState(hasProjects: Boolean, onOpenDrawer: () -> Unit) {
    Column(
        modifier = Modifier.fillMaxSize(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        FabrikEmptyState(
            title = if (hasProjects) "Pick a thread" else "No projects yet",
            description = if (hasProjects) {
                "Choose a thread from the sidebar or start a new chat in any project."
            } else {
                "Add a project on your desktop, then start a chat here."
            },
            icon = Icons.Rounded.ChatBubbleOutline,
            showMark = true,
        )
        ChatActionButton(
            label = "Open chats",
            onClick = onOpenDrawer,
            style = ChatButtonStyle.SECONDARY,
            modifier = Modifier.padding(bottom = 24.dp),
        )
    }
}

private fun selectedProjectRepo(state: ChatWorkspaceState): String? {
    val selectedId = state.selectedSessionId ?: return null
    val group = state.projects.firstOrNull { item -> item.sessions.any { it.id == selectedId } }
    return group?.project?.repoPath?.takeIf { it.isNotBlank() }
}

private fun firstProjectRepo(state: ChatWorkspaceState): String? =
    state.projects.firstNotNullOfOrNull { item -> item.project.repoPath?.takeIf { it.isNotBlank() } }
