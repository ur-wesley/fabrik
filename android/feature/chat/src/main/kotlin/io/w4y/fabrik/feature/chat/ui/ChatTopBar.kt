package io.w4y.fabrik.feature.chat.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.CallSplit
import androidx.compose.material.icons.automirrored.rounded.Segment
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Archive
import androidx.compose.material.icons.rounded.Compress
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Unarchive
import androidx.compose.material.icons.rounded.Warning
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import dev.chrisbanes.haze.HazeState
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDropdownMenu
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationBellButton
import io.w4y.fabrik.core.designsystem.components.FabrikNotificationStatus
import io.w4y.fabrik.core.designsystem.components.fabrikGlass
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.feature.chat.viewmodel.ChatTopBarActions
import io.w4y.fabrik.feature.chat.viewmodel.ConnectionBannerAction
import io.w4y.fabrik.feature.chat.viewmodel.ConnectionBannerInfo
import io.w4y.fabrik.feature.chat.viewmodel.connectionBannerInfo
import io.w4y.fabrik.feature.chat.viewmodel.connectionStatusLabel
import io.w4y.fabrik.feature.chat.viewmodel.connectionTone
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.projectDisplayName

/**
 * Floating frosted top bar with drawer toggle, thread identity, inline connection dot and
 * overflow actions. Blurs the transcript scrolling behind it through [hazeState].
 */
