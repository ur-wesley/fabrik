package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel

/** Every input the deterministic chat reducer understands. */
sealed interface ChatAction {
    /** Resets the whole workspace for a new environment and advances the connection generation. */
    data class SwitchEnvironment(
        val environmentId: String?,
        val environmentName: String? = null,
    ) : ChatAction

    /** Transport connectivity changed. */
    data class ConnectionChanged(val connected: Boolean) : ChatAction

    /** Effective device permissions for the bound environment were loaded. */
    data class PermissionsLoaded(val permissions: PermissionsView?) : ChatAction

    /** The project list and the currently running chats were loaded. */
    data class WorkspaceLoaded(
        val projects: List<CanvasProject>,
        val activeSessions: List<ActiveChatSession> = emptyList(),
    ) : ChatAction

    /** Sessions for one project group arrived. */
    data class ProjectSessionsLoaded(
        val projectId: String,
        val sessions: List<ACPSession> = emptyList(),
        val boardId: String? = null,
    ) : ChatAction

    /** Expand or collapse one project group. */
    data class ToggleProjectExpanded(val projectId: String) : ChatAction

    /** Provider discovery cards were loaded. */
    data class ProvidersLoaded(val providers: List<ProviderDiscovery>) : ChatAction

    /** Models for one provider were loaded. */
    data class ModelsLoaded(val provider: String, val models: List<ProviderModel>) : ChatAction

    /** Select a thread, saving the current draft and restoring the target thread's draft. */
    data class SelectSession(
        val sessionId: String?,
        val session: ACPSession? = null,
    ) : ChatAction

    /** Initial parallel load (history, active turn, queue) for a selected session finished. */
    data class ThreadSnapshotsLoaded(
        val sessionId: String,
        val session: ACPSession? = null,
        val messages: List<ChatMessage> = emptyList(),
        val activeTurn: ActiveChatTurn? = null,
        val queue: CanvasChatQueueEvent? = null,
        val artifacts: List<CanvasChatArtifact>? = null,
        val historyLimit: Int = 50,
    ) : ChatAction

    /** Fresh history for the selected session arrived (after done, history rewrite, resync or paging). */
    data class HistoryRefreshed(
        val sessionId: String,
        val messages: List<ChatMessage>,
        val activeTurn: ActiveChatTurn? = null,
        val queue: CanvasChatQueueEvent? = null,
        val artifacts: List<CanvasChatArtifact>? = null,
        val historyLimit: Int? = null,
        val reconcileTurn: Boolean = true,
    ) : ChatAction

    /** The session's artifact list was reloaded after a thread open or artifacts-changed event. */
    data class ArtifactsLoaded(
        val sessionId: String,
        val artifacts: List<CanvasChatArtifact>,
    ) : ChatAction

    /** Pending forwarded prompts for [sessionId] were fetched from the host. */
    data class ForwardedPromptsLoaded(
        val sessionId: String,
        val prompts: List<ForwardedPromptDto> = emptyList(),
    ) : ChatAction

    /** The composer draft changed. */
    data class DraftChanged(val text: String) : ChatAction

    /** One attachment was staged in the composer for [sessionId]. */
    data class AddAttachment(val sessionId: String, val attachment: ChatAttachment) : ChatAction

    /** One staged attachment was removed from the composer for [sessionId]. */
    data class RemoveAttachment(val sessionId: String, val attachmentId: String) : ChatAction

    /** Every staged attachment was dropped for [sessionId]. */
    data class ClearAttachments(val sessionId: String) : ChatAction

    /** The composer started editing queued item [item]; the current draft is stashed. */
    data class StartEditingQueued(val sessionId: String, val item: ChatQueueItem) : ChatAction

    /** Editing a queued item was abandoned; the stashed draft is restored. */
    data class CancelEditingQueued(val sessionId: String) : ChatAction

    /** Editing a queued item was saved; the stashed draft is restored. */
    data class FinishEditingQueued(val sessionId: String) : ChatAction

    /** Toggles creating a git worktree before the thread's first turn. */
    data class SetPendingWorktree(val sessionId: String, val enabled: Boolean) : ChatAction

    /** The user submitted the current draft. */
    data class SendStarted(val submittedText: String) : ChatAction

    /** The send stream returned normally. */
    data object SendConfirmed : ChatAction

    /** The backend refused the send because another turn is in flight; the text is kept for queueing. */
    data class SendRejectedBusy(val submittedText: String) : ChatAction

    /** The send failed in a way where delivery is unknown. */
    data class SendUncertain(val submittedText: String, val error: String) : ChatAction

    /** Dismiss the busy or delivery-unknown send state. */
    data object DismissSendState : ChatAction

    /** A session record changed (renamed, settings changed, archived, forked...). */
    data class SessionUpdated(
        val session: ACPSession,
        val repoPath: String? = null,
    ) : ChatAction

    /** A session disappeared (closed or deleted). */
    data class SessionRemoved(val sessionId: String) : ChatAction

    /** Show a banner either workspace-wide or on one selected thread. */
    data class ErrorBanner(
        val message: String?,
        val sessionId: String? = null,
    ) : ChatAction

    /** Clear error banners. */
    data class DismissError(val sessionId: String? = null) : ChatAction

    /** A pending permission prompt was answered. */
    data class PermissionAnswered(val requestId: String) : ChatAction

    /** A pending question form was answered or rejected. */
    data class QuestionAnswered(val formId: String) : ChatAction

    /** A server broadcast event arrived. */
    data class EventReceived(val event: FabrikEvent) : ChatAction
}
