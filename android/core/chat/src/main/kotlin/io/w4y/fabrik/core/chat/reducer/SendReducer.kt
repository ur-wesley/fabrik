package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.protocol.ChatMessage

/** Reducer for the composer send lifecycle. */
internal object SendReducer {
    private const val OPTIMISTIC_MESSAGE_PREFIX = "local-"

    fun reduce(state: ChatWorkspaceState, action: ChatAction): ChatWorkspaceState = when (action) {
        is ChatAction.SendStarted -> sendStarted(state, action)
        is ChatAction.SendConfirmed -> sendConfirmed(state)
        is ChatAction.SendRejectedBusy -> sendRejectedBusy(state, action)
        is ChatAction.SendUncertain -> sendUncertain(state, action)
        is ChatAction.DismissSendState -> dismissSendState(state)
        else -> state
    }

    private fun sendStarted(state: ChatWorkspaceState, action: ChatAction.SendStarted): ChatWorkspaceState {
        val thread = state.thread ?: return state
        val sessionId = state.selectedSessionId ?: thread.session.id
        val optimistic = ChatMessage(
            id = optimisticMessageId(thread),
            sessionId = sessionId,
            role = "user",
            body = action.submittedText,
            createdAt = "",
        )
        val updated = thread.copy(
            draft = "",
            sendState = SendState.Sending(action.submittedText),
            messages = thread.messages + optimistic,
        )
        return state.copy(thread = updated, draftsBySession = state.draftsBySession - sessionId)
    }

    private fun optimisticMessageId(thread: ThreadState): String {
        var index = thread.messages.size
        while (thread.messages.any { it.id == "$OPTIMISTIC_MESSAGE_PREFIX$index" }) index += 1
        return "$OPTIMISTIC_MESSAGE_PREFIX$index"
    }

    private fun sendConfirmed(state: ChatWorkspaceState): ChatWorkspaceState {
        val thread = state.thread ?: return state
        if (thread.sendState !is SendState.Sending) return state
        return state.copy(thread = thread.copy(sendState = SendState.Idle))
    }

    private fun sendRejectedBusy(
        state: ChatWorkspaceState,
        action: ChatAction.SendRejectedBusy,
    ): ChatWorkspaceState {
        val thread = state.thread ?: return state
        return moveToBusyPromptQueue(state, thread, action.submittedText)
    }

    private fun moveToBusyPromptQueue(
        state: ChatWorkspaceState,
        thread: ThreadState,
        submittedText: String,
    ): ChatWorkspaceState {
        val sessionId = state.selectedSessionId ?: thread.session.id
        val restoredDraft = thread.draft.ifEmpty { submittedText }
        val updated = thread.copy(
            sendState = SendState.BusyPromptQueue(submittedText),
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

    private fun sendUncertain(state: ChatWorkspaceState, action: ChatAction.SendUncertain): ChatWorkspaceState {
        val thread = state.thread ?: return state
        return state.copy(
            thread = thread.copy(sendState = SendState.DeliveryUnknown(action.submittedText, action.error)),
        )
    }

    private fun dismissSendState(state: ChatWorkspaceState): ChatWorkspaceState {
        val thread = state.thread ?: return state
        val send = thread.sendState
        if (send is SendState.Sending || send is SendState.Idle) return state
        return state.copy(thread = thread.copy(sendState = SendState.Idle))
    }
}
