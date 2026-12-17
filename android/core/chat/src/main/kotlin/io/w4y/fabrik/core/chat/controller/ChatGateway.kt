package io.w4y.fabrik.core.chat.controller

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

/**
 * Transport seam between the deterministic chat state engine and the remote server.
 *
 * The RPC method names mirror `FabrikChatApi` / `RpcMethods.ChatService`, but the types are plain
 * protocol DTOs so `:core:chat` stays pure JVM with no OkHttp or Android dependency.
 */
@Suppress("TooManyFunctions")
interface ChatGateway {
    /** Broadcast events from the server for the bound environment. */
    val events: Flow<FabrikEvent>

    /** Signals that events may have been missed and the client must reload its snapshot. */
    val resyncSignals: Flow<Unit>

    /** Connectivity state of the bound environment's transport. */
    val connectionState: Flow<Boolean>

    /** The paired device's effective permissions for the bound environment. */
    val permissions: Flow<PermissionsView?>

    suspend fun listProjects(): List<CanvasProject>

    /** Repos the desktop GUI lists as projects (`WorkspaceService.GetRecentRepos`). */
    suspend fun listRecentRepos(): List<RecentRepo>

    /**
     * Git repos discovered directly under the server's shared roots
     * (`ServerInfoService.BrowseDirectories`), including projects with no chats yet.
     */
    suspend fun listRootRepos(): List<RecentRepo> = emptyList()

    /**
     * Root repo discovery including the shared roots that only contain discovered child projects.
     * Gateways without container-aware discovery keep the plain [listRootRepos] behavior.
     */
    suspend fun listRootRepoDiscovery(): RootRepoDiscovery =
        RootRepoDiscovery(repos = listRootRepos())

    suspend fun listProjectSessions(repoPath: String): List<ACPSession>

    suspend fun listActiveSessions(): List<ActiveChatSession>

    suspend fun acpDiscovery(): List<ProviderDiscovery>

    suspend fun listModels(provider: String): List<ProviderModel>

    suspend fun history(sessionId: String, limit: Int): List<ChatMessage>

    suspend fun activeTurn(sessionId: String): ActiveChatTurn?

    suspend fun listQueue(sessionId: String): CanvasChatQueueEvent

    suspend fun ensureProjectBoard(repoPath: String): CanvasBoard

    suspend fun startWithOptions(
        boardId: String,
        provider: String,
        model: String,
        scopeJson: String = "",
        agent: String = "",
        thinkingLevel: String = "",
        accessMode: String = "",
    ): ACPSession

    /**
     * Streams one turn for [sessionId]. The call returns after the turn settles; patches, done and error
     * arrive on [events]. A send refused because another turn is in flight throws [ChatBusyException]
     * (or an error whose message contains the server's `turn_in_flight` marker).
     */
    suspend fun sendStream(sessionId: String, message: String)

    suspend fun enqueue(sessionId: String, message: String, attachmentsJson: String = "")

    suspend fun steerDirect(sessionId: String, message: String, attachmentsJson: String = "")

    suspend fun removeQueued(sessionId: String, queueId: String)

    suspend fun resumeQueue(sessionId: String)

    suspend fun interrupt(sessionId: String)

    suspend fun cancel(sessionId: String)

    suspend fun replyPermission(sessionId: String, requestId: String, decision: String, message: String = "")

    suspend fun replyQuestion(sessionId: String, formId: String, answerJson: String)

    suspend fun rejectQuestion(sessionId: String, formId: String)

    /** Pending prompts forwarded into [sessionId]; simple fakes return none. */
    suspend fun listForwardedPrompts(boardId: String, sessionId: String): List<ForwardedPromptDto> = emptyList()

    /** Replies to a forwarded permission prompt with `once`, `always` or `reject`. */
    suspend fun replyForwardedPermission(
        boardId: String,
        sessionId: String,
        requestId: String,
        outcome: String,
    ): Unit = Unit

    suspend fun setProvider(sessionId: String, provider: String, model: String): ACPSession

    suspend fun setThinking(sessionId: String, thinkingLevel: String): ACPSession

    suspend fun setAgent(sessionId: String, agent: String): ACPSession

    suspend fun setAccessMode(sessionId: String, accessMode: String): ACPSession

    suspend fun rename(sessionId: String, title: String): ACPSession

    suspend fun archive(sessionId: String, archived: Boolean): ACPSession

    suspend fun close(sessionId: String): ACPSession

    suspend fun fork(sessionId: String, messageId: String): ACPSession

    suspend fun compact(sessionId: String): ACPSession

    // ---- Inline renderings and artifacts (safe defaults keep simple fakes compiling) ----

    suspend fun readHtmlRender(sessionId: String, renderId: String): CanvasChatHTMLRender? = null

    suspend fun listArtifacts(sessionId: String): List<CanvasChatArtifact> = emptyList()

    suspend fun readArtifact(sessionId: String, artifactId: String): RepoFileContent? = null

    suspend fun readArtifactBinary(sessionId: String, artifactId: String): RepoBinaryContent? = null

    // ---- Composer attachments, queue editing, project files, tools and worktrees ----

    /**
     * Streams one turn with attachments encoded as a JSON array. Gateways that do not support
     * attachments fall back to plain [sendStream] so the message text still reaches the backend.
     */
    suspend fun sendStreamWithAttachments(sessionId: String, message: String, attachmentsJson: String) {
        sendStream(sessionId, message)
    }

    suspend fun listProjectFiles(
        boardId: String,
        repoPath: String,
        query: String = "",
        limit: Int = 24,
    ): List<CanvasProjectFile> = emptyList()

    suspend fun getSessionTools(sessionId: String, repoPath: String): ChatSessionToolsState? = null

    suspend fun editQueued(sessionId: String, queueId: String, body: String): ChatQueueItem? = null

    suspend fun reorderQueued(sessionId: String, queueId: String, beforeQueueId: String = ""): Unit = Unit

    suspend fun steerQueued(sessionId: String, queueId: String): Unit = Unit

    suspend fun compactWithInstructions(sessionId: String, instructions: String): ACPSession? = null

    suspend fun createWorktree(
        boardId: String,
        sessionId: String,
        slug: String = "",
    ): ThreadWorktreeInfo? = null
}

/** Thrown by a [ChatGateway] when the server refuses a send because the session already runs a turn. */
class ChatBusyException(message: String = BUSY_MESSAGE) : Exception(message) {
    companion object {
        const val BUSY_MESSAGE: String = "[turn_in_flight] fabrik: session already has an active turn"
    }
}

/** True when [message] is the server's "another turn is in flight" refusal. */
fun isTurnInFlightMessage(message: String?): Boolean {
    val lower = message?.lowercase().orEmpty()
    return lower.contains("[turn_in_flight]") || lower.contains("session already has an active turn")
}

/** True when [error] or any of its causes reports a busy session. */
fun isBusyError(error: Throwable): Boolean {
    var current: Throwable? = error
    var depth = 0
    while (current != null && depth < MAX_CAUSE_DEPTH) {
        if (current is ChatBusyException || isTurnInFlightMessage(current.message)) return true
        current = current.cause
        depth += 1
    }
    return false
}

private const val MAX_CAUSE_DEPTH = 8
