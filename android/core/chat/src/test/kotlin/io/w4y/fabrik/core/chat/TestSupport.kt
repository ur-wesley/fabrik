package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.controller.ChatGateway
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.chat.reducer.ChatReducer
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasBoard
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RootRepoDiscovery
import io.w4y.fabrik.core.protocol.ThreadWorktreeInfo
import java.io.File
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject

internal fun FakeChatGateway.serveProject(vararg sessions: ACPSession) {
    projects = listOf(CanvasProject(id = "p1", title = "Project", repoPath = "/repo"))
    projectSessionsHandler = { sessions.toList() }
}

@OptIn(ExperimentalCoroutinesApi::class)
internal fun TestScope.bootController(gateway: FakeChatGateway = FakeChatGateway()): ChatController {
    gateway.serveProject(testSession())
    val controller = ChatController(gateway, this)
    controller.bindEnvironment("env-1", "Env One")
    advanceUntilIdle()
    return controller
}

@OptIn(ExperimentalCoroutinesApi::class)
internal fun TestScope.openSession(controller: ChatController, sessionId: String = "sess-1") {
    controller.selectSession(sessionId)
    advanceUntilIdle()
}

internal fun workPermissions(): PermissionsView = PermissionsView(
    preset = "work",
    allProjects = true,
    caps = Capability.PRESET_WORK,
)

internal fun viewPermissions(): PermissionsView = PermissionsView(
    preset = "view",
    caps = Capability.PRESET_VIEW,
)

/** Locates `test-fixtures/remote-v1` from the Gradle test working directory. */
internal object ChatFixtures {
    private const val FIXTURE_DIR = "test-fixtures/remote-v1"

    fun dir(): File {
        var current: File? = File(System.getProperty("user.dir")).absoluteFile
        while (current != null) {
            val candidate = File(current, FIXTURE_DIR)
            if (candidate.isDirectory) return candidate
            current = current.parentFile
        }
        error("could not locate $FIXTURE_DIR from ${System.getProperty("user.dir")}")
    }

    fun json(name: String): JsonObject =
        FabrikJson.parseToJsonElement(File(dir(), name).readText()).jsonObject

    fun events(): JsonObject = json("chat_events.json").getValue("events").jsonObject
}

internal fun chatPatch(
    patch: PatchEvent,
    sessionId: String = "sess-1",
    turnId: String = "turn-1",
    index: Int = 0,
): FabrikEvent.ChatPatch = FabrikEvent.ChatPatch(
    seq = 1L,
    payload = CanvasChatPatchEvent(sessionId = sessionId, turnId = turnId, event = patch, index = index),
)

internal fun textPatch(
    reply: String,
    turnId: String = "turn-1",
    index: Int = 0,
    sessionId: String = "sess-1",
): FabrikEvent.ChatPatch = chatPatch(
    patch = PatchEvent(kind = "text", reply = reply),
    sessionId = sessionId,
    turnId = turnId,
    index = index,
)

internal fun ChatWorkspaceState.event(event: FabrikEvent): ChatWorkspaceState =
    ChatReducer.reduce(this, ChatAction.EventReceived(event))

internal fun ChatWorkspaceState.apply(action: ChatAction): ChatWorkspaceState =
    ChatReducer.reduce(this, action)

