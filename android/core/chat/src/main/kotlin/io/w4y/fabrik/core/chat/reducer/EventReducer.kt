package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatErrorEvent
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.CanvasChatPromptForwardedEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.FabrikEvent

/** Reducer for server broadcast events: patches, done, error, queue and history changes. */
internal object EventReducer {
    private const val OPTIMISTIC_MESSAGE_PREFIX = "local-"

    fun reduce(state: ChatWorkspaceState, event: FabrikEvent): ChatWorkspaceState = when (event) {
        is FabrikEvent.ChatPatch -> onChatPatch(state, event.payload)
        is FabrikEvent.ChatDone -> onChatDone(state, event.payload)
        is FabrikEvent.ChatError -> onChatError(state, event.payload)
        is FabrikEvent.ChatQueue -> onChatQueue(state, event.payload)
        is FabrikEvent.ChatHistoryChanged -> onHistoryChanged(state, event.payload.sessionId)
        is FabrikEvent.ChatPromptForwarded -> onPromptForwarded(state, event.payload)
        is FabrikEvent.ChatSessionCreated, is FabrikEvent.ChatArtifactsChanged, is FabrikEvent.Unknown -> state
    }

    private fun onChatPatch(state: ChatWorkspaceState, payload: CanvasChatPatchEvent): ChatWorkspaceState {
        val thread = state.thread
        if (thread == null || !TurnReconciler.isSelected(state, thread, payload.sessionId)) {
            if (payload.sessionId.isEmpty()) return state
            return state.copy(activeSessionIds = state.activeSessionIds + payload.sessionId)
        }
        val guard = thread.turnGuard
        val liveTurn = thread.liveTurn
        val effectiveTurnId = payload.turnId.ifEmpty { liveTurn?.turnId.orEmpty() }
        val sameTurnLive = if (liveTurn != null && liveTurn.turnId == effectiveTurnId) liveTurn else null
        val accepted = guard.accepts(payload.turnId, payload.index) &&
            (sameTurnLive == null || payload.index > sameTurnLive.lastIndex)
        if (!accepted) return state
        val base = if (sameTurnLive != null) {
            FoldResult(sameTurnLive, thread.pendingPermissions, thread.pendingQuestions)
        } else {
            FoldResult(
                liveTurn = LiveTurnState(
                    turnId = effectiveTurnId,
                    lastIndex = payload.index,
                    hasPendingRefresh = true,
                ),
                permissions = forwardedPendingPermissions(thread),
                questions = emptyList(),
            )
        }
        val folded = PatchFolder.fold(base, payload.event)
        val latestTodos = if (payload.event.kind == "todos") folded.liveTurn.todos else thread.latestTodos
        val updatedThread = thread.copy(
            liveTurn = folded.liveTurn.copy(lastIndex = payload.index),
            pendingPermissions = folded.permissions,
            pendingQuestions = folded.questions,
            latestTodos = latestTodos,
            turnGuard = guard.record(payload.turnId, payload.index),
        )
        return state.copy(
            thread = updatedThread,
            activeSessionIds = state.activeSessionIds + payload.sessionId,
        )
    }

    private fun onChatDone(state: ChatWorkspaceState, payload: CanvasChatDoneEvent): ChatWorkspaceState {
        val thread = state.thread
        if (thread == null || !TurnReconciler.isSelected(state, thread, payload.sessionId)) {
            return state.copy(activeSessionIds = state.activeSessionIds - payload.sessionId)
        }
        return finishTurn(state, thread, payload.turnId, inlineError = null)
    }

    private fun onChatError(state: ChatWorkspaceState, payload: CanvasChatErrorEvent): ChatWorkspaceState {
        if (payload.rejected) return onRejectedError(state, payload)
        val thread = state.thread
        if (thread == null || !TurnReconciler.isSelected(state, thread, payload.sessionId)) {
            return state.copy(activeSessionIds = state.activeSessionIds - payload.sessionId)
        }
        return finishTurn(state, thread, payload.turnId, inlineError = payload.error.ifEmpty { "Turn failed" })
    }

