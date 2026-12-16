package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Archive
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.FolderOpen
import androidx.compose.material.icons.rounded.Home
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SearchOff
import androidx.compose.material.icons.rounded.Unarchive
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikEmptyState
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDropdownMenu
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.feature.chat.viewmodel.ChatSidebarActions
import io.w4y.fabrik.feature.chat.viewmodel.connectionStatusLabel
import io.w4y.fabrik.feature.chat.viewmodel.connectionTone
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.filterProjectsByQuery
import io.w4y.fabrik.feature.chat.viewmodel.formatRelativeTime
import io.w4y.fabrik.feature.chat.viewmodel.projectDisplayName

/** Navigation drawer listing environments, active turns, projects and their threads. */
@Composable
fun ChatSidebarDrawer(
    state: ChatWorkspaceState,
    connectionState: ConnectionState,
    searchQuery: String,
    onSearchQueryChange: (String) -> Unit,
    actions: ChatSidebarActions,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val activeSessions = if (state.isConnected && searchQuery.isBlank()) state.activeSessions else emptyList()
    var collapsed by remember(searchQuery, state.environmentId) { mutableStateOf(emptySet<String>()) }
    val filteredProjects = remember(state.projects, searchQuery, collapsed) {
        filterProjectsByQuery(state.projects, searchQuery).map { group ->
            if (group.project.id in collapsed) group.copy(isExpanded = false) else group
        }
    }
    val projectActions = if (searchQuery.isBlank()) actions else actions.copy(
        onToggleProject = { id -> collapsed = if (id in collapsed) collapsed - id else collapsed + id },
    )
    Column(
        modifier = modifier
            .fillMaxSize()
            .background(colors.bgSunken)
            .drawWithContent {
                drawContent()
                val stroke = 1.dp.toPx()
                drawLine(
                    color = colors.borderLineSubtle,
                    start = Offset(size.width - stroke / 2f, 0f),
                    end = Offset(size.width - stroke / 2f, size.height),
                    strokeWidth = stroke,
                )
            }
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 12.dp, end = 12.dp, top = 12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            EnvironmentSwitcherCard(state, connectionState, actions.onOpenEnvironments)
            DrawerSearchField(searchQuery, onSearchQueryChange)
        }
        LazyColumn(
            modifier = Modifier.weight(1f).fillMaxWidth(),
            contentPadding = PaddingValues(start = 12.dp, end = 12.dp, top = 10.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            workspaceShortcut(state.selectedSessionId, searchQuery, actions.onOpenHome)
            activeRows(activeSessions, state.selectedSessionId, actions)
            item(key = "projects-header") {
                DrawerHeading(if (searchQuery.isBlank()) "PROJECTS" else "SEARCH RESULTS")
            }
            when {
                state.isLoadingWorkspace && state.projects.isEmpty() -> item(key = "loading") {
                    DrawerLoadingState()
                }

                state.projects.isEmpty() -> item(key = "empty-projects") {
                    FabrikEmptyState(
                        title = "No projects yet",
                        description = "Add a project on your desktop to start chatting.",
                        icon = Icons.Rounded.FolderOpen,
                    )
                }

                filteredProjects.isEmpty() -> item(key = "empty-search") {
                    FabrikEmptyState(
                        title = "No matching chats",
                        description = "Try a different search.",
                        icon = Icons.Rounded.SearchOff,
                    )
                }

                else -> projectGroups(
                    groups = filteredProjects,
                    selectedSessionId = state.selectedSessionId,
                    activeSessionIds = if (state.isConnected) state.activeSessionIds else emptySet(),
                    canEdit = state.isConnected && state.canChat,
                    actions = projectActions,
                )
            }
        }
    }
}

private fun LazyListScope.workspaceShortcut(sessionId: String?, query: String, onHome: () -> Unit) {
    if (sessionId == null || query.isNotBlank()) return
    item(key = "workspace") {
        val colors = LocalFabrikColors.current
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).clip(RoundedCornerShape(FabrikRadius.Control))
                .clickable(role = Role.Button, onClick = onHome).padding(horizontal = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Icon(Icons.Rounded.Home, null, Modifier.size(20.dp), tint = colors.accent)
            Text("Workspace", style = FabrikTextStyles.BodyStrong, color = colors.textFg)
        }
    }
}

private fun LazyListScope.activeRows(
    activeSessions: List<ACPSession>,
    selectedSessionId: String?,
    actions: ChatSidebarActions,
) {
    if (activeSessions.isNotEmpty()) {
        item(key = "active-header") { DrawerHeading("ACTIVE NOW") }
        items(activeSessions, key = { "active-${it.id}" }) { session ->
            ActiveSessionRow(
                session = session,
                selected = selectedSessionId == session.id,
                onClick = { actions.onSelectSession(session) },
                modifier = Modifier.animateItem(),
            )
        }
    }
}