/** In-memory [ChatGateway] with suspendable handlers and call recording for controller tests. */
@Suppress("TooManyFunctions")
internal class FakeChatGateway : ChatGateway {
    val eventsFlow = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = 256)
    val resyncFlow = MutableSharedFlow<Unit>(extraBufferCapacity = 16)
    val connectionFlow = MutableStateFlow(true)
    val permissionsFlow = MutableStateFlow<PermissionsView?>(workPermissions())

    override val events: Flow<FabrikEvent> get() = eventsFlow
    override val resyncSignals: Flow<Unit> get() = resyncFlow
    override val connectionState: Flow<Boolean> get() = connectionFlow
    override val permissions: Flow<PermissionsView?> get() = permissionsFlow

    var projects: List<CanvasProject> = emptyList()
    var projectsHandler: suspend () -> List<CanvasProject> = { projects }

    /** Explicit GUI recent repos; null derives them from [projectsHandler] so old tests keep passing. */
    var recentRepos: List<RecentRepo>? = null
    var recentReposHandler: suspend () -> List<RecentRepo> = {
        recentRepos ?: projectsHandler().mapNotNull { project ->
            val path = project.repoPath?.takeIf { it.isNotBlank() } ?: return@mapNotNull null
            RecentRepo(path = path, name = project.title, parent = "")
        }
    }
    var activeSessions: List<ActiveChatSession> = emptyList()
    var rootRepos: List<RecentRepo> = emptyList()
    var containerRoots: Set<String> = emptySet()
    var rootReposHandler: suspend () -> List<RecentRepo> = { rootRepos }
    var discovery: List<ProviderDiscovery> = emptyList()
    var projectSessionsHandler: suspend (String) -> List<ACPSession> = { emptyList() }
    var modelsHandler: suspend (String) -> List<ProviderModel> = { emptyList() }
    var historyHandler: suspend (String, Int) -> List<ChatMessage> = { _, _ -> emptyList() }
    var activeTurnHandler: suspend (String) -> ActiveChatTurn? = { null }
    var queueHandler: suspend (String) -> CanvasChatQueueEvent = { sessionId ->
        CanvasChatQueueEvent(sessionId = sessionId)
    }
    var sendHandler: suspend (String, String) -> Unit = { _, _ -> Unit }
    var sendWithAttachmentsHandler: suspend (String, String, String) -> Unit = { _, _, _ -> Unit }
    var editQueuedHandler: suspend (String, String, String) -> ChatQueueItem = { sessionId, queueId, body ->
        ChatQueueItem(id = queueId, sessionId = sessionId, body = body)
    }
    var compactWithInstructionsHandler: suspend (String, String) -> ACPSession = { sessionId, _ ->
        ACPSession(id = sessionId)
    }
    var createWorktreeHandler: suspend (String, String, String) -> ThreadWorktreeInfo = { _, _, _ ->
        ThreadWorktreeInfo()
    }
    var listProjectFilesHandler: suspend (String, String, String, Int) -> List<CanvasProjectFile> =
        { _, _, _, _ -> emptyList() }
    var sessionToolsHandler: suspend (String, String) -> ChatSessionToolsState = { sessionId, _ ->
        ChatSessionToolsState(sessionId = sessionId)
    }
    var ensureBoardHandler: suspend (String) -> CanvasBoard = { repo -> CanvasBoard(id = "board-for-$repo") }
    var startHandler: suspend (String, String, String) -> ACPSession = { boardId, provider, model ->
        ACPSession(id = "new-session", boardId = boardId, provider = provider, model = model)
    }
    var updateHandler: suspend (String) -> ACPSession = { sessionId -> ACPSession(id = sessionId) }
    var forkHandler: suspend (String, String) -> ACPSession = { _, _ -> ACPSession(id = "forked-session") }
    var listForwardedPromptsHandler: suspend (String, String) -> List<ForwardedPromptDto> = { _, _ -> emptyList() }
    var replyForwardedPermissionHandler: suspend (String, String, String, String) -> Unit = { _, _, _, _ -> Unit }

    val calls = mutableListOf<String>()
    val sent = mutableListOf<Pair<String, String>>()
    val sentWithAttachments = mutableListOf<Triple<String, String, String>>()
    val historyCalls = mutableListOf<Pair<String, Int>>()
    val enqueued = mutableListOf<Pair<String, String>>()
    val enqueuedAttachments = mutableListOf<String>()
    val steered = mutableListOf<Pair<String, String>>()
    val steeredAttachments = mutableListOf<String>()
    val editedQueued = mutableListOf<Triple<String, String, String>>()
    val reorderedQueued = mutableListOf<Triple<String, String, String>>()
    val steeredQueued = mutableListOf<Pair<String, String>>()
    val compactInstructions = mutableListOf<Pair<String, String>>()
    val worktreeCalls = mutableListOf<Triple<String, String, String>>()
    val projectFileQueries = mutableListOf<Triple<String, String, String>>()
    val sessionToolsCalls = mutableListOf<Pair<String, String>>()

    override suspend fun listProjects(): List<CanvasProject> {
        calls += "listProjects"
        return projectsHandler()
    }

    override suspend fun listRecentRepos(): List<RecentRepo> {
        calls += "listRecentRepos"
        return recentReposHandler()
    }

    override suspend fun listRootRepos(): List<RecentRepo> {
        calls += "listRootRepos"
        return rootReposHandler()
    }

    override suspend fun listRootRepoDiscovery(): RootRepoDiscovery {
        calls += "listRootRepoDiscovery"
        return RootRepoDiscovery(repos = rootReposHandler(), containerRoots = containerRoots)
    }

    override suspend fun listProjectSessions(repoPath: String): List<ACPSession> {
        calls += "listProjectSessions:$repoPath"
        return projectSessionsHandler(repoPath)
    }

    override suspend fun listActiveSessions(): List<ActiveChatSession> {
        calls += "listActiveSessions"
        return activeSessions
    }

    override suspend fun acpDiscovery(): List<ProviderDiscovery> {
        calls += "acpDiscovery"
        return discovery
    }

    override suspend fun listModels(provider: String): List<ProviderModel> {
        calls += "listModels:$provider"
        return modelsHandler(provider)
    }

    override suspend fun history(sessionId: String, limit: Int): List<ChatMessage> {
        calls += "history:$sessionId:$limit"
        historyCalls += sessionId to limit
        return historyHandler(sessionId, limit)
    }

    override suspend fun activeTurn(sessionId: String): ActiveChatTurn? {
        calls += "activeTurn:$sessionId"
        return activeTurnHandler(sessionId)
    }

    override suspend fun listQueue(sessionId: String): CanvasChatQueueEvent {
        calls += "listQueue:$sessionId"
        return queueHandler(sessionId)
    }

    override suspend fun ensureProjectBoard(repoPath: String): CanvasBoard {
        calls += "ensureProjectBoard:$repoPath"
        return ensureBoardHandler(repoPath)
    }

    override suspend fun startWithOptions(
        boardId: String,
        provider: String,
        model: String,
        scopeJson: String,
        agent: String,
        thinkingLevel: String,
        accessMode: String,
    ): ACPSession {
        calls += "startWithOptions:$boardId:$provider:$model:$agent:$thinkingLevel:$accessMode"
        return startHandler(boardId, provider, model)
    }

    override suspend fun sendStream(sessionId: String, message: String) {
        calls += "sendStream:$sessionId:$message"
        sent += sessionId to message
        sendHandler(sessionId, message)
    }

    override suspend fun enqueue(sessionId: String, message: String, attachmentsJson: String) {
        calls += "enqueue:$sessionId:$message"
        enqueued += sessionId to message
        enqueuedAttachments += attachmentsJson
    }

    override suspend fun steerDirect(sessionId: String, message: String, attachmentsJson: String) {
        calls += "steerDirect:$sessionId:$message"
        steered += sessionId to message
        steeredAttachments += attachmentsJson
    }

    override suspend fun sendStreamWithAttachments(sessionId: String, message: String, attachmentsJson: String) {
        calls += "sendStreamWithAttachments:$sessionId:$message"
        sentWithAttachments += Triple(sessionId, message, attachmentsJson)
        sendWithAttachmentsHandler(sessionId, message, attachmentsJson)
    }

    override suspend fun listProjectFiles(
        boardId: String,
        repoPath: String,
        query: String,
        limit: Int,
    ): List<CanvasProjectFile> {
        calls += "listProjectFiles:$boardId:$repoPath:$query:$limit"
        projectFileQueries += Triple(boardId, repoPath, query)
        return listProjectFilesHandler(boardId, repoPath, query, limit)
    }

    override suspend fun getSessionTools(sessionId: String, repoPath: String): ChatSessionToolsState {
        calls += "getSessionTools:$sessionId:$repoPath"
        sessionToolsCalls += sessionId to repoPath
        return sessionToolsHandler(sessionId, repoPath)
    }

    override suspend fun editQueued(sessionId: String, queueId: String, body: String): ChatQueueItem {
        calls += "editQueued:$sessionId:$queueId:$body"
        editedQueued += Triple(sessionId, queueId, body)
        return editQueuedHandler(sessionId, queueId, body)
    }

    override suspend fun reorderQueued(sessionId: String, queueId: String, beforeQueueId: String) {
        calls += "reorderQueued:$sessionId:$queueId:$beforeQueueId"
        reorderedQueued += Triple(sessionId, queueId, beforeQueueId)
    }

    override suspend fun steerQueued(sessionId: String, queueId: String) {
        calls += "steerQueued:$sessionId:$queueId"
        steeredQueued += sessionId to queueId
    }

    override suspend fun compactWithInstructions(sessionId: String, instructions: String): ACPSession {
        calls += "compactWithInstructions:$sessionId:$instructions"
        compactInstructions += sessionId to instructions
        return compactWithInstructionsHandler(sessionId, instructions)
    }

    override suspend fun createWorktree(boardId: String, sessionId: String, slug: String): ThreadWorktreeInfo {
        calls += "createWorktree:$boardId:$sessionId:$slug"
        worktreeCalls += Triple(boardId, sessionId, slug)
        return createWorktreeHandler(boardId, sessionId, slug)
    }

    override suspend fun removeQueued(sessionId: String, queueId: String) {
        calls += "removeQueued:$sessionId:$queueId"
    }

    override suspend fun resumeQueue(sessionId: String) {
        calls += "resumeQueue:$sessionId"
    }

    override suspend fun interrupt(sessionId: String) {
        calls += "interrupt:$sessionId"
    }

    override suspend fun cancel(sessionId: String) {
        calls += "cancel:$sessionId"
    }

    override suspend fun replyPermission(sessionId: String, requestId: String, decision: String, message: String) {
        calls += "replyPermission:$sessionId:$requestId:$decision:$message"
    }

    override suspend fun replyQuestion(sessionId: String, formId: String, answerJson: String) {
        calls += "replyQuestion:$sessionId:$formId:$answerJson"
    }

    override suspend fun rejectQuestion(sessionId: String, formId: String) {
        calls += "rejectQuestion:$sessionId:$formId"
    }

    override suspend fun listForwardedPrompts(boardId: String, sessionId: String): List<ForwardedPromptDto> {
        calls += "listForwardedPrompts:$boardId:$sessionId"
        return listForwardedPromptsHandler(boardId, sessionId)
    }

    override suspend fun replyForwardedPermission(
        boardId: String,
        sessionId: String,
        requestId: String,
        outcome: String,
    ) {
        calls += "replyForwardedPermission:$boardId:$sessionId:$requestId:$outcome"
        replyForwardedPermissionHandler(boardId, sessionId, requestId, outcome)
    }

    override suspend fun setProvider(sessionId: String, provider: String, model: String): ACPSession {
        calls += "setProvider:$sessionId:$provider:$model"
        return updateHandler(sessionId)
    }

    override suspend fun setThinking(sessionId: String, thinkingLevel: String): ACPSession {
        calls += "setThinking:$sessionId:$thinkingLevel"
        return updateHandler(sessionId)
    }

    override suspend fun setAgent(sessionId: String, agent: String): ACPSession {
        calls += "setAgent:$sessionId:$agent"
        return updateHandler(sessionId)
    }

    override suspend fun setAccessMode(sessionId: String, accessMode: String): ACPSession {
        calls += "setAccessMode:$sessionId:$accessMode"
        return updateHandler(sessionId)
    }

    override suspend fun rename(sessionId: String, title: String): ACPSession {
        calls += "rename:$sessionId:$title"
        return updateHandler(sessionId)
    }

    override suspend fun archive(sessionId: String, archived: Boolean): ACPSession {
        calls += "archive:$sessionId:$archived"
        return updateHandler(sessionId)
    }

    override suspend fun close(sessionId: String): ACPSession {
        calls += "close:$sessionId"
        return updateHandler(sessionId)
    }

    override suspend fun fork(sessionId: String, messageId: String): ACPSession {
        calls += "fork:$sessionId:$messageId"
        return forkHandler(sessionId, messageId)
    }

    override suspend fun compact(sessionId: String): ACPSession {
        calls += "compact:$sessionId"
        return updateHandler(sessionId)
    }
}
