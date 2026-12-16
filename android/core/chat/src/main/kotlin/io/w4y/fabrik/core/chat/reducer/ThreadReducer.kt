package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.HISTORY_PAGE_SIZE
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.protocol.ACPSession

/** Reducer for selecting threads, loading snapshots and editing drafts/pending prompts. */
internal object ThreadReducer {
    fun reduce(state: ChatWorkspaceState, action: ChatAction): ChatWorkspaceState = when (action) {
        is ChatAction.SelectSession -> selectSession(state, action)
        is ChatAction.ThreadSnapshotsLoaded -> threadSnapshotsLoaded(state, action)
        is ChatAction.HistoryRefreshed -> historyRefreshed(state, action)
        is ChatAction.ArtifactsLoaded -> artifactsLoaded(state, action)
        is ChatAction.DraftChanged -> draftChanged(state, action)
        is ChatAction.PermissionAnswered -> permissionAnswered(state, action)
        is ChatAction.QuestionAnswered -> questionAnswered(state, action)
        else -> state
    }

    private fun selectSession(state: ChatWorkspaceState, action: ChatAction.SelectSession): ChatWorkspaceState {
        val targetId = action.sessionId
        if (targetId == state.selectedSessionId) return state
        val drafts = saveCurrentDraft(state)
        if (targetId == null) {
            return state.copy(selectedSessionId = null, thread = null, draftsBySession = drafts)
        }
        val session = TurnReconciler.findSession(state.projects, targetId)
            ?: action.session
            ?: ACPSession(id = targetId)
        val thread = ThreadState(
            session = session,
            draft = drafts[targetId].orEmpty(),
            isLoadingHistory = true,
            historyLimit = HISTORY_PAGE_SIZE,
            canLoadMore = false,
        )
        return state.copy(selectedSessionId = targetId, thread = thread, draftsBySession = drafts)
    }

    private fun saveCurrentDraft(state: ChatWorkspaceState): Map<String, String> {
        val thread = state.thread ?: return state.draftsBySession
        val sessionId = state.selectedSessionId ?: thread.session.id
        return state.draftsBySession + (sessionId to thread.draft)
    }

    private fun draftChanged(state: ChatWorkspaceState, action: ChatAction.DraftChanged): ChatWorkspaceState {
        val thread = state.thread ?: return state
        val sessionId = state.selectedSessionId ?: thread.session.id
        return state.copy(
            thread = thread.copy(draft = action.text),
            draftsBySession = state.draftsBySession + (sessionId to action.text),
        )
    }

    private fun threadSnapshotsLoaded(
        state: ChatWorkspaceState,
        action: ChatAction.ThreadSnapshotsLoaded,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, action.sessionId)) return state
        val withSession = if (action.session != null) thread.copy(session = action.session) else thread
        val reconciled = TurnReconciler.reconcileSnapshot(
            thread = withSession,
            messages = action.messages,
            activeTurn = action.activeTurn,
            queue = action.queue,
            artifacts = action.artifacts,
            limit = action.historyLimit,
            reconcileTurn = true,
        )
        return state.copy(thread = reconciled)
    }

    private fun historyRefreshed(
        state: ChatWorkspaceState,
        action: ChatAction.HistoryRefreshed,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, action.sessionId)) return state
        val reconciled = TurnReconciler.reconcileSnapshot(
            thread = thread,
            messages = action.messages,
            activeTurn = action.activeTurn,
            queue = action.queue,
            artifacts = action.artifacts,
            limit = action.historyLimit,
            reconcileTurn = action.reconcileTurn,
        )
        return state.copy(thread = reconciled)
    }

    private fun artifactsLoaded(
        state: ChatWorkspaceState,
        action: ChatAction.ArtifactsLoaded,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, action.sessionId)) return state
        return state.copy(thread = thread.copy(artifacts = action.artifacts))
    }

    private fun permissionAnswered(
        state: ChatWorkspaceState,
        action: ChatAction.PermissionAnswered,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        return state.copy(
            thread = thread.copy(
                pendingPermissions = thread.pendingPermissions.filterNot { it.id == action.requestId },
            ),
        )
    }

    private fun questionAnswered(
        state: ChatWorkspaceState,
        action: ChatAction.QuestionAnswered,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        return state.copy(
            thread = thread.copy(pendingQuestions = thread.pendingQuestions.filterNot { it.id == action.formId }),
        )
    }
}