@Composable
private fun DrawerHeading(label: String) {
    val colors = LocalFabrikColors.current
    Row(
        Modifier.fillMaxWidth().padding(start = 6.dp, end = 6.dp, top = 14.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(label, Modifier.semantics { heading() }, style = FabrikTextStyles.Eyebrow, color = colors.textMuted)
        HorizontalDivider(Modifier.weight(1f), color = colors.borderLineSubtle)
    }
}

private fun LazyListScope.projectGroups(
    groups: List<ProjectThreadsGroup>,
    selectedSessionId: String?,
    activeSessionIds: Set<String>,
    canEdit: Boolean,
    actions: ChatSidebarActions,
) {
    groups.forEach { group ->
        item(key = "project-${group.project.id}") {
            ProjectRow(group = group, actions = actions, canEdit = canEdit, modifier = Modifier.animateItem())
        }
        if (!group.isExpanded) return@forEach
        when {
            group.isLoading -> item(key = "project-loading-${group.project.id}") {
                InlineLoadingRow("Loading chats…")
            }

            group.sessions.isEmpty() -> item(key = "project-empty-${group.project.id}") {
                Text(
                    text = "No chats yet",
                    style = FabrikTextStyles.Meta,
                    color = LocalFabrikColors.current.textMuted,
                    modifier = Modifier.padding(start = 28.dp, top = 2.dp, bottom = 6.dp),
                )
            }

            else -> items(
                items = group.sessions,
                key = { session -> "session-${group.project.id}-${session.id}" },
            ) { session ->
                ThreadRow(
                    session = session,
                    selected = selectedSessionId == session.id,
                    active = session.id in activeSessionIds,
                    canEdit = canEdit,
                    actions = actions,
                    modifier = Modifier.animateItem(),
                )
            }
        }
    }
}

@Composable
private fun EnvironmentSwitcherCard(
    state: ChatWorkspaceState,
    connectionState: ConnectionState,
    onOpenEnvironments: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikCard(
        onClick = onOpenEnvironments,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            FabrikConnectionDot(
                tone = connectionTone(connectionState),
                pulsing = connectionPulse(connectionState),
                size = 10.dp,
                contentDescription = connectionStatusLabel(connectionState),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = state.environmentName?.takeIf { it.isNotBlank() } ?: "No environment",
                    style = FabrikTextStyles.Title,
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = connectionStatusLabel(connectionState),
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                    maxLines = 1,
                )
            }
            Icon(
                imageVector = Icons.Rounded.ChevronRight,
                contentDescription = "Open environments",
                tint = colors.textMuted,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}

@Composable
private fun DrawerSearchField(searchQuery: String, onSearchQueryChange: (String) -> Unit) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Control)
    BasicTextField(
        value = searchQuery,
        onValueChange = onSearchQueryChange,
        modifier = Modifier.fillMaxWidth().semantics { contentDescription = "Search chats" },
        singleLine = true,
        textStyle = FabrikTextStyles.Body.copy(color = colors.textFg),
        cursorBrush = SolidColor(colors.accent),
        decorationBox = { innerTextField ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 48.dp)
                    .clip(shape)
                    .background(colors.bgCard)
                    .border(1.dp, colors.borderLineSubtle, shape)
                    .padding(start = 10.dp, end = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(
                    imageVector = Icons.Rounded.Search,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp),
                )
                Box(modifier = Modifier.weight(1f)) {
                    if (searchQuery.isEmpty()) {
                        Text(
                            text = "Search chats",
                            style = FabrikTextStyles.Body,
                            color = colors.textPlaceholder,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    innerTextField()
                }
                if (searchQuery.isNotEmpty()) {
                    Box(
                        modifier = Modifier
                            .size(48.dp)
                            .clip(CircleShape)
                            .clickable(role = Role.Button) { onSearchQueryChange("") }
                            .semantics { contentDescription = "Clear search" },
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.Close,
                            contentDescription = null,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp),
                        )
                    }
                }
            }
        },
    )
}

@Composable
private fun SelectedThreadIndicator(selected: Boolean) {
    val colors = LocalFabrikColors.current
    Box(
        modifier = Modifier
            .width(3.dp)
            .height(24.dp)
            .clip(RoundedCornerShape(percent = 50))
            .background(if (selected) colors.accent else Color.Transparent),
    )
}