@Composable
fun ChatTopBar(
    state: ChatWorkspaceState,
    connectionState: ConnectionState,
    actions: ChatTopBarActions,
    modifier: Modifier = Modifier,
    hazeState: HazeState? = null,
    onOpenNotifications: (() -> Unit)? = null,
    notificationStatus: FabrikNotificationStatus = FabrikNotificationStatus.ACTIVE,
) {
    val colors = LocalFabrikColors.current
    val session = state.thread?.session
    val forkMessageId = state.thread?.messages
        ?.lastOrNull { it.id.isNotBlank() && !it.id.startsWith("local-") }
        ?.id
    val projectName = selectedProjectName(state)
    val envName = state.environmentName?.takeIf { it.isNotBlank() }
    val title = session?.let(::deriveThreadTitle) ?: envName ?: "Chat"
    val subtitle = when {
        connectionState !is ConnectionState.Connected -> connectionStatusLabel(connectionState)
        session == null -> "Fabrik"
        else -> listOfNotNull(projectName, envName).distinct().joinToString(" · ").ifBlank { "Fabrik" }
    }
    var menuOpen by remember(state.environmentId, session?.id) { mutableStateOf(false) }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .fabrikGlass(RectangleShape, blurRadius = 22.dp, hazeState = hazeState, drawBorder = false)
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(horizontal = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ChatIconButton(
                icon = Icons.AutoMirrored.Rounded.Segment,
                contentDescription = "Open chats",
                onClick = actions.onOpenDrawer,
            )
            Column(
                modifier = Modifier.weight(1f).padding(horizontal = 4.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                Text(
                    text = title,
                    style = FabrikTextStyles.Title,
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                ) {
                    FabrikConnectionDot(
                        tone = connectionTone(connectionState),
                        pulsing = connectionPulse(connectionState),
                        size = 7.dp,
                        contentDescription = connectionStatusLabel(connectionState),
                    )
                    Text(
                        text = subtitle,
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            if (onOpenNotifications != null) {
                FabrikNotificationBellButton(
                    status = notificationStatus,
                    onClick = onOpenNotifications,
                )
            }
            Box {
                ChatIconButton(
                    icon = Icons.Rounded.MoreHoriz,
                    contentDescription = if (session == null) "Workspace actions" else "Thread actions",
                    onClick = { menuOpen = true },
                )
                TopBarOverflowMenu(
                    expanded = menuOpen,
                    sessionArchived = session?.archivedAt?.isNotBlank() == true,
                    hasSession = session != null && state.isConnected && state.canChat,
                    canCreate = state.canCreateChat,
                    canFork = forkMessageId != null,
                    onDismiss = { menuOpen = false },
                    actions = actions,
                )
            }
        }
        HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
    }
}

/** Connection details and a recovery action for degraded or blocked transports. */
@Composable
fun ChatConnectionBanner(
    connectionState: ConnectionState,
    onReconnect: () -> Unit,
    onOpenEnvironments: () -> Unit,
    modifier: Modifier = Modifier,
    hazeState: HazeState? = null,
) {
    val info = connectionBannerInfo(connectionState)
    var displayed by remember { mutableStateOf(info) }
    LaunchedEffect(info) {
        if (info != null) displayed = info
    }
    AnimatedVisibility(
        visible = info != null,
        enter = fadeIn(tween(180)) + slideInVertically(tween(180)) { height -> -height / 2 },
        exit = fadeOut(tween(120)) + slideOutVertically(tween(120)) { height -> -height / 2 },
        modifier = modifier.fillMaxWidth(),
    ) {
        val banner = info ?: displayed ?: return@AnimatedVisibility
        ConnectionBannerPill(
            info = banner,
            onReconnect = onReconnect,
            onOpenEnvironments = onOpenEnvironments,
            hazeState = hazeState,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
        )
    }
}

@Composable
private fun ConnectionBannerPill(
    info: ConnectionBannerInfo,
    onReconnect: () -> Unit,
    onOpenEnvironments: () -> Unit,
    hazeState: HazeState?,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val toneColors = colors.status(info.tone)
    val action = if (info.action == ConnectionBannerAction.RECONNECT) onReconnect else onOpenEnvironments
    val shape = RoundedCornerShape(18.dp)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .fabrikGlass(shape, blurRadius = 18.dp, hazeState = hazeState)
            .padding(start = 12.dp, end = 6.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = if (info.tone == StatusTone.WARNING) {
                Icons.Rounded.Warning
            } else {
                Icons.Rounded.ErrorOutline
            },
            contentDescription = null,
            tint = toneColors.fg,
            modifier = Modifier.size(16.dp),
        )
        Text(
            text = "${info.title} · ${info.message}",
            style = FabrikTextStyles.Meta,
            color = colors.textFg,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Surface(
            onClick = {
                haptics.tap()
                action()
            },
            modifier = Modifier.widthIn(max = 144.dp),
            shape = RoundedCornerShape(16.dp),
            color = toneColors.bg,
            contentColor = toneColors.fg,
            border = BorderStroke(1.dp, toneColors.border),
            tonalElevation = 0.dp,
            shadowElevation = 0.dp,
        ) {
            Box(
                modifier = Modifier.heightIn(min = 48.dp).padding(horizontal = 12.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = info.actionLabel,
                    style = FabrikTextStyles.Pill,
                    color = toneColors.fg,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun BoxScope.TopBarOverflowMenu(
    expanded: Boolean,
    sessionArchived: Boolean,
    hasSession: Boolean,
    canCreate: Boolean,
    canFork: Boolean,
    onDismiss: () -> Unit,
    actions: ChatTopBarActions,
) {
    FabrikGlassDropdownMenu(expanded = expanded, onDismissRequest = onDismiss) {
        ChatDropdownMenuItem("New chat", Icons.Rounded.Add, enabled = canCreate) {
            onDismiss()
            actions.onNewChat()
        }
        DropdownMenuDivider()
        if (hasSession) {
            ChatDropdownMenuItem("Rename", Icons.Rounded.Edit) {
                onDismiss()
                actions.onRename()
            }
            ChatDropdownMenuItem("Fork", Icons.AutoMirrored.Rounded.CallSplit, enabled = canFork) {
                onDismiss()
                actions.onFork()
            }
            ChatDropdownMenuItem("Compact", Icons.Rounded.Compress) {
                onDismiss()
                actions.onCompact()
            }
            ChatDropdownMenuItem(
                text = if (sessionArchived) "Unarchive" else "Archive",
                icon = if (sessionArchived) Icons.Rounded.Unarchive else Icons.Rounded.Archive,
            ) {
                onDismiss()
                actions.onArchive()
            }
            ChatDropdownMenuItem("Delete", Icons.Rounded.Delete, danger = true) {
                onDismiss()
                actions.onDelete()
            }
            DropdownMenuDivider()
        }
        ChatDropdownMenuItem("Environments", Icons.Rounded.Settings) {
            onDismiss()
            actions.onOpenEnvironments()
        }
    }
}

@Composable
private fun DropdownMenuDivider() {
    HorizontalDivider(color = LocalFabrikColors.current.borderLineSubtle, thickness = 1.dp)
}

private fun selectedProjectName(state: ChatWorkspaceState): String? {
    val selectedId = state.selectedSessionId ?: return null
    val group = state.projects.firstOrNull { item -> item.sessions.any { it.id == selectedId } } ?: return null
    return projectDisplayName(group.project)
}
