package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState

/** Pure, deterministic reducer for the chat workspace state. */
object ChatReducer {
    /** Applies [action] to [state] and returns the next state without side effects. */
    fun reduce(state: ChatWorkspaceState, action: ChatAction): ChatWorkspaceState = when {
        action is ChatAction.EventReceived -> EventReducer.reduce(state, action.event)
        isWorkspaceAction(action) -> WorkspaceReducer.reduce(state, action)
        isSendAction(action) -> SendReducer.reduce(state, action)
        isComposerAction(action) -> ComposerReducer.reduce(state, action)
        else -> ThreadReducer.reduce(state, action)
    }

    private fun isWorkspaceAction(action: ChatAction): Boolean =
        action is ChatAction.SwitchEnvironment ||
            action is ChatAction.ConnectionChanged ||
            action is ChatAction.PermissionsLoaded ||
            action is ChatAction.WorkspaceLoaded ||
            action is ChatAction.ProjectSessionsLoaded ||
            action is ChatAction.ToggleProjectExpanded ||
            action is ChatAction.ProvidersLoaded ||
            action is ChatAction.ModelsLoaded ||
            action is ChatAction.SessionUpdated ||
            action is ChatAction.SessionRemoved ||
            action is ChatAction.ErrorBanner ||
            action is ChatAction.DismissError

    private fun isSendAction(action: ChatAction): Boolean =
        action is ChatAction.SendStarted ||
            action is ChatAction.SendConfirmed ||
            action is ChatAction.SendRejectedBusy ||
            action is ChatAction.SendUncertain ||
            action is ChatAction.DismissSendState

    private fun isComposerAction(action: ChatAction): Boolean =
        action is ChatAction.AddAttachment ||
            action is ChatAction.RemoveAttachment ||
            action is ChatAction.ClearAttachments ||
            action is ChatAction.StartEditingQueued ||
            action is ChatAction.CancelEditingQueued ||
            action is ChatAction.FinishEditingQueued ||
            action is ChatAction.SetPendingWorktree
}
