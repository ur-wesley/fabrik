package io.w4y.fabrik.android.ui

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions

/**
 * Maps every [ChatWorkspaceActions] callback to the matching [ChatController] call.
 *
 * Session-targeted rename/archive/delete pass the target session id straight through, so acting on
 * a non-selected thread never switches the active selection or races a snapshot load.
 */
fun buildChatWorkspaceActions(
    controller: ChatController,
    favoriteModelKeys: Set<String> = emptySet(),
    onToggleFavoriteModel: (String) -> Unit = {},
): ChatWorkspaceActions = ChatWorkspaceActions(
    onOpenHome = { controller.selectSession(null) },
    onSelectSession = { sessionId -> controller.selectSession(sessionId) },
    onToggleProject = controller::toggleProjectExpanded,
    onLoadOlder = controller::loadOlderHistory,
    onRefresh = controller::refreshWorkspace,
    onDraftChange = controller::updateDraft,
    onSend = controller::sendMessage,
    onQueue = controller::queueMessage,
    onSteer = controller::steerMessage,
    onResend = { text ->
        controller.updateDraft(text)
        controller.dismissSendState()
        controller.sendMessage()
    },
    onStop = controller::interrupt,
    onDismissSendState = controller::dismissSendState,
    onRemoveQueued = controller::removeQueued,
    onResumeQueue = controller::resumeQueue,
    onReplyPermission = { requestId, decision, message ->
        controller.replyPermission(requestId, decision, message)
    },
    onReplyQuestion = { formId, answerJson -> controller.replyQuestion(formId, answerJson) },
    onRejectQuestion = controller::rejectQuestion,
    onSetProvider = { provider, model -> controller.setProvider(provider, model) },
    onLoadModels = controller::loadModels,
    onSetThinking = controller::setThinking,
    onSetAgent = controller::setAgent,
    onSetAccessMode = controller::setAccessMode,
    onSetPendingWorktree = controller::setPendingWorktree,
    onCompactWithInstructions = controller::compactWithInstructions,
    onAddAttachment = controller::addAttachment,
    onRemoveAttachment = controller::removeAttachment,
    onStartEditingQueued = controller::startEditingQueued,
    onCancelEditingQueued = controller::cancelEditingQueued,
    onReorderQueued = { queueId, beforeQueueId -> controller.reorderQueued(queueId, beforeQueueId) },
    onSteerQueued = controller::steerQueued,
    onListProjectFiles = { query -> controller.listProjectFiles(query) },
    onGetSessionTools = { controller.getSessionTools() },
    favoriteModelKeys = favoriteModelKeys,
    onToggleFavoriteModel = onToggleFavoriteModel,
    onRenameSession = { sessionId, title -> controller.renameSession(title, sessionId) },
    onArchiveSession = { sessionId, archived -> controller.archiveSession(archived, sessionId) },
    onDeleteSession = { sessionId -> controller.deleteSession(sessionId) },
    onForkSession = controller::forkSession,
    onCompactSession = controller::compactSession,
    onCreateNewChat = { request ->
        controller.createNewChat(
            repoPath = request.repoPath,
            provider = request.provider,
            model = request.model,
            agent = request.agent,
            thinkingLevel = request.thinkingLevel,
            accessMode = request.accessMode,
        )
    },
    onDismissError = controller::dismissError,
    onReadHtmlRender = { sessionId, renderId -> controller.readHtmlRender(sessionId, renderId) },
    onReadArtifact = { sessionId, artifactId -> controller.readArtifact(sessionId, artifactId) },
    onReadArtifactBinary = { sessionId, artifactId -> controller.readArtifactBinary(sessionId, artifactId) },
)
