package io.w4y.fabrik.feature.chat.bridge

import io.w4y.fabrik.core.chat.controller.ChatBusyException
import io.w4y.fabrik.core.chat.controller.ChatGateway
import io.w4y.fabrik.core.chat.controller.isBusyError
import io.w4y.fabrik.core.network.rpc.FabrikChatApi
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.RpcException
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasBoard
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import io.w4y.fabrik.core.protocol.RootRepoDiscovery
import io.w4y.fabrik.core.protocol.ThreadWorktreeInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

/**
 * [ChatGateway] implementation backed by a [FabrikRemoteSession] and its typed [FabrikChatApi].
 *
 * Connectivity and permissions are derived from the session's [ConnectionState], resync hints are
 * flattened to [Unit], and server refusals carrying the `turn_in_flight` marker are translated to
 * [ChatBusyException] so [io.w4y.fabrik.core.chat.controller.ChatController] routes them to the
 * queue prompt instead of treating them as uncertain deliveries.
 */
class RemoteChatGateway(
    private val session: FabrikRemoteSession,
    private val api: FabrikChatApi = FabrikChatApi(session),
) : ChatGateway {
    override val events: Flow<FabrikEvent> = session.events

    override val resyncSignals: Flow<Unit> = session.resyncSignals.map { }

    override val connectionState: Flow<Boolean> = session.connectionState
        .map { it is ConnectionState.Connected }
        .distinctUntilChanged()

    override val permissions: Flow<PermissionsView?> = session.connectionState
        .map { (it as? ConnectionState.Connected)?.permissions }
        .distinctUntilChanged()

    override suspend fun listProjects(): List<CanvasProject> = api.listProjects()

    override suspend fun listProjectFiles(
        boardId: String,
        repoPath: String,
        query: String,
        limit: Int,
    ): List<CanvasProjectFile> = api.listProjectFiles(boardId, repoPath, query, limit)

    override suspend fun listRecentRepos(): List<RecentRepo> = api.listRecentRepos()

    override suspend fun listRootRepos(): List<RecentRepo> = api.discoverRootRepos()

    override suspend fun listRootRepoDiscovery(): RootRepoDiscovery =
        api.discoverRootReposWithContainers()

    override suspend fun listProjectSessions(repoPath: String): List<ACPSession> =
        api.listProjectSessions(repoPath)

    override suspend fun listActiveSessions(): List<ActiveChatSession> = api.listActiveSessions()

    override suspend fun acpDiscovery(): List<ProviderDiscovery> = api.acpDiscovery()

    override suspend fun listModels(provider: String): List<ProviderModel> = api.listModels(provider)

    override suspend fun history(sessionId: String, limit: Int): List<ChatMessage> =
        api.history(sessionId, limit)

    override suspend fun activeTurn(sessionId: String): ActiveChatTurn? {
        val turn = api.activeTurn(sessionId)
        return turn.takeIf { it.active || it.turnId.isNotEmpty() }
    }

    override suspend fun listQueue(sessionId: String): CanvasChatQueueEvent = api.listQueue(sessionId)

    override suspend fun ensureProjectBoard(repoPath: String): CanvasBoard =
        api.ensureProjectBoard(repoPath)

    override suspend fun startWithOptions(
        boardId: String,
        provider: String,
        model: String,
        scopeJson: String,
        agent: String,
        thinkingLevel: String,
        accessMode: String,
    ): ACPSession = api.startSession(
        boardId = boardId,
        provider = provider,
        model = model,
        scopeJson = scopeJson.ifBlank { DEFAULT_SCOPE_JSON },
        agent = agent,
        thinkingLevel = thinkingLevel,
        accessMode = accessMode,
    )

    override suspend fun sendStream(sessionId: String, message: String) {
        translateBusy { api.sendStream(sessionId, message) }
    }

    override suspend fun sendStreamWithAttachments(sessionId: String, message: String, attachmentsJson: String) {
        translateBusy { api.sendStreamWithAttachments(sessionId, message, attachmentsJson) }
    }

    override suspend fun enqueue(sessionId: String, message: String, attachmentsJson: String) {
        translateBusy { api.enqueue(sessionId, message, attachmentsJson.ifBlank { DEFAULT_ATTACHMENTS_JSON }) }
    }

    override suspend fun steerDirect(sessionId: String, message: String, attachmentsJson: String) {
        translateBusy { api.steerDirect(sessionId, message, attachmentsJson.ifBlank { DEFAULT_ATTACHMENTS_JSON }) }
    }

    override suspend fun removeQueued(sessionId: String, queueId: String) {
        api.removeQueued(sessionId, queueId)
    }

    override suspend fun editQueued(sessionId: String, queueId: String, body: String): ChatQueueItem =
        api.editQueued(sessionId, queueId, body)

    override suspend fun reorderQueued(sessionId: String, queueId: String, beforeQueueId: String) {
        api.reorderQueued(sessionId, queueId, beforeQueueId)
    }

    override suspend fun steerQueued(sessionId: String, queueId: String) {
        api.steerQueued(sessionId, queueId)
    }

    override suspend fun resumeQueue(sessionId: String) {
        api.resumeQueue(sessionId)
    }

    override suspend fun interrupt(sessionId: String) {
        api.interrupt(sessionId)
    }

    override suspend fun cancel(sessionId: String) {
        api.cancel(sessionId)
    }

    override suspend fun replyPermission(sessionId: String, requestId: String, decision: String, message: String) {
        api.replyPermission(sessionId, requestId, decision, message)
    }

    override suspend fun replyQuestion(sessionId: String, formId: String, answerJson: String) {
        api.replyQuestion(sessionId, formId, answerJson)
    }

    override suspend fun rejectQuestion(sessionId: String, formId: String) {
        api.rejectQuestion(sessionId, formId)
    }

    override suspend fun listForwardedPrompts(boardId: String, sessionId: String): List<ForwardedPromptDto> =
        api.listForwardedPrompts(boardId, sessionId)

    override suspend fun replyForwardedPermission(
        boardId: String,
        sessionId: String,
        requestId: String,
        outcome: String,
    ) {
        api.replyForwardedPermission(boardId, sessionId, requestId, outcome)
    }

    override suspend fun setProvider(sessionId: String, provider: String, model: String): ACPSession =
        api.setProvider(sessionId, provider, model)

    override suspend fun setThinking(sessionId: String, thinkingLevel: String): ACPSession =
        api.setThinking(sessionId, thinkingLevel)

    override suspend fun setAgent(sessionId: String, agent: String): ACPSession =
        api.setAgent(sessionId, agent)

    override suspend fun setAccessMode(sessionId: String, accessMode: String): ACPSession =
        api.setAccessMode(sessionId, accessMode)

    override suspend fun rename(sessionId: String, title: String): ACPSession =
        api.renameSession(sessionId, title)

    override suspend fun archive(sessionId: String, archived: Boolean): ACPSession =
        api.archiveSession(sessionId, archived)

    override suspend fun close(sessionId: String): ACPSession = api.closeSession(sessionId)

    override suspend fun fork(sessionId: String, messageId: String): ACPSession =
        api.forkSession(sessionId, messageId)

    override suspend fun compact(sessionId: String): ACPSession = api.compactSession(sessionId)

    override suspend fun compactWithInstructions(sessionId: String, instructions: String): ACPSession =
        api.compactWithInstructions(sessionId, instructions)

    override suspend fun createWorktree(boardId: String, sessionId: String, slug: String): ThreadWorktreeInfo =
        api.createWorktree(boardId, sessionId, slug)

    override suspend fun getSessionTools(sessionId: String, repoPath: String): ChatSessionToolsState =
        api.getSessionTools(sessionId, repoPath)

    override suspend fun readHtmlRender(sessionId: String, renderId: String): CanvasChatHTMLRender =
        api.readHtmlRender(sessionId, renderId)

    override suspend fun listArtifacts(sessionId: String): List<CanvasChatArtifact> =
        api.listArtifacts(sessionId)

    override suspend fun readArtifact(sessionId: String, artifactId: String): RepoFileContent =
        api.readArtifact(sessionId, artifactId)

    override suspend fun readArtifactBinary(sessionId: String, artifactId: String): RepoBinaryContent =
        api.readArtifactBinary(sessionId, artifactId)

    private suspend fun <T> translateBusy(block: suspend () -> T): T = try {
        block()
    } catch (e: RpcException) {
        if (isBusyError(e)) {
            val busy = ChatBusyException(e.message)
            busy.initCause(e)
            throw busy
        }
        throw e
    }

    private companion object {
        const val DEFAULT_SCOPE_JSON = "{}"
        const val DEFAULT_ATTACHMENTS_JSON = "[]"
    }
}
