package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState

/** Reducer for staged attachments, queued-message editing and the turn-0 worktree toggle. */
internal object ComposerReducer {
    fun reduce(state: ChatWorkspaceState, action: ChatAction): ChatWorkspaceState = when (action) {
        is ChatAction.AddAttachment -> addAttachment(state, action)
        is ChatAction.RemoveAttachment -> removeAttachment(state, action)
        is ChatAction.ClearAttachments ->
            state.copy(attachmentsBySession = state.attachmentsBySession - action.sessionId)
        is ChatAction.StartEditingQueued -> startEditingQueued(state, action)
        is ChatAction.CancelEditingQueued -> restoreStashedDraft(state, action.sessionId)
        is ChatAction.FinishEditingQueued -> restoreStashedDraft(state, action.sessionId)
        is ChatAction.SetPendingWorktree -> setPendingWorktree(state, action)
        else -> state
    }

    private fun addAttachment(
        state: ChatWorkspaceState,
        action: ChatAction.AddAttachment,
    ): ChatWorkspaceState {
        val sessionId = action.sessionId
        val existing = state.attachmentsBySession[sessionId].orEmpty()
        val updated = existing.filterNot { it.id == action.attachment.id } + action.attachment
        return state.copy(attachmentsBySession = state.attachmentsBySession + (sessionId to updated))
    }

    private fun removeAttachment(
        state: ChatWorkspaceState,
        action: ChatAction.RemoveAttachment,
    ): ChatWorkspaceState {
        val sessionId = action.sessionId
        val remaining = state.attachmentsBySession[sessionId].orEmpty().filterNot { it.id == action.attachmentId }
        val updated = if (remaining.isEmpty()) {
            state.attachmentsBySession - sessionId
        } else {
            state.attachmentsBySession + (sessionId to remaining)
        }
        return state.copy(attachmentsBySession = updated)
    }

    private fun startEditingQueued(
        state: ChatWorkspaceState,
        action: ChatAction.StartEditingQueued,
    ): ChatWorkspaceState {
        val sessionId = action.sessionId
        val thread = state.thread?.takeIf { state.selectedSessionId == sessionId }
        val currentDraft = thread?.draft ?: state.draftsBySession[sessionId].orEmpty()
        val body = action.item.body
        return state.copy(
            thread = thread?.copy(draft = body) ?: state.thread,
            draftsBySession = state.draftsBySession + (sessionId to body),
            editingQueuedBySession = state.editingQueuedBySession + (sessionId to action.item),
            stashedDraftBySession = state.stashedDraftBySession + (sessionId to currentDraft),
        )
    }

    private fun restoreStashedDraft(state: ChatWorkspaceState, sessionId: String): ChatWorkspaceState {
        if (sessionId !in state.editingQueuedBySession) return state
        val restored = state.stashedDraftBySession[sessionId].orEmpty()
        val thread = state.thread?.takeIf { state.selectedSessionId == sessionId }
        return state.copy(
            thread = thread?.copy(draft = restored) ?: state.thread,
            draftsBySession = state.draftsBySession + (sessionId to restored),
            editingQueuedBySession = state.editingQueuedBySession - sessionId,
            stashedDraftBySession = state.stashedDraftBySession - sessionId,
        )
    }

    private fun setPendingWorktree(
        state: ChatWorkspaceState,
        action: ChatAction.SetPendingWorktree,
    ): ChatWorkspaceState {
        val pending = if (action.enabled) {
            state.pendingWorktreeBySession + action.sessionId
        } else {
            state.pendingWorktreeBySession - action.sessionId
        }
        return state.copy(pendingWorktreeBySession = pending)
    }
}
