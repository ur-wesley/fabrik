package io.w4y.fabrik.feature.chat.viewmodel

import androidx.compose.runtime.Immutable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent

/** Lightweight UI-only state layered over [io.w4y.fabrik.core.chat.model.ChatWorkspaceState]. */
@Immutable
data class ChatUiExtras(
    val drawerSearchQuery: String = "",
    val showModelPicker: Boolean = false,
    val showThinkingPicker: Boolean = false,
    val showAgentPicker: Boolean = false,
    val showComposerOptions: Boolean = false,
    val renameDialogSession: ACPSession? = null,
    val deleteDialogSession: ACPSession? = null,
    val newChatProjectRepo: String? = null,
)

/** Compose state holder for [ChatUiExtras] and the overlay open/close transitions. */
@Stable
class ChatUiCoordinator(initial: ChatUiExtras = ChatUiExtras()) {
    var extras: ChatUiExtras by mutableStateOf(initial)
        private set

    fun setSearchQuery(query: String) {
        extras = extras.copy(drawerSearchQuery = query)
    }

    fun openModelPicker() {
        extras = extras.copy(showModelPicker = true)
    }

    fun closeModelPicker() {
        extras = extras.copy(showModelPicker = false)
    }

    fun openThinkingPicker() {
        extras = extras.copy(showThinkingPicker = true)
    }

    fun closeThinkingPicker() {
        extras = extras.copy(showThinkingPicker = false)
    }

    fun openAgentPicker() {
        extras = extras.copy(showAgentPicker = true)
    }

    fun closeAgentPicker() {
        extras = extras.copy(showAgentPicker = false)
    }

    fun openComposerOptions() {
        extras = extras.copy(showComposerOptions = true)
    }

    fun closeComposerOptions() {
        extras = extras.copy(showComposerOptions = false)
    }

    fun openRename(session: ACPSession) {
        extras = extras.copy(renameDialogSession = session)
    }

    fun closeRename() {
        extras = extras.copy(renameDialogSession = null)
    }

    fun openDelete(session: ACPSession) {
        extras = extras.copy(deleteDialogSession = session)
    }

    fun closeDelete() {
        extras = extras.copy(deleteDialogSession = null)
    }

    fun openNewChat(repoPath: String) {
        extras = extras.copy(newChatProjectRepo = repoPath)
    }

    fun closeNewChat() {
        extras = extras.copy(newChatProjectRepo = null)
    }
}

/** Options chosen in the New chat sheet before creating a session. */
@Immutable
data class NewChatRequest(
    val repoPath: String,
    val provider: String,
    val model: String,
    val agent: String = "",
    val thinkingLevel: String = "",
    val accessMode: String = "",
)

/**
 * Every controller intent the chat workspace can raise.
 *
 * `:app` wires each callback to the matching [io.w4y.fabrik.core.chat.controller.ChatController]
 * method; session-targeted actions pass the target session id directly.
 */
@Immutable
data class ChatWorkspaceActions(
    val onOpenHome: () -> Unit = {},
    val onSelectSession: (String) -> Unit = {},
    val onToggleProject: (String) -> Unit = {},
    val onLoadOlder: () -> Unit = {},
    val onRefresh: () -> Unit = {},
    val onDraftChange: (String) -> Unit = {},
    val onSend: () -> Unit = {},
    val onQueue: (String) -> Unit = {},
    val onSteer: (String) -> Unit = {},
    val onResend: (String) -> Unit = {},
    val onStop: () -> Unit = {},
    val onDismissSendState: () -> Unit = {},
    val onRemoveQueued: (String) -> Unit = {},
    val onResumeQueue: () -> Unit = {},
    val onReplyPermission: (requestId: String, decision: String, message: String) -> Unit = { _, _, _ -> },
    val onReplyQuestion: (formId: String, answerJson: String) -> Unit = { _, _ -> },
    val onRejectQuestion: (formId: String) -> Unit = {},
    val onSetProvider: (provider: String, model: String) -> Unit = { _, _ -> },
    val onLoadModels: (String) -> Unit = {},
    val onSetThinking: (String) -> Unit = {},
    val onSetAgent: (String) -> Unit = {},
    val onSetAccessMode: (String) -> Unit = {},
    val onSetPendingWorktree: (Boolean) -> Unit = {},
    val onCompactWithInstructions: (String) -> Unit = {},
    val onAddAttachment: (ChatAttachment) -> String? = { null },
    val onRemoveAttachment: (String) -> Unit = {},
    val onStartEditingQueued: (ChatQueueItem) -> Unit = {},
    val onCancelEditingQueued: () -> Unit = {},
    val onReorderQueued: (queueId: String, beforeQueueId: String) -> Unit = { _, _ -> },
    val onSteerQueued: (String) -> Unit = {},
    val onListProjectFiles: suspend (String) -> List<CanvasProjectFile> = { emptyList() },
    val onGetSessionTools: suspend () -> ChatSessionToolsState? = { null },
    val favoriteModelKeys: Set<String> = emptySet(),
    val onToggleFavoriteModel: (String) -> Unit = {},
    val onRenameSession: (sessionId: String, title: String) -> Unit = { _, _ -> },
    val onArchiveSession: (sessionId: String, archived: Boolean) -> Unit = { _, _ -> },
    val onDeleteSession: (sessionId: String) -> Unit = {},
    val onForkSession: (messageId: String) -> Unit = {},
    val onCompactSession: () -> Unit = {},
    val onCreateNewChat: (NewChatRequest) -> Unit = {},
    val onDismissError: (String?) -> Unit = {},
    val onReadHtmlRender: suspend (sessionId: String, renderId: String) -> CanvasChatHTMLRender? =
        { _, _ -> null },
    val onReadArtifact: suspend (sessionId: String, artifactId: String) -> RepoFileContent? =
        { _, _ -> null },
    val onReadArtifactBinary: suspend (sessionId: String, artifactId: String) -> RepoBinaryContent? =
        { _, _ -> null },
)

/** Callbacks for the sidebar drawer. */
@Immutable
data class ChatSidebarActions(
    val onOpenHome: () -> Unit = {},
    val onSelectSession: (ACPSession) -> Unit = {},
    val onToggleProject: (String) -> Unit = {},
    val onNewChat: (String) -> Unit = {},
    val onRenameSession: (ACPSession) -> Unit = {},
    val onArchiveSession: (ACPSession) -> Unit = {},
    val onDeleteSession: (ACPSession) -> Unit = {},
    val onOpenEnvironments: () -> Unit = {},
)

/** Callbacks for the top bar and its overflow menu. */
@Immutable
data class ChatTopBarActions(
    val onOpenDrawer: () -> Unit = {},
    val onNewChat: () -> Unit = {},
    val onRename: () -> Unit = {},
    val onFork: () -> Unit = {},
    val onCompact: () -> Unit = {},
    val onArchive: () -> Unit = {},
    val onDelete: () -> Unit = {},
    val onOpenEnvironments: () -> Unit = {},
)
