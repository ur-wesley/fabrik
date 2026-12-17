package io.w4y.fabrik.core.chat.model

import io.w4y.fabrik.core.chat.reducer.TurnGuard
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.SuggestedAction
import io.w4y.fabrik.core.protocol.TodoItem
import io.w4y.fabrik.core.protocol.ToolEditEvent
import io.w4y.fabrik.core.protocol.ToolExecEvent
import io.w4y.fabrik.core.protocol.ToolLocation

/** Default number of history messages requested when a thread opens or asks for an older page. */
const val HISTORY_PAGE_SIZE: Int = 50

/** A project header in the chat sidebar together with its sessions and expansion state. */
data class ProjectThreadsGroup(
    val project: CanvasProject,
    val boardId: String? = null,
    val sessions: List<ACPSession> = emptyList(),
    val isExpanded: Boolean = true,
    val isLoading: Boolean = false,
)

/** One tool step folded out of the live patch stream for a single turn. */
data class ToolStepState(
    val id: String,
    val taskId: String? = null,
    val tool: String = "",
    val toolKind: String = "",
    val title: String = "",
    val status: String = "",
    val detail: String? = null,
    val edit: ToolEditEvent? = null,
    val exec: ToolExecEvent? = null,
    val locations: List<ToolLocation> = emptyList(),
)

/**
 * The in-flight turn currently displayed for a thread.
 *
 * [lastIndex] is the highest patch index folded into this turn. It is adopted from the server's
 * `ActiveChatTurn.last_index` when joining a turn mid-flight and is never inferred from the size of the
 * replayed event list. Patches with an index at or below [lastIndex] are dropped.
 */
data class LiveTurnState(
    val turnId: String,
    val lastIndex: Int,
    val streamingText: String = "",
    val thinkingText: String = "",
    val toolSteps: List<ToolStepState> = emptyList(),
    val todos: List<TodoItem> = emptyList(),
    val htmlRenders: List<HTMLRenderRef> = emptyList(),
    val suggestedActions: List<SuggestedAction> = emptyList(),
    val compaction: CompactionNotice? = null,
    val startedAt: String? = null,
    val hasPendingRefresh: Boolean = false,
    val inlineError: String? = null,
    val isDone: Boolean = false,
)

/** One compaction marker emitted during a turn (running or completed). */
data class CompactionNotice(
    val label: String,
    val detail: String = "",
    val running: Boolean = false,
)

/** Delivery state of the composer's last send attempt. */
sealed interface SendState {
    /** No send is pending and nothing needs the user's attention. */
    data object Idle : SendState

    /** A turn was submitted and has not settled yet. */
    data class Sending(val submittedText: String) : SendState

    /** The backend refused the send because another turn owns the session; the text is preserved. */
    data class BusyPromptQueue(val submittedText: String) : SendState

    /** The send failed in a way where it may or may not have reached the backend. */
    data class DeliveryUnknown(val submittedText: String, val error: String) : SendState
}

/** Everything the chat screen needs for one selected thread. */
data class ThreadState(
    val session: ACPSession,
    val messages: List<ChatMessage> = emptyList(),
    val liveTurn: LiveTurnState? = null,
    val queue: List<ChatQueueItem> = emptyList(),
    val queuePaused: Boolean = false,
    val canSteer: Boolean = false,
    val draft: String = "",
    val sendState: SendState = SendState.Idle,
    val pendingPermissions: List<PermissionRequest> = emptyList(),
    val forwardedPermissionIds: Set<String> = emptySet(),
    val pendingQuestions: List<QuestionRequest> = emptyList(),
    val artifacts: List<CanvasChatArtifact> = emptyList(),
    val latestTodos: List<TodoItem> = emptyList(),
    val isLoadingHistory: Boolean = false,
    val historyLimit: Int = HISTORY_PAGE_SIZE,
    val canLoadMore: Boolean = false,
    val errorBanner: String? = null,
    val turnGuard: TurnGuard = TurnGuard(),
)

/** Full immutable state of the chat workspace for one bound environment. */
data class ChatWorkspaceState(
    val environmentId: String? = null,
    val environmentName: String? = null,
    val connectionGeneration: Long = 0L,
    val isConnected: Boolean = false,
    val permissions: PermissionsView? = null,
    val projects: List<ProjectThreadsGroup> = emptyList(),
    val activeSessionIds: Set<String> = emptySet(),
    val selectedSessionId: String? = null,
    val thread: ThreadState? = null,
    val draftsBySession: Map<String, String> = emptyMap(),
    val attachmentsBySession: Map<String, List<ChatAttachment>> = emptyMap(),
    val editingQueuedBySession: Map<String, ChatQueueItem> = emptyMap(),
    val stashedDraftBySession: Map<String, String> = emptyMap(),
    val pendingWorktreeBySession: Set<String> = emptySet(),
    val providers: List<ProviderDiscovery> = emptyList(),
    val modelsByProvider: Map<String, List<ProviderModel>> = emptyMap(),
    val isLoadingWorkspace: Boolean = false,
    val isRefreshing: Boolean = false,
    val errorBanner: String? = null,
) {
    /** True only when the paired device holds the chat capability. View-only devices cannot send. */
    val canChat: Boolean
        get() = permissions?.has(Capability.CHAT) == true

    /** True only when the paired device holds the edit capability. */
    val canEdit: Boolean
        get() = permissions?.has(Capability.EDIT) == true

    /** Sessions with a running turn, in project order. */
    val activeSessions: List<ACPSession>
        get() {
            if (activeSessionIds.isEmpty()) return emptyList()
            return projects
                .flatMap { it.sessions }
                .filter { it.id in activeSessionIds }
                .distinctBy { it.id }
        }

    /** Staged composer attachments for the selected session. */
    val selectedAttachments: List<ChatAttachment>
        get() = attachmentsFor(selectedSessionId)

    /** Queued item currently being edited in the composer for the selected session, if any. */
    val selectedEditingQueued: ChatQueueItem?
        get() = editingQueuedFor(selectedSessionId)

    /** True when the selected thread creates a new git worktree before its first turn. */
    val selectedPendingWorktree: Boolean
        get() = hasPendingWorktree(selectedSessionId)

    /** Staged composer attachments for [sessionId]. */
    fun attachmentsFor(sessionId: String?): List<ChatAttachment> =
        if (sessionId == null) emptyList() else attachmentsBySession[sessionId].orEmpty()

    /** Queued item being edited for [sessionId], if any. */
    fun editingQueuedFor(sessionId: String?): ChatQueueItem? =
        if (sessionId == null) null else editingQueuedBySession[sessionId]

    /** True when [sessionId] should create a git worktree before its first turn. */
    fun hasPendingWorktree(sessionId: String?): Boolean =
        sessionId != null && sessionId in pendingWorktreeBySession
}
