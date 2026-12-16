package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.pullToRefresh
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.FabrikWeave
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.formatRelativeTime
import io.w4y.fabrik.feature.chat.viewmodel.projectDisplayName
import java.time.Instant
import java.time.format.DateTimeParseException

internal data class RecentChat(val id: String, val title: String, val project: String, val activity: Instant?)

internal fun recentChats(projects: List<ProjectThreadsGroup>): List<RecentChat> =
    projects.asSequence().flatMap { group ->
        val project = projectDisplayName(group.project)
        group.sessions.asSequence().filter { it.archivedAt.isBlank() && it.id.isNotBlank() }.map { session ->
            val activity = listOf(session.lastTurnAt, session.lastMessageAt, session.createdAt)
                .filter(String::isNotBlank)
                .mapNotNull { timestamp ->
                    try {
                        Instant.parse(timestamp)
                    } catch (_: DateTimeParseException) {
                        null
                    }
                }.maxOrNull()
            RecentChat(session.id, deriveThreadTitle(session), project, activity)
        }
    }.sortedByDescending { it.activity }.distinctBy { it.id }.take(5).toList()

internal fun ChatWorkspaceState.homeNotice(hasRecents: Boolean): String? = when {
    !isConnected -> if (hasRecents) null else "Connect to see your chats."
    isLoadingWorkspace || projects.any { it.isLoading } -> "Loading chats…"
    hasRecents || !errorBanner.isNullOrBlank() -> null
    projects.isEmpty() -> "Add a project on your desktop to start chatting."
    else -> "No recent chats"
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ChatHome(
    state: ChatWorkspaceState,
    onSelect: (String) -> Unit,
    onOpenDrawer: () -> Unit,
    onNewChat: (() -> Unit)?,
    onRefresh: () -> Unit,
) {
    val refresh = rememberPullToRefreshState()
    val canRefresh = state.isConnected && !state.isLoadingWorkspace && !state.isRefreshing
    Box(Modifier.fillMaxSize().pullToRefresh(state.isRefreshing, refresh, canRefresh, onRefresh = onRefresh)) {
        HomeContent(state, onSelect, onOpenDrawer, onNewChat, onRefresh.takeIf { canRefresh })
        PullToRefreshDefaults.Indicator(
            state = refresh,
            isRefreshing = state.isRefreshing,
            modifier = Modifier.align(Alignment.TopCenter),
            containerColor = LocalFabrikColors.current.bgElevated,
            color = LocalFabrikColors.current.accent,
        )
    }
}

@Composable
private fun HomeContent(
    state: ChatWorkspaceState,
    onSelect: (String) -> Unit,
    onOpenDrawer: () -> Unit,
    onNewChat: (() -> Unit)?,
    onRefresh: (() -> Unit)?,
) {
    val colors = LocalFabrikColors.current
    val recent = remember(state.projects) { recentChats(state.projects) }
    Column(
        Modifier.fillMaxSize().navigationBarsPadding().verticalScroll(rememberScrollState())
            .padding(bottom = 24.dp),
    ) {
        Box(Modifier.fillMaxWidth().heightIn(min = 175.dp), contentAlignment = Alignment.CenterStart) {
            FabrikWeave(Modifier.matchParentSize())
            Column(Modifier.padding(horizontal = 22.dp, vertical = 16.dp)) {
                Text(
                    "Workspace", Modifier.semantics { heading() },
                    style = FabrikTextStyles.Display, color = colors.textFg,
                )
                if (onNewChat != null) {
                    ChatActionButton(
                        "New chat", onNewChat, Modifier.padding(top = 16.dp),
                        leadingIcon = Icons.Rounded.Add,
                    )
                }
            }
        }
        Row(
            Modifier.fillMaxWidth().padding(start = 22.dp, end = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "RECENT CHATS", Modifier.weight(1f).semantics { heading() },
                style = FabrikTextStyles.Eyebrow, color = colors.textMuted,
            )
            IconButton(enabled = onRefresh != null, onClick = { onRefresh?.invoke() }) {
                Icon(Icons.Rounded.Refresh, "Refresh chats", Modifier.size(19.dp))
            }
            TextButton(onClick = onOpenDrawer) {
                Text("All chats", color = colors.accentText, style = FabrikTextStyles.BodyStrong)
                Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, Modifier.size(18.dp),
                    tint = colors.accentText,
                )
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = 22.dp), color = colors.borderLineSubtle)
        recent.forEachIndexed { index, chat ->
            if (index > 0) {
                HorizontalDivider(Modifier.padding(start = 78.dp, end = 22.dp), color = colors.borderLineSubtle)
            }
            RecentChatRow(chat, state.isConnected && chat.id in state.activeSessionIds) { onSelect(chat.id) }
        }
        state.homeNotice(recent.isNotEmpty())?.let { notice ->
            Text(notice, Modifier.padding(horizontal = 22.dp, vertical = 12.dp),
                color = colors.textMuted, style = FabrikTextStyles.Body,
            )
            if (state.isConnected && (state.isLoadingWorkspace || state.projects.any { it.isLoading })) {
                LinearProgressIndicator(Modifier.fillMaxWidth(), color = colors.accent)
            }
        }
    }
}