@Composable
private fun ActiveSessionRow(
    session: ACPSession,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(shape)
            .semantics { this.selected = selected }
            .background(if (selected) colors.accentSubtle else Color.Transparent)
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .padding(start = 4.dp, end = 10.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        SelectedThreadIndicator(selected = selected)
        FabrikConnectionDot(
            tone = StatusTone.INFO,
            pulsing = true,
            size = 8.dp,
            contentDescription = "Active turn",
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = deriveThreadTitle(session),
                style = if (selected) FabrikTextStyles.BodyStrong else FabrikTextStyles.Body,
                color = if (selected) colors.accentText else colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (session.provider.isNotBlank()) {
                Text(
                    text = session.provider,
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun ProjectRow(
    group: ProjectThreadsGroup,
    canEdit: Boolean,
    actions: ChatSidebarActions,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val project = group.project
    val repoPath = project.repoPath?.takeIf { it.isNotBlank() }
    Row(
        modifier = modifier.fillMaxWidth().heightIn(min = 48.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            modifier = Modifier
                .weight(1f)
                .heightIn(min = 48.dp)
                .clip(RoundedCornerShape(FabrikRadius.Control))
                .clickable(role = Role.Button) {
                    haptics.tap()
                    actions.onToggleProject(project.id)
                }
                .padding(horizontal = 4.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Icon(
                imageVector = if (group.isExpanded) Icons.Rounded.ExpandMore else Icons.Rounded.ChevronRight,
                contentDescription = if (group.isExpanded) "Collapse project" else "Expand project",
                tint = colors.textMuted,
                modifier = Modifier.size(20.dp),
            )
            ProjectMonogram(projectDisplayName(project), compact = true)
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = projectDisplayName(project),
                    style = FabrikTextStyles.BodyStrong,
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = repoPath ?: "${group.sessions.size} chats",
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (canEdit && !repoPath.isNullOrBlank()) {
            ChatIconButton(
                icon = Icons.Rounded.Add,
                tint = colors.accentText,
                contentDescription = "New chat in ${projectDisplayName(project)}",
                onClick = { actions.onNewChat(repoPath) },
            )
        }
    }
}

@Composable
private fun ThreadRow(
    session: ACPSession,
    canEdit: Boolean,
    selected: Boolean,
    active: Boolean,
    actions: ChatSidebarActions,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    var menuOpen by remember(session.id, canEdit) { mutableStateOf(false) }
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(shape)
            .threadActionSwipe(enabled = canEdit && !menuOpen) {
                haptics.tap()
                menuOpen = true
            }
            .semantics { this.selected = selected }
            .background(if (selected) colors.accentSubtle else Color.Transparent)
            .clickable(role = Role.Button) {
                haptics.tap()
                actions.onSelectSession(session)
            }
            .padding(start = 12.dp, end = 2.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        SelectedThreadIndicator(selected = selected)
        if (active) {
            FabrikConnectionDot(
                tone = StatusTone.INFO,
                pulsing = true,
                size = 7.dp,
                contentDescription = "Running",
            )
        } else {
            Spacer(Modifier.width(7.dp))
        }
        Column(modifier = Modifier.weight(1f).padding(vertical = 4.dp)) {
            Text(
                text = deriveThreadTitle(session),
                style = if (selected) FabrikTextStyles.BodyStrong else FabrikTextStyles.Body,
                color = if (selected) colors.accentText else colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text(
                    text = session.provider.ifBlank { "chat" },
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                val relative = formatRelativeTime(sessionActivityTimestamp(session), LocalWorkspaceTime.current)
                if (relative.isNotEmpty()) {
                    Text(
                        text = "·",
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                        maxLines = 1,
                    )
                    Text(
                        text = relative,
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                        maxLines = 1,
                    )
                }
            }
        }
        if (canEdit) Box {
            ChatIconButton(
                icon = Icons.Rounded.MoreVert,
                contentDescription = "Actions for ${deriveThreadTitle(session)}",
                onClick = { menuOpen = true },
            )
            ThreadOverflowMenu(
                expanded = menuOpen,
                archived = session.archivedAt.isNotBlank(),
                onDismiss = { menuOpen = false },
                onRename = {
                    menuOpen = false
                    actions.onRenameSession(session)
                },
                onArchive = {
                    menuOpen = false
                    actions.onArchiveSession(session)
                },
                onDelete = {
                    menuOpen = false
                    actions.onDeleteSession(session)
                },
            )
        }
    }
}

@Composable
private fun BoxScope.ThreadOverflowMenu(
    expanded: Boolean,
    archived: Boolean,
    onDismiss: () -> Unit,
    onRename: () -> Unit,
    onArchive: () -> Unit,
    onDelete: () -> Unit,
) {
    FabrikGlassDropdownMenu(expanded = expanded, onDismissRequest = onDismiss) {
        ChatDropdownMenuItem("Rename", Icons.Rounded.Edit, onClick = onRename)
        ChatDropdownMenuItem(
            text = if (archived) "Unarchive" else "Archive",
            icon = if (archived) Icons.Rounded.Unarchive else Icons.Rounded.Archive,
            onClick = onArchive,
        )
        ChatDropdownMenuItem("Delete", Icons.Rounded.Delete, onClick = onDelete, danger = true)
    }
}

@Composable
private fun DrawerLoadingState() {
    val colors = LocalFabrikColors.current
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        CircularProgressIndicator(color = colors.accent, modifier = Modifier.size(24.dp), strokeWidth = 2.dp)
        Text(text = "Loading workspace…", style = FabrikTextStyles.Meta, color = colors.textMuted)
    }
}

@Composable
private fun InlineLoadingRow(label: String) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(start = 28.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        CircularProgressIndicator(color = colors.accent, modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
        Text(text = label, style = FabrikTextStyles.Meta, color = colors.textMuted)
    }
}

private fun sessionActivityTimestamp(session: ACPSession): String =
    session.lastTurnAt.ifBlank { session.lastMessageAt }.ifBlank { session.createdAt }
