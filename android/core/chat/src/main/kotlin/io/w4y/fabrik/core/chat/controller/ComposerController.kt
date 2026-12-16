package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatAttachments
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.ThreadWorktreeInfo
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Callbacks the composer uses to drive controller-owned thread operations. */
internal data class ComposerCallbacks(
    val refreshThread: (Long, String) -> Unit,
    val rename: (String, String) -> Unit,
    val fork: () -> Unit,
    val compactPlain: () -> Unit,
)

/**
 * Composer-side commands for [ChatController]: attachments, slash commands, queued-message editing,
 * turn-0 worktrees and `@` file / tools lookups.
 */
@Suppress("TooManyFunctions")
internal class ComposerController(
    private val gateway: ChatGateway,
    private val scope: CoroutineScope,
    private val currentState: () -> ChatWorkspaceState,
    private val dispatch: (ChatAction) -> Unit,
    private val isCurrent: (Long) -> Boolean,
    callbacks: ComposerCallbacks,
) {
    private val sendMutexes = ConcurrentHashMap<String, Mutex>()
    private val queueMutexes = ConcurrentHashMap<String, Mutex>()
    private val refreshThread = callbacks.refreshThread
    private val rename = callbacks.rename
    private val fork = callbacks.fork
    private val compactPlain = callbacks.compactPlain

    /** Submits the current draft, attachment-only message or edited queued item. */
    fun sendMessage() {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        val snapshot = currentState()
        if (!canSendNow(snapshot)) return
        val selected = snapshot.selectedSessionId ?: return
        scope.launch { sendSerialized(gen, selected) }
    }

    /** Queues [text] (plus staged attachments) behind the running turn or starts it when idle. */
    fun queueMessage(text: String) {
        val trimmed = text.trim()
        val gen = currentGeneration()
        if (!isCurrent(gen) || !currentState().canChat) return
        val selected = currentState().selectedSessionId ?: return
        if (trimmed.isEmpty() && currentState().attachmentsFor(selected).isEmpty()) return
        scope.launch {
            mutexFor(queueMutexes, "$gen:$selected").withLock {
                if (!isCurrent(gen) || currentState().selectedSessionId != selected) return@withLock
                val attachments = currentState().attachmentsFor(selected)
                if (trimmed.isEmpty() && attachments.isEmpty()) return@withLock
                val attachmentsJson = ChatAttachments.encodeJson(attachments)
                val result = safeCall { gateway.enqueue(selected, trimmed, attachmentsJson) }
                if (!isCurrent(gen)) return@withLock
                result.fold(
                    onSuccess = {
                        dismissBusyPrompt(selected, trimmed)
                        clearDraftIfMatches(selected, trimmed)
                        if (attachments.isNotEmpty()) dispatch(ChatAction.ClearAttachments(selected))
                        refreshThread(gen, selected)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Queue failed", selected)) },
                )
            }
        }
    }

    /** Steers [text] (plus staged attachments) into the running turn, queueing when unsupported. */
    fun steerMessage(text: String) {
        val trimmed = text.trim()
        val gen = currentGeneration()
        if (!isCurrent(gen) || !currentState().canChat) return
        val selected = currentState().selectedSessionId ?: return
        if (trimmed.isEmpty() && currentState().attachmentsFor(selected).isEmpty()) return
        scope.launch {
            mutexFor(queueMutexes, "$gen:$selected").withLock {
                if (!isCurrent(gen) || currentState().selectedSessionId != selected) return@withLock
                val attachments = currentState().attachmentsFor(selected)
                if (trimmed.isEmpty() && attachments.isEmpty()) return@withLock
                val attachmentsJson = ChatAttachments.encodeJson(attachments)
                val result = safeCall { gateway.steerDirect(selected, trimmed, attachmentsJson) }
                if (!isCurrent(gen)) return@withLock
                result.fold(
                    onSuccess = {
                        dismissBusyPrompt(selected, trimmed)
                        clearDraftIfMatches(selected, trimmed)
                        if (attachments.isNotEmpty()) dispatch(ChatAction.ClearAttachments(selected))
                        refreshThread(gen, selected)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Steer failed", selected)) },
                )
            }
        }
    }

    /** Compacts the selected session with focus [instructions]; a blank value uses plain compaction. */
    fun compactWithInstructions(instructions: String) {
        val trimmed = instructions.trim()
        if (trimmed.isEmpty()) {
            compactPlain()
            return
        }
        withSelectedSession { gen, sessionId ->
            scope.launch {
                val result = safeCall { gateway.compactWithInstructions(sessionId, trimmed) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { updated ->
                        if (updated != null) dispatch(ChatAction.SessionUpdated(updated))
                        refreshThread(gen, sessionId)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Compact failed", sessionId)) },
                )
            }
        }
    }

    /** Stages [attachment] on the selected session; returns an error string when over the limits. */
    fun addAttachment(attachment: ChatAttachment): String? {
        val snapshot = currentState()
        val sessionId = snapshot.selectedSessionId ?: return "No active chat"
        val error = ChatAttachments.validateAddition(snapshot.attachmentsFor(sessionId), attachment)
        if (error != null) return error
        dispatch(ChatAction.AddAttachment(sessionId, attachment))
        return null
    }

    /** Removes one staged attachment from the selected session. */
    fun removeAttachment(attachmentId: String) {
        val sessionId = currentState().selectedSessionId ?: return
        dispatch(ChatAction.RemoveAttachment(sessionId, attachmentId))
    }

    /** Drops every staged attachment of the selected session. */
    fun clearAttachments() {
        val sessionId = currentState().selectedSessionId ?: return
        dispatch(ChatAction.ClearAttachments(sessionId))
    }

    /** Loads a queued item into the composer for editing, stashing the current draft. */
    fun startEditingQueued(item: ChatQueueItem) {
        val sessionId = currentState().selectedSessionId ?: return
        dispatch(ChatAction.StartEditingQueued(sessionId, item))
    }

    /** Abandons queued-item editing and restores the stashed draft. */
    fun cancelEditingQueued() {
        val sessionId = currentState().selectedSessionId ?: return
        dispatch(ChatAction.CancelEditingQueued(sessionId))
    }

    /** Moves [queueId] before [beforeQueueId] (or to the end when blank) and refreshes the queue. */
    fun reorderQueued(queueId: String, beforeQueueId: String = "") {
        runSelected("Reorder queue") { sessionId -> gateway.reorderQueued(sessionId, queueId, beforeQueueId) }
    }

    /** Promotes [queueId] to the head of the queue, interrupting the running turn. */
    fun steerQueued(queueId: String) {
        runSelected("Steer queued") { sessionId -> gateway.steerQueued(sessionId, queueId) }
    }

    /** Enables or clears the turn-0 git worktree preference for the selected thread. */
    fun setPendingWorktree(enabled: Boolean) {
        val sessionId = currentState().selectedSessionId ?: return
        dispatch(ChatAction.SetPendingWorktree(sessionId, enabled))
    }

    /** Creates an isolated git worktree for the selected thread and records it on the session. */
    fun createWorktreeForCurrent(slug: String = "") {
        withSelectedSession { gen, sessionId ->
            scope.launch {
                val context = resolveContext(sessionId) ?: return@launch
                val result = safeCall { gateway.createWorktree(context.boardId, sessionId, slug.trim()) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { info ->
                        if (info != null) applyWorktreeInfo(sessionId, info)
                        refreshThread(gen, sessionId)
                    },
                    onFailure = {
                        dispatch(ChatAction.ErrorBanner(it.message ?: "Worktree creation failed", sessionId))
                    },
                )
            }
        }
    }

    /** Lists project files matching [query] for the selected thread's board and repo. */
    suspend fun listProjectFiles(query: String = ""): List<CanvasProjectFile> {
        val context = resolveContext() ?: return emptyList()
        if (context.boardId.isEmpty() || context.repoPath.isEmpty()) return emptyList()
        return safeCall { gateway.listProjectFiles(context.boardId, context.repoPath, query) }
            .getOrNull()
            .orEmpty()
    }

    /** Loads skills and MCP state for the selected thread's session and repo. */
    suspend fun getSessionTools(): ChatSessionToolsState? {
        val context = resolveContext() ?: return null
        return safeCall { gateway.getSessionTools(context.sessionId, context.repoPath) }.getOrNull()
    }

    // ---- send helpers ----

    private fun canSendNow(snapshot: ChatWorkspaceState): Boolean {
        if (!snapshot.canChat) {
            dispatch(ChatAction.ErrorBanner("Chat permission is required", snapshot.selectedSessionId))
            return false
        }
        val thread = snapshot.thread ?: return false
        val selected = snapshot.selectedSessionId ?: return false
        if (thread.session.id != selected) return false
        if (thread.sendState is SendState.Sending) return false
        val hasAttachments = snapshot.attachmentsFor(selected).isNotEmpty()
        val hasEditing = snapshot.editingQueuedFor(selected) != null
        return thread.draft.trim().isNotEmpty() || hasAttachments || hasEditing
    }

    private suspend fun sendSerialized(gen: Long, selected: String) {
        mutexFor(sendMutexes, "$gen:$selected").withLock {
            performSend(gen, selected)
        }
    }

    private suspend fun performSend(gen: Long, selected: String) {
        val current = currentState()
        val thread = current.thread
        if (!isCurrent(gen) || current.selectedSessionId != selected || thread == null) return
        if (thread.sendState is SendState.Sending) return
        val editing = current.editingQueuedFor(selected)
        if (editing != null) {
            editQueuedItem(gen, selected, editing)
            return
        }
        val attachments = current.attachmentsFor(selected)
        val text = thread.draft.trim()
        val command = if (attachments.isEmpty() && text.startsWith("/")) parseSlashCommand(text) else null
        if (command != null) {
            handleSlashCommand(gen, selected, command)
            return
        }
        if (text.isNotEmpty() || attachments.isNotEmpty()) {
            deliverMessage(gen, selected, text, attachments)
        }
    }

    private suspend fun editQueuedItem(gen: Long, sessionId: String, item: ChatQueueItem) {
        val body = currentState().thread?.draft?.trim().orEmpty()
        val result = safeCall { gateway.editQueued(sessionId, item.id, body) }
        if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return
        result.fold(
            onSuccess = {
                dispatch(ChatAction.FinishEditingQueued(sessionId))
                refreshThread(gen, sessionId)
            },
            onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Edit queued failed", sessionId)) },
        )
    }

    private suspend fun handleSlashCommand(gen: Long, sessionId: String, command: ParsedSlashCommand) {
        when (command.kind) {
            SlashCommandKind.CLEAR -> {
                dispatch(ChatAction.DraftChanged(""))
                dispatch(ChatAction.ClearAttachments(sessionId))
            }

            SlashCommandKind.RENAME -> {
                if (command.argument.isNotBlank()) rename(command.argument, sessionId)
                dispatch(ChatAction.DraftChanged(""))
            }

            SlashCommandKind.COMPACT -> {
                compactWithInstructions(command.argument)
                dispatch(ChatAction.DraftChanged(""))
            }

            SlashCommandKind.TANGENT -> {
                fork()
                dispatch(ChatAction.DraftChanged(""))
            }

            SlashCommandKind.WORKTREE -> {
                createWorktreeForCurrent(command.argument)
                dispatch(ChatAction.DraftChanged(""))
            }

            SlashCommandKind.AGENT_THEN_SEND -> applyAgentAndDeliver(gen, sessionId, command)
            SlashCommandKind.SEND -> deliverSlashText(gen, sessionId, command.message)
        }
    }

    private suspend fun applyAgentAndDeliver(gen: Long, sessionId: String, command: ParsedSlashCommand) {
        val result = safeCall { gateway.setAgent(sessionId, command.agent) }
        if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return
        val updated = result.getOrNull()
        if (updated == null) {
            val message = result.exceptionOrNull()?.message ?: "Update agent failed"
            dispatch(ChatAction.ErrorBanner(message, sessionId))
            return
        }
        dispatch(ChatAction.SessionUpdated(updated))
        if (command.message.isBlank()) {
            dispatch(ChatAction.DraftChanged(""))
        } else {
            deliverMessage(gen, sessionId, command.message, emptyList())
        }
    }

    private suspend fun deliverSlashText(gen: Long, sessionId: String, message: String) {
        if (message.isNotBlank()) {
            deliverMessage(gen, sessionId, message, emptyList())
        } else {
            dispatch(ChatAction.DraftChanged(""))
        }
    }

    private suspend fun deliverMessage(
        gen: Long,
        sessionId: String,
        text: String,
        attachments: List<ChatAttachment>,
    ) {
        val current = currentState()
        if (!isCurrent(gen) || current.selectedSessionId != sessionId) return
        val thread = current.thread ?: return
        if (current.hasPendingWorktree(sessionId) && thread.messages.isEmpty()) {
            dispatch(ChatAction.SetPendingWorktree(sessionId, false))
            if (!ensureTurnZeroWorktree(gen, sessionId)) return
        }
        dispatch(ChatAction.SendStarted(text))
        val result = if (attachments.isEmpty()) {
            safeCall { gateway.sendStream(sessionId, text) }
        } else {
            val attachmentsJson = ChatAttachments.encodeJson(attachments)
            safeCall { gateway.sendStreamWithAttachments(sessionId, text, attachmentsJson) }
        }
        if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return
        if (result.isSuccess && attachments.isNotEmpty()) {
            dispatch(ChatAction.ClearAttachments(sessionId))
        }
        handleSendResult(gen, sessionId, text, result)
    }

    private suspend fun ensureTurnZeroWorktree(gen: Long, sessionId: String): Boolean {
        val context = resolveContext(sessionId) ?: return true
        if (context.boardId.isEmpty()) return true
        val result = safeCall { gateway.createWorktree(context.boardId, sessionId, "") }
        if (!isCurrent(gen)) return false
        return result.fold(
            onSuccess = { info ->
                if (info != null) applyWorktreeInfo(sessionId, info)
                true
            },
            onFailure = {
                dispatch(ChatAction.ErrorBanner(it.message ?: "Worktree creation failed", sessionId))
                false
            },
        )
    }

    private fun handleSendResult(gen: Long, sessionId: String, text: String, result: Result<Unit>) {
        val error = result.exceptionOrNull()
        when {
            error == null -> {
                dispatch(ChatAction.SendConfirmed)
                refreshThread(gen, sessionId)
            }

            isBusyError(error) -> dispatch(ChatAction.SendRejectedBusy(text))
            else -> {
                dispatch(ChatAction.SendUncertain(text, error.message ?: "Send failed"))
                refreshThread(gen, sessionId)
            }
        }
    }

    // ---- state helpers ----

    private fun dismissBusyPrompt(sessionId: String, text: String) {
        val thread = currentState().thread ?: return
        if (thread.session.id != sessionId) return
        val send = thread.sendState
        if (send is SendState.BusyPromptQueue && send.submittedText == text) {
            dispatch(ChatAction.DismissSendState)
        }
    }

    private fun clearDraftIfMatches(sessionId: String, text: String) {
        val thread = currentState().thread ?: return
        if (thread.session.id == sessionId && thread.draft.trim() == text) {
            dispatch(ChatAction.DraftChanged(""))
        }
    }

    private fun resolveContext(sessionId: String? = currentState().selectedSessionId): ComposerContext? {
        val id = sessionId ?: return null
        val snapshot = currentState()
        val session = snapshot.thread?.takeIf { it.session.id == id }?.session
            ?: findSession(snapshot, id)
            ?: return null
        val group = snapshot.projects.firstOrNull { item -> item.sessions.any { it.id == id } }
            ?: snapshot.projects.firstOrNull { item ->
                session.boardId.isNotEmpty() && item.boardId == session.boardId
            }
        val boardId = session.boardId.ifEmpty { group?.boardId.orEmpty() }
        return ComposerContext(id, boardId, group?.project?.repoPath.orEmpty())
    }

    private fun findSession(snapshot: ChatWorkspaceState, sessionId: String): ACPSession? =
        snapshot.projects.asSequence().flatMap { it.sessions.asSequence() }.firstOrNull { it.id == sessionId }

    private fun applyWorktreeInfo(sessionId: String, info: ThreadWorktreeInfo) {
        if (info.path.isEmpty() && info.branch.isEmpty()) return
        val snapshot = currentState()
        val session = findSession(snapshot, sessionId)
            ?: snapshot.thread?.session?.takeIf { it.id == sessionId }
            ?: return
        dispatch(
            ChatAction.SessionUpdated(
                session.copy(
                    worktreePath = info.path,
                    worktreeBranch = info.branch,
                    baseBranch = info.baseBranch,
                ),
            ),
        )
    }

    private fun withSelectedSession(block: (Long, String) -> Unit) {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        val sessionId = currentState().selectedSessionId ?: return
        block(gen, sessionId)
    }

    private fun runSelected(name: String, call: suspend (String) -> Unit) {
        withSelectedSession { gen, sessionId ->
            scope.launch {
                if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return@launch
                val result = safeCall { call(sessionId) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { refreshThread(gen, sessionId) },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "$name failed", sessionId)) },
                )
            }
        }
    }

    private fun currentGeneration(): Long = currentState().connectionGeneration

    private data class ComposerContext(val sessionId: String, val boardId: String, val repoPath: String)
}