    private fun onRejectedError(state: ChatWorkspaceState, payload: CanvasChatErrorEvent): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, payload.sessionId)) return state
        val submitted = submittedTextOf(thread.sendState)
            ?: return state.copy(thread = thread.copy(errorBanner = payload.error.ifEmpty { thread.errorBanner }))
        val sessionId = state.selectedSessionId ?: thread.session.id
        val restoredDraft = thread.draft.ifEmpty { submitted }
        val updated = thread.copy(
            sendState = SendState.BusyPromptQueue(submitted),
            draft = restoredDraft,
            messages = thread.messages.filterNot { it.id.startsWith(OPTIMISTIC_MESSAGE_PREFIX) },
        )
        val drafts = if (restoredDraft.isEmpty()) {
            state.draftsBySession
        } else {
            state.draftsBySession + (sessionId to restoredDraft)
        }
        return state.copy(thread = updated, draftsBySession = drafts)
    }

    private fun submittedTextOf(sendState: SendState): String? = when (sendState) {
        is SendState.Sending -> sendState.submittedText
        is SendState.BusyPromptQueue -> sendState.submittedText
        is SendState.DeliveryUnknown -> sendState.submittedText
        SendState.Idle -> null
    }

    private fun clearSending(sendState: SendState): SendState =
        if (sendState is SendState.Sending) SendState.Idle else sendState

    private fun finishTurn(
        state: ChatWorkspaceState,
        thread: ThreadState,
        turnId: String,
        inlineError: String?,
    ): ChatWorkspaceState {
        val live = thread.liveTurn
        val targetsLive = live != null && (turnId.isEmpty() || live.turnId == turnId)
        val endsCurrent = targetsLive || live == null
        val newGuard = if (turnId.isEmpty()) {
            thread.turnGuard.finish(live?.turnId.orEmpty())
        } else {
            thread.turnGuard.finish(turnId)
        }
        val newLive = if (targetsLive) {
            live?.copy(
                isDone = true,
                hasPendingRefresh = false,
                inlineError = inlineError?.ifEmpty { null } ?: live.inlineError,
            )
        } else {
            live
        }
        val updated = thread.copy(
            liveTurn = newLive,
            sendState = if (endsCurrent) clearSending(thread.sendState) else thread.sendState,
            pendingPermissions = if (endsCurrent) {
                forwardedPendingPermissions(thread)
            } else {
                thread.pendingPermissions
            },
            pendingQuestions = if (endsCurrent) emptyList() else thread.pendingQuestions,
            errorBanner = if (live == null && inlineError != null) inlineError else thread.errorBanner,
            turnGuard = newGuard,
        )
        val stillActive = newLive != null && !newLive.isDone
        val activeIds = if (stillActive) {
            state.activeSessionIds + thread.session.id
        } else {
            state.activeSessionIds - thread.session.id
        }
        return state.copy(thread = updated, activeSessionIds = activeIds)
    }

    private fun onChatQueue(state: ChatWorkspaceState, payload: CanvasChatQueueEvent): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, payload.sessionId)) return state
        return state.copy(
            thread = thread.copy(queue = payload.items, queuePaused = payload.paused, canSteer = payload.canSteer),
        )
    }

    private fun onHistoryChanged(state: ChatWorkspaceState, sessionId: String): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, sessionId)) return state
        val live = thread.liveTurn
        return state.copy(
            thread = thread.copy(
                liveTurn = null,
                pendingPermissions = forwardedPendingPermissions(thread),
                pendingQuestions = emptyList(),
                turnGuard = thread.turnGuard.finish(live?.turnId.orEmpty()),
            ),
        )
    }

    private fun onPromptForwarded(
        state: ChatWorkspaceState,
        payload: CanvasChatPromptForwardedEvent,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (!TurnReconciler.isSelected(state, thread, payload.sessionId)) return state
        if (payload.kind.isNotEmpty() && payload.kind != "permission") return state
        val request = payload.permission
        val requestId = payload.requestId.ifEmpty { request?.id.orEmpty() }
        if (requestId.isEmpty()) return state
        if (payload.resolved) {
            return state.copy(
                thread = thread.copy(
                    pendingPermissions = thread.pendingPermissions.filterNot { it.id == requestId },
                    forwardedPermissionIds = thread.forwardedPermissionIds - requestId,
                ),
            )
        }
        if (request == null) return state
        val normalized = request.copy(id = requestId)
        return state.copy(
            thread = thread.copy(
                pendingPermissions = thread.pendingPermissions.filterNot { it.id == requestId } + normalized,
                forwardedPermissionIds = thread.forwardedPermissionIds + requestId,
            ),
        )
    }

    private fun forwardedPendingPermissions(thread: ThreadState) =
        thread.pendingPermissions.filter { it.id in thread.forwardedPermissionIds }
}