@Composable
private fun RecentChatRow(chat: RecentChat, running: Boolean, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 22.dp, vertical = 15.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ProjectMonogram(chat.project)
        Column(Modifier.weight(1f).padding(start = 14.dp)) {
            Text(
                chat.title, style = FabrikTextStyles.BodyStrong, color = colors.textFg,
                maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
            Row(Modifier.padding(top = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    chat.project, Modifier.weight(1f).padding(end = 8.dp), style = FabrikTextStyles.Meta,
                    color = colors.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis,
                )
                if (running) {
                    FabrikConnectionDot(tone = StatusTone.INFO, pulsing = true, size = 7.dp, contentDescription = null)
                    Text("Running", Modifier.padding(start = 6.dp),
                        style = FabrikTextStyles.Meta, color = colors.accentText,
                    )
                } else if (chat.activity != null) {
                    Text(
                        formatRelativeTime(chat.activity.toString(), LocalWorkspaceTime.current),
                        style = FabrikTextStyles.Meta, color = colors.textMuted,
                    )
                }
            }
        }
    }
}

@Composable
internal fun ProjectMonogram(name: String, compact: Boolean = false) {
    val colors = LocalFabrikColors.current
    val initial = name.firstOrNull { it.isLetterOrDigit() }?.uppercaseChar() ?: '·'
    val size = if (compact) 32.dp else 42.dp
    val typeSize = if (compact) 18.sp else 23.sp
    Box(
        Modifier.size(size).clearAndSetSemantics { }
            .background(colors.accentSubtle, CircleShape)
            .border(1.dp, colors.accent.copy(alpha = 0.24f), CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            initial.toString(), color = colors.accentText,
            style = FabrikTextStyles.Display.copy(fontSize = typeSize, lineHeight = typeSize, letterSpacing = 0.sp),
        )
    }
}

@Composable
private fun HomeRow(title: String, detail: String, icon: ImageVector, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    Row(
        Modifier.fillMaxWidth().heightIn(min = 56.dp).clickable(role = Role.Button, onClick = onClick)
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, modifier = Modifier.size(22.dp), tint = colors.accentText)
        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
            Text(
                title, style = FabrikTextStyles.BodyStrong, color = colors.textFg,
                maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
            Text(
                detail, Modifier.padding(top = 3.dp), style = FabrikTextStyles.Meta,
                color = colors.textMuted, maxLines = 2, overflow = TextOverflow.Ellipsis,
            )
        }
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, contentDescription = null, tint = colors.textMuted)
    }
}

@Composable
internal fun ChatProjectPicker(
    projects: List<ProjectThreadsGroup>,
    onDismiss: () -> Unit,
    onChoose: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(horizontal = 22.dp)) {
            Text("NEW CHAT", style = FabrikTextStyles.Eyebrow, color = colors.accentText)
            Text(
                "Choose a project", Modifier.padding(top = 5.dp, bottom = 16.dp).semantics { heading() },
                style = FabrikTextStyles.Display.copy(fontSize = 29.sp, lineHeight = 36.sp),
                color = colors.textFg,
            )
            projects.distinctBy { it.project.repoPath }.forEach { group ->
                val repo = group.project.repoPath
                if (!repo.isNullOrBlank()) {
                    HorizontalDivider(color = colors.borderLineSubtle)
                    HomeRow(projectDisplayName(group.project), repo, Icons.Rounded.FolderOpen) { onChoose(repo) }
                }
            }
            TextButton(onClick = onDismiss, modifier = Modifier.align(Alignment.End).padding(bottom = 8.dp)) {
                Text("Cancel")
            }
        }
    }
}
