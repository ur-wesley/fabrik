package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDialog
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiCoordinator
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiExtras
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.selectedThreadRepoPath

/** Hosts every sheet and dialog driven by [ChatUiExtras]. */
@Composable
fun ChatWorkspaceDialogs(
    state: ChatWorkspaceState,
    session: ACPSession?,
    extras: ChatUiExtras,
    coordinator: ChatUiCoordinator,
    actions: ChatWorkspaceActions,
) {
    if (extras.showModelPicker) {
        ModelPickerSheet(
            state = state,
            currentSession = session,
            favoriteModels = actions.favoriteModelKeys,
            onToggleFavorite = actions.onToggleFavoriteModel,
            onDismiss = coordinator::closeModelPicker,
            onSelect = { provider, model ->
                actions.onSetProvider(provider, model)
                coordinator.closeModelPicker()
            },
            onLoadModels = actions.onLoadModels,
        )
    }
    if (extras.showThinkingPicker) {
        ThinkingPickerSheet(
            state = state,
            currentSession = session,
            onDismiss = coordinator::closeThinkingPicker,
            onSelect = { level ->
                actions.onSetThinking(level)
                coordinator.closeThinkingPicker()
            },
        )
    }
    if (extras.showAgentPicker) {
        AgentPickerSheet(
            currentSession = session,
            onDismiss = coordinator::closeAgentPicker,
            onSelect = { agent ->
                actions.onSetAgent(agent)
                coordinator.closeAgentPicker()
            },
        )
    }
    val thread = state.thread
    if (extras.showComposerOptions && thread != null) {
        ComposerOptionsSheet(
            state = state,
            thread = thread,
            projectRepoPath = selectedThreadRepoPath(state),
            actions = actions,
            onDismiss = coordinator::closeComposerOptions,
        )
    }
    extras.renameDialogSession?.let { target ->
        RenameThreadDialog(
            session = target,
            onDismiss = coordinator::closeRename,
            onConfirm = { title ->
                actions.onRenameSession(target.id, title)
                coordinator.closeRename()
            },
        )
    }
    extras.deleteDialogSession?.let { target ->
        DeleteThreadConfirmDialog(
            session = target,
            onDismiss = coordinator::closeDelete,
            onConfirm = {
                actions.onDeleteSession(target.id)
                coordinator.closeDelete()
            },
        )
    }
    extras.newChatProjectRepo?.let { repoPath ->
        NewChatSheet(
            projectRepo = repoPath,
            state = state,
            onDismiss = coordinator::closeNewChat,
            onCreate = { request ->
                actions.onCreateNewChat(request)
                coordinator.closeNewChat()
            },
            onLoadModels = actions.onLoadModels,
        )
    }
}

/** Rename dialog for one thread. */
@Composable
fun RenameThreadDialog(
    session: ACPSession,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    var title by remember(session.id) { mutableStateOf(deriveThreadTitle(session)) }
    FabrikGlassDialog(onDismissRequest = onDismiss) {
        Text(text = "Rename thread", style = FabrikTextStyles.Title, color = colors.textFg)
        OutlinedTextField(
            value = title,
            onValueChange = { title = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            placeholder = {
                Text(text = "Thread title", style = FabrikTextStyles.Body, color = colors.textPlaceholder)
            },
            textStyle = FabrikTextStyles.Body,
            shape = RoundedCornerShape(FabrikRadius.Card),
            colors = chatOutlinedTextFieldColors(),
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        ) {
            ChatActionButton(label = "Cancel", onClick = onDismiss, style = ChatButtonStyle.SECONDARY)
            ChatActionButton(
                label = "Save",
                onClick = { onConfirm(title.trim()) },
                enabled = title.isNotBlank(),
                style = ChatButtonStyle.PRIMARY,
            )
        }
    }
}

/** Destructive confirmation for deleting one thread. */
@Composable
fun DeleteThreadConfirmDialog(
    session: ACPSession,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassDialog(onDismissRequest = onDismiss) {
        Text(text = "Delete thread?", style = FabrikTextStyles.Title, color = colors.textFg)
        Text(
            text = "\"${deriveThreadTitle(session)}\" will be closed and removed from your threads. " +
                "This cannot be undone.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        ) {
            ChatActionButton(label = "Cancel", onClick = onDismiss, style = ChatButtonStyle.SECONDARY)
            ChatActionButton(label = "Delete", onClick = onConfirm, style = ChatButtonStyle.DANGER)
        }
    }
}
