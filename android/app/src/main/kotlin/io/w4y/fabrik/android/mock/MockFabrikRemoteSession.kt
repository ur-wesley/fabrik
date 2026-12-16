package io.w4y.fabrik.android.mock

import io.w4y.fabrik.core.chat.controller.ChatBusyException
import io.w4y.fabrik.core.network.rpc.ChatSendResult
import io.w4y.fabrik.core.network.rpc.SteerOutcome
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.ResyncReason
import io.w4y.fabrik.core.network.ws.RpcException
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasBoard
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasChatSessionCreatedEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.QuestionField
import io.w4y.fabrik.core.protocol.QuestionOption
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import io.w4y.fabrik.core.protocol.RpcMethods
import io.w4y.fabrik.core.protocol.ServerDirBrowseResult
import io.w4y.fabrik.core.protocol.ToolExecEvent
import io.w4y.fabrik.core.protocol.ToolLocation
import java.time.Instant
import java.util.Locale
import java.util.concurrent.atomic.AtomicLong
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/**
 * Fully in-memory [FabrikRemoteSession] that powers the offline demo environment.
 *
 * It mirrors the protocol v1 RPC surface used by the app: two projects with rich chat history,
 * two providers with three models, streamed turns (thinking, tools, markdown text) and live
 * permission/question prompts that wait for the matching reply before the turn completes.
 */
@Suppress("LargeClass", "TooManyFunctions")
class MockFabrikRemoteSession(
    private val stepDelayMs: Long = DEFAULT_STEP_DELAY_MS,
) : FabrikRemoteSession {
    private val lock = Any()

    private val projects = mutableListOf<CanvasProject>()
    private val boards = mutableMapOf<String, CanvasBoard>()
    private val boardProject = mutableMapOf<String, String>()
    private val projectBoard = mutableMapOf<String, String>()
    private val projectSessions = mutableMapOf<String, MutableList<String>>()
    private val sessions = mutableMapOf<String, ACPSession>()
    private val histories = mutableMapOf<String, MutableList<ChatMessage>>()
    private val queues = mutableMapOf<String, MutableList<ChatQueueItem>>()
    private val queuePaused = mutableMapOf<String, Boolean>()
    private val activeTurns = mutableMapOf<String, TurnState>()
    private val pendingPermissions = mutableMapOf<String, CompletableDeferred<String>>()
    private val pendingQuestions = mutableMapOf<String, CompletableDeferred<String>>()
    private val htmlRenders = mutableMapOf<String, CanvasChatHTMLRender>()
    private val sessionArtifacts = mutableMapOf<String, MutableList<CanvasChatArtifact>>()
    private val artifactFiles = mutableMapOf<String, RepoFileContent>()
    private val artifactBinaries = mutableMapOf<String, RepoBinaryContent>()

    private val providers: List<ProviderDiscovery> = MockDemoFixtures.providers()
    private val permissions: PermissionsView = MockDemoFixtures.permissions()

    private val seq = AtomicLong(0)
    private val turnCounter = AtomicLong(0)
    private val promptCounter = AtomicLong(0)
    private val messageCounter = AtomicLong(0)
    private val sessionCounter = AtomicLong(0)
    private val queueCounter = AtomicLong(0)

    private val _connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
    override val connectionState: StateFlow<ConnectionState> = _connectionState

    private val _events = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = EVENT_BUFFER_CAPACITY)
    override val events: SharedFlow<FabrikEvent> = _events

    private val _resyncSignals = MutableSharedFlow<ResyncReason>(extraBufferCapacity = RESYNC_BUFFER_CAPACITY)
    override val resyncSignals: SharedFlow<ResyncReason> = _resyncSignals

    init {
        seedDemoData()
    }

    override fun connect() {
        if (_connectionState.value is ConnectionState.Connected) return
        _connectionState.value = ConnectionState.Connected(
            serverId = MockDemoFixtures.SERVER_ID,
            bootId = BOOT_ID,
            permissions = permissions,
        )
        _resyncSignals.tryEmit(ResyncReason.INITIAL_CONNECT)
    }

    override fun disconnect() {
        val turns = locked { activeTurns.values.toList() }
        turns.forEach(::interruptTurn)
        _connectionState.value = ConnectionState.Disconnected
    }

    override fun reconnectNow() {
        if (_connectionState.value !is ConnectionState.Connected) connect()
    }

    override suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T {
        val element = dispatch(method, args) ?: JsonNull
        return try {
            FabrikJson.decodeFromJsonElement(deserializer, element)
        } catch (e: SerializationException) {
            throw RpcException(method, "mock decode failed: ${e.message}", e)
        } catch (e: IllegalArgumentException) {
            throw RpcException(method, "mock decode failed: ${e.message}", e)
        }
    }

    override suspend fun callJson(method: String, args: JsonArray): JsonElement? = dispatch(method, args)

    // ---- seeding & snapshots ----

    private fun seedDemoData() {
        val now = Instant.now()
        projects.addAll(MockDemoFixtures.projects(now))
        val seedBoards = MockDemoFixtures.boards(now)
        seedBoards.forEach { board ->
            boards[board.id] = board
            boardProject[board.id] = board.projectId
            projectBoard[board.projectId] = board.id
        }
        projectSessions[MockDemoFixtures.FABRIK_PROJECT_ID] = mutableListOf(
            MockDemoFixtures.SESSION_WIRING,
            MockDemoFixtures.SESSION_DETEKT,
        )
        projectSessions[MockDemoFixtures.CALPLAN_PROJECT_ID] = mutableListOf(
            MockDemoFixtures.SESSION_CALPLAN,
        )
        MockDemoFixtures.sessions(now).forEach { session ->
            sessions[session.id] = session
            queues[session.id] = mutableListOf()
        }
        MockDemoFixtures.histories(now).forEach { (sessionId, messages) ->
            histories[sessionId] = messages.toMutableList()
        }
        MockDemoFixtures.htmlRenders(now).forEach { (key, render) ->
            htmlRenders[key] = render
        }
        MockDemoFixtures.artifacts(now).forEach { (sessionId, list) ->
            sessionArtifacts[sessionId] = list.toMutableList()
        }
        artifactFiles.putAll(MockDemoFixtures.artifactFiles())
        artifactBinaries.putAll(MockDemoFixtures.artifactBinaries())
    }

    private fun projectSessionsFor(repoPath: String): List<ACPSession> = locked {
        val normalized = normalizeRepo(repoPath)
        val projectId = projects.firstOrNull { normalizeRepo(it.repoPath.orEmpty()) == normalized }?.id
        projectId?.let { projectSessions[it] }.orEmpty()
            .mapNotNull { sessions[it] }
            .sortedByDescending { activityKey(it) }
    }

    private fun activeSessionsSnapshot(): List<ActiveChatSession> = locked {
        activeTurns.values.mapNotNull { turn ->
            val session = sessions[turn.sessionId] ?: return@mapNotNull null
            ActiveChatSession(
                sessionId = session.id,
                boardId = session.boardId,
                repoPath = repoPathForBoard(session.boardId),
                title = session.title,
                provider = session.provider,
                startedAt = turn.startedAt,
            )
        }
    }

    private fun modelsFor(provider: String): List<ProviderModel> =
        providers.firstOrNull { it.provider == provider }?.availableModels.orEmpty()

    private fun historyFor(sessionId: String, limit: Int): List<ChatMessage> = locked {
        val safeLimit = limit.coerceAtLeast(0)
        if (safeLimit == 0) emptyList() else histories[sessionId].orEmpty().takeLast(safeLimit)
    }

    private fun activeTurnFor(sessionId: String): ActiveChatTurn = locked {
        val turn = activeTurns[sessionId]
        if (turn == null) {
            ActiveChatTurn(turnId = "", events = emptyList(), lastIndex = 0, active = false)
        } else {
            val snapshot = turn.patches.toList()
            ActiveChatTurn(
                turnId = turn.turnId,
                startedAt = turn.startedAt,
                events = snapshot,
                lastIndex = snapshot.lastIndex.coerceAtLeast(0),
                active = true,
            )
        }
    }

    private fun queueSnapshot(sessionId: String): CanvasChatQueueEvent = locked {
        CanvasChatQueueEvent(
            sessionId = sessionId,
            items = queues[sessionId].orEmpty().toList(),
            paused = queuePaused[sessionId] ?: false,
            canSteer = activeTurns.containsKey(sessionId),
        )
    }

    private fun ensureBoard(repoPath: String): CanvasBoard = locked {
        val normalized = normalizeRepo(repoPath)
        val existing = projects.firstOrNull { normalizeRepo(it.repoPath.orEmpty()) == normalized }
        if (existing != null) {
            boardForProject(existing)
        } else {
            val fallbackName = repoPath.substringAfterLast('/').ifBlank { "Project" }
            val created = CanvasProject(
                id = "proj-demo-${projects.size + 1}",
                title = fallbackName,
                repoPath = repoPath,
            )
            projects.add(created)
            boardForProject(created)
        }
    }

    private fun boardForProject(project: CanvasProject): CanvasBoard {
        val existingId = projectBoard[project.id]
        val existing = existingId?.let { boards[it] }
        if (existing != null) return existing
        val boardId = "board-${project.id}"
        val board = CanvasBoard(id = boardId, projectId = project.id, title = "Main")
        boards[boardId] = board
        boardProject[boardId] = project.id
        projectBoard[project.id] = boardId
        projectSessions.getOrPut(project.id) { mutableListOf() }
        return board
    }

    // ---- session RPCs ----

    private suspend fun startSession(args: JsonArray): ACPSession {
        val boardId = argString(args, 0)
        val provider = argString(args, 1)
        val model = argString(args, 2)
        val scopeJson = argString(args, 3).ifBlank { "{}" }
        val agent = argString(args, 4)
        val thinking = argString(args, 5)
        val accessMode = argString(args, 6)
        val now = nowIso()
        val session = locked {
            val id = "sess-demo-${sessionCounter.incrementAndGet()}"
            val projectId = boardProject[boardId] ?: projects.firstOrNull()?.id
            val resolvedBoardId = boardId.ifBlank { projectId?.let { projectBoard[it] }.orEmpty() }
            val created = ACPSession(
                id = id,
                title = "",
                provider = provider,
                model = model,
                scopeJson = scopeJson,
                boardId = resolvedBoardId,
                accessMode = accessMode,
                agent = agent,
                thinkingLevel = thinking,
                threadKind = "chat",
                lastMessageAt = now,
                createdAt = now,
            )
            sessions[id] = created
            histories[id] = mutableListOf()
            queues[id] = mutableListOf()
            sessionArtifacts[id] = mutableListOf()
            if (projectId != null) {
                projectSessions.getOrPut(projectId) { mutableListOf() }.add(0, id)
            }
            created
        }
        emitSessionCreated(session)
        return session
    }

    private fun renameSession(sessionId: String, title: String): ACPSession =
        updateSession(sessionId) { it.copy(title = title.trim()) }

    private fun archiveSession(sessionId: String, archived: Boolean): ACPSession =
        updateSession(sessionId) { it.copy(archivedAt = if (archived) nowIso() else "") }

    private fun closeSession(sessionId: String): ACPSession = locked {
        val current = sessions.remove(sessionId)
            ?: throw RpcException(RpcMethods.ChatService.CLOSE, "unknown session: $sessionId")
        projectSessions.values.forEach { it.remove(sessionId) }
        histories.remove(sessionId)
        queues.remove(sessionId)
        queuePaused.remove(sessionId)
        sessionArtifacts.remove(sessionId)
        htmlRenders.entries.removeAll { it.value.sessionId == sessionId }
        current
    }

    private suspend fun forkSession(sessionId: String, messageId: String): ACPSession {
        val now = nowIso()
        val forked = locked {
            val original = sessions[sessionId]
                ?: throw RpcException(RpcMethods.ChatService.FORK, "unknown session: $sessionId")
            val newId = "sess-demo-${sessionCounter.incrementAndGet()}"
            val copy = original.copy(
                id = newId,
                title = "Fork of ${original.title.ifBlank { "chat" }}",
                createdAt = now,
                lastMessageAt = now,
                lastTurnAt = "",
                providerSessionId = "",
                messageCount = 0,
            )
            sessions[newId] = copy
            val sourceHistory = histories[sessionId].orEmpty()
            val forkedHistory = if (messageId.isBlank()) {
                sourceHistory.toList()
            } else {
                val index = sourceHistory.indexOfFirst { it.id == messageId }
                if (index >= 0) sourceHistory.take(index + 1) else sourceHistory.toList()
            }
            histories[newId] = forkedHistory.map {
                it.copy(id = "fork-${messageCounter.incrementAndGet()}", sessionId = newId)
            }.toMutableList()
            queues[newId] = mutableListOf()
            sessionArtifacts[newId] = sessionArtifacts[sessionId].orEmpty().map { artifact ->
                artifact.copy(sessionId = newId)
            }.toMutableList()
            val projectId = boardProject[original.boardId] ?: projects.firstOrNull { project ->
                projectSessions[project.id]?.contains(sessionId) == true
            }?.id
            if (projectId != null) projectSessions[projectId]?.add(0, newId)
            copy
        }
        emitSessionCreated(forked)
        return forked
    }

    private fun compactSession(sessionId: String): ACPSession {
        val now = nowIso()
        return locked {
            val current = sessions[sessionId]
                ?: throw RpcException(RpcMethods.ChatService.COMPACT, "unknown session: $sessionId")
            histories.getOrPut(sessionId) { mutableListOf() }.add(
                ChatMessage(
                    id = "msg-${messageCounter.incrementAndGet()}",
                    sessionId = sessionId,
                    role = "assistant",
                    body = "Context compacted — earlier turns were folded into a summary.",
                    createdAt = now,
                ),
            )
            val updated = current.copy(lastCompactedAt = now)
            sessions[sessionId] = updated
            updated
        }
    }

    private fun updateSession(sessionId: String, transform: (ACPSession) -> ACPSession): ACPSession = locked {
        val current = sessions[sessionId]
            ?: throw RpcException(RpcMethods.ChatService.GET_SESSION, "unknown session: $sessionId")
        val updated = transform(current)
        sessions[sessionId] = updated
        updated
    }

    // ---- streaming ----

    private suspend fun streamTurn(sessionId: String, message: String): ChatSendResult {
        val existing = locked { sessions[sessionId] }
            ?: throw RpcException(RpcMethods.ChatService.SEND_STREAM, "unknown session: $sessionId")
        if (locked { activeTurns.containsKey(sessionId) }) {
            throw RpcException(RpcMethods.ChatService.SEND_STREAM, ChatBusyException.BUSY_MESSAGE)
        }
        val turn = TurnState(
            turnId = "turn-${turnCounter.incrementAndGet()}",
            sessionId = sessionId,
            startedAt = nowIso(),
        )
        locked { activeTurns[sessionId] = turn }
        return try {
            streamTurnSteps(turn, existing, message)
        } finally {
            locked {
                activeTurns.remove(sessionId)
                turn.promptReply = null
                turn.promptId = null
            }
        }
    }

    @Suppress("ReturnCount")
    private suspend fun streamTurnSteps(
        turn: TurnState,
        existing: ACPSession,
        message: String,
    ): ChatSendResult {
        val titled = ensureTitle(existing, message)
        if (titled != existing) emitSessionCreated(titled)
        if (!emitThinkingStep(turn, message) || !emitToolSteps(turn, titled)) {
            return finishTurn(turn, message, INTERRUPTED_TEXT, titled, interrupted = true)
        }
        val decision = if (needsPermission(message)) awaitPermission(turn, titled) else null
        if (turn.interrupted) {
            return finishTurn(turn, message, INTERRUPTED_TEXT, titled, interrupted = true)
        }
        val questionReply = if (message.contains("question", ignoreCase = true)) {
            awaitQuestion(turn, titled)
        } else {
            null
        }
        if (turn.interrupted) {
            return finishTurn(turn, message, INTERRUPTED_TEXT, titled, interrupted = true)
        }
        if (needsDemoRender(message)) {
            emitDemoRender(turn, titled.id)
            awaitStep(turn)
        }
        if (turn.interrupted) {
            return finishTurn(turn, message, INTERRUPTED_TEXT, titled, interrupted = true)
        }
        val text = streamReplyText(turn, message, decision, questionReply)
        if (!turn.interrupted) {
            emitSuggestedActions(turn)
        }
        val finalText = if (turn.interrupted) text.ifBlank { INTERRUPTED_TEXT } else text
        return finishTurn(turn, message, finalText, titled, interrupted = turn.interrupted)
    }

    private suspend fun emitDemoRender(turn: TurnState, sessionId: String) {
        val render = MockDemoFixtures.liveHtmlRender(sessionId, turn.turnId)
        locked { htmlRenders["$sessionId::${render.id}"] = render }
        emitPatch(
            turn,
            PatchEvent(
                kind = "html_render",
                htmlRender = HTMLRenderRef(
                    id = render.id,
                    title = render.title,
                    height = render.height,
                ),
            ),
        )
    }

    private suspend fun emitSuggestedActions(turn: TurnState) {
        if (isInterrupted(turn)) return
        emitPatch(
            turn,
            PatchEvent(
                kind = "suggested_actions",
                suggestedActions = MockDemoFixtures.liveSuggestedActions(),
            ),
        )
    }

    private suspend fun emitThinkingStep(turn: TurnState, message: String): Boolean {
        if (isInterrupted(turn)) return false
        val preview = message.trim().replace(WHITESPACE_REGEX, " ").take(72).ifBlank { "your request" }
        emitPatch(
            turn,
            PatchEvent(
                kind = "thinking",
                detail = "Working on \"$preview\". I'll inspect the project, run a quick check and " +
                    "summarize the result.",
            ),
        )
        awaitStep(turn)
        return !isInterrupted(turn)
    }

    private suspend fun emitToolSteps(turn: TurnState, session: ACPSession): Boolean {
        val repo = repoPathForBoard(session.boardId)
        val readId = "task-read-${turn.turnId}"
        emitPatch(
            turn,
            PatchEvent(
                kind = "tool_start",
                taskId = readId,
                tool = "read",
                toolKind = "read",
                title = "Read repository layout",
                detail = "Scanning the project files in $repo",
                status = "running",
                locations = listOf(
                    ToolLocation(path = "$repo/README.md", startLine = 1, endLine = 24),
                ),
            ),
        )
        awaitStep(turn)
        if (isInterrupted(turn)) return false
        emitPatch(
            turn,
            PatchEvent(
                kind = "tool_end",
                taskId = readId,
                tool = "read",
                toolKind = "read",
                title = "Read repository layout",
                status = "done",
            ),
        )
        val execId = "task-exec-${turn.turnId}"
        emitPatch(
            turn,
            PatchEvent(
                kind = "tool_start",
                taskId = execId,
                tool = "exec",
                toolKind = "exec",
                title = "Run checks",
                detail = "Verifying the change",
                status = "running",
                exec = ToolExecEvent(command = CHECK_COMMAND, cwd = repo, running = true),
            ),
        )
        awaitStep(turn)
        if (isInterrupted(turn)) return false
        emitPatch(
            turn,
            PatchEvent(
                kind = "tool_end",
                taskId = execId,
                tool = "exec",
                toolKind = "exec",
                title = "Run checks",
                status = "done",
                exec = ToolExecEvent(
                    command = CHECK_COMMAND,
                    cwd = repo,
                    output = "BUILD SUCCESSFUL",
                    exitCode = 0,
                    durationMs = TOOL_DURATION_MS,
                ),
            ),
        )
        awaitStep(turn)
        return !isInterrupted(turn)
    }

    private suspend fun awaitPermission(turn: TurnState, session: ACPSession): String {
        val requestId = "perm-${promptCounter.incrementAndGet()}"
        val request = PermissionRequest(
            id = requestId,
            sessionId = session.id,
            action = "Run build command",
            command = "./gradlew assembleDebug",
            resources = listOf("android/app/build"),
            message = "The agent wants to run a debug build to verify the changes.",
            save = listOf("allow_build"),
        )
        val deferred = CompletableDeferred<String>()
        locked {
            pendingPermissions[requestId] = deferred
            turn.promptReply = deferred
            turn.promptId = requestId
        }
        emitPatch(
            turn,
            PatchEvent(
                kind = "permission",
                taskId = requestId,
                title = request.action,
                status = "pending",
                permission = request,
            ),
        )
        val decision = try {
            deferred.await()
        } finally {
            locked {
                pendingPermissions.remove(requestId)
                if (turn.promptId == requestId) {
                    turn.promptReply = null
                    turn.promptId = null
                }
            }
        }
        emitPatch(
            turn,
            PatchEvent(
                kind = "permission",
                taskId = requestId,
                title = request.action,
                status = "done",
                permission = request,
            ),
        )
        return decision
    }

    private suspend fun awaitQuestion(turn: TurnState, session: ACPSession): String {
        val formId = "question-${promptCounter.incrementAndGet()}"
        val question = QuestionRequest(
            id = formId,
            sessionId = session.id,
            title = "Which deployment target should I use?",
            fields = listOf(
                QuestionField(
                    key = "target",
                    title = "Deployment target",
                    description = "Choose where the change should be deployed.",
                    type = "single",
                    options = listOf(
                        QuestionOption(
                            value = "staging",
                            label = "Staging",
                            description = "Preview environment",
                        ),
                        QuestionOption(
                            value = "production",
                            label = "Production",
                            description = "Live release",
                        ),
                    ),
                    required = true,
                ),
            ),
        )
        val deferred = CompletableDeferred<String>()
        locked {
            pendingQuestions[formId] = deferred
            turn.promptReply = deferred
            turn.promptId = formId
        }
        emitPatch(
            turn,
            PatchEvent(
                kind = "question",
                taskId = formId,
                title = question.title,
                status = "pending",
                question = question,
            ),
        )
        val reply = try {
            deferred.await()
        } finally {
            locked {
                pendingQuestions.remove(formId)
                if (turn.promptId == formId) {
                    turn.promptReply = null
                    turn.promptId = null
                }
            }
        }
        emitPatch(
            turn,
            PatchEvent(
                kind = "question",
                taskId = formId,
                title = question.title,
                status = "done",
                question = question,
            ),
        )
        return reply
    }

    private suspend fun streamReplyText(
        turn: TurnState,
        message: String,
        permissionDecision: String?,
        questionReply: String?,
    ): String {
        val steered = locked { turn.steered.toList() }
        val steerNote = if (steered.isEmpty()) {
            emptyList()
        } else {
            listOf("\n\n*Steered into this turn: ${steered.joinToString("; ")}*")
        }
        val builder = StringBuilder()
        for (chunk in replyChunks(message, permissionDecision, questionReply) + steerNote) {
            if (isInterrupted(turn)) break
            builder.append(chunk)
            emitPatch(turn, PatchEvent(kind = "text", reply = chunk))
            awaitStep(turn)
        }
        return builder.toString()
    }

    private fun replyChunks(
        message: String,
        permissionDecision: String?,
        questionReply: String?,
    ): List<String> {
        val summary = message.trim().lineSequence().firstOrNull().orEmpty().take(64)
            .ifBlank { "your request" }
        val permissionNote = when (permissionDecision) {
            null -> ""
            PROMPT_REJECTED -> "The permission request was rejected, so the build command was skipped.\n\n"
            PROMPT_INTERRUPTED -> ""
            else -> "Permission was granted (`$permissionDecision`), so I ran the build command.\n\n"
        }
        val safeAnswer = questionReply
            ?.replace("`", "'")
            ?.replace("\n", " ")
            ?.take(80)
            .orEmpty()
        val questionNote = when (questionReply) {
            null -> ""
            PROMPT_INTERRUPTED -> ""
            PROMPT_REJECTED -> "The question prompt was dismissed.\n\n"
            else -> "Answer recorded: `$safeAnswer`.\n\n"
        }
        return listOf(
            "Here is the result for **$summary**:\n\n",
            permissionNote,
            "1. Read `README.md` and checked the project layout.\n",
            "2. Ran the test suite and confirmed everything passes.\n\n",
            "```kotlin\nval status = \"ready\"\nprintln(\"Fabrik demo: \$status\")\n```\n\n",
            questionNote,
            "Let me know if you want to try a **permission** prompt or a **question** next.",
        )
    }

    private suspend fun finishTurn(
        turn: TurnState,
        message: String,
        assistantText: String,
        session: ACPSession,
        interrupted: Boolean,
    ): ChatSendResult {
        val finalText = assistantText.ifBlank { INTERRUPTED_TEXT }
        persistTurn(turn, message, finalText)
        locked { activeTurns.remove(turn.sessionId) }
        val updated = locked { sessions[turn.sessionId] } ?: session
        emit(
            FabrikEvent.ChatDone(
                seq = nextSeq(),
                payload = CanvasChatDoneEvent(
                    sessionId = turn.sessionId,
                    turnId = turn.turnId,
                    boardId = updated.boardId,
                    repoPath = repoPathForBoard(updated.boardId),
                    title = updated.title,
                    replies = if (interrupted) emptyList() else listOf(finalText),
                ),
            ),
        )
        return ChatSendResult(
            events = locked { turn.patches.toList() },
            replies = if (interrupted) emptyList() else listOf(finalText),
            session = updated,
        )
    }

    private fun persistTurn(turn: TurnState, message: String, assistantText: String) {
        val now = nowIso()
        val patches = locked { turn.patches.toList() }
        val activityJson = FabrikJson.encodeToString(
            ListSerializer(PatchEvent.serializer()),
            patches,
        )
        locked {
            histories.getOrPut(turn.sessionId) { mutableListOf() }.apply {
                add(
                    ChatMessage(
                        id = "msg-${messageCounter.incrementAndGet()}",
                        sessionId = turn.sessionId,
                        role = "user",
                        body = message,
                        createdAt = now,
                    ),
                )
                add(
                    ChatMessage(
                        id = "msg-${messageCounter.incrementAndGet()}",
                        sessionId = turn.sessionId,
                        role = "assistant",
                        body = assistantText,
                        activityJson = activityJson,
                        createdAt = now,
                    ),
                )
            }
            val current = sessions[turn.sessionId] ?: return@locked
            sessions[turn.sessionId] = current.copy(
                lastMessageAt = now,
                lastTurnAt = now,
                messageCount = current.messageCount + 2,
            )
        }
    }

    private suspend fun emitPatch(turn: TurnState, patch: PatchEvent) {
        val index = locked {
            val currentIndex = turn.patches.size
            turn.patches.add(patch)
            currentIndex
        }
        val session = locked { sessions[turn.sessionId] }
        emit(
            FabrikEvent.ChatPatch(
                seq = nextSeq(),
                payload = CanvasChatPatchEvent(
                    sessionId = turn.sessionId,
                    turnId = turn.turnId,
                    boardId = session?.boardId.orEmpty(),
                    repoPath = repoPathForBoard(session?.boardId.orEmpty()),
                    title = session?.title.orEmpty(),
                    event = patch,
                    index = index,
                ),
            ),
        )
    }

    private suspend fun awaitStep(turn: TurnState) {
        if (stepDelayMs <= 0L || turn.interrupted) return
        withTimeoutOrNull(stepDelayMs) { turn.interruptSignal.await() }
    }

    // ---- queue, prompts and interrupts ----

    private suspend fun enqueueSession(sessionId: String, message: String): ChatQueueItem {
        val item = locked {
            val list = queues.getOrPut(sessionId) { mutableListOf() }
            val created = ChatQueueItem(
                id = "queue-${queueCounter.incrementAndGet()}",
                sessionId = sessionId,
                body = message,
                source = "queue",
                createdAt = nowIso(),
                position = list.size,
            )
            list.add(created)
            created
        }
        emitQueue(sessionId)
        return item
    }

    private suspend fun removeQueuedItem(sessionId: String, queueId: String) {
        locked { queues[sessionId]?.removeAll { it.id == queueId } }
        emitQueue(sessionId)
    }

    private suspend fun resumeQueue(sessionId: String) {
        locked { queuePaused[sessionId] = false }
        emitQueue(sessionId)
    }

    private suspend fun steerSession(sessionId: String, message: String): SteerOutcome {
        val turn = locked { activeTurns[sessionId] }
        if (turn != null) {
            locked { turn.steered.add(message) }
            return SteerOutcome(mode = "injected", startNow = true)
        }
        enqueueSession(sessionId, message)
        return SteerOutcome(mode = "queued", startNow = false)
    }

    private fun interruptSession(sessionId: String) {
        locked { activeTurns[sessionId] }?.let(::interruptTurn)
    }

    private fun interruptTurn(turn: TurnState) {
        turn.interrupted = true
        turn.interruptSignal.complete(Unit)
        locked { turn.promptReply }?.complete(PROMPT_INTERRUPTED)
    }

    private fun completePermission(requestId: String, decision: String) {
        locked { pendingPermissions[requestId] }?.complete(decision)
    }

    private fun completeQuestion(formId: String, answer: String) {
        locked { pendingQuestions[formId] }?.complete(answer)
    }

    private suspend fun emitQueue(sessionId: String) {
        emit(FabrikEvent.ChatQueue(seq = nextSeq(), payload = queueSnapshot(sessionId)))
    }

    private suspend fun emitSessionCreated(session: ACPSession) {
        emit(
            FabrikEvent.ChatSessionCreated(
                seq = nextSeq(),
                payload = CanvasChatSessionCreatedEvent(
                    sessionId = session.id,
                    boardId = session.boardId,
                    repoPath = repoPathForBoard(session.boardId),
                    title = session.title,
                    provider = session.provider,
                ),
            ),
        )
    }

    private suspend fun emit(event: FabrikEvent) {
        _events.emit(event)
    }

    // ---- small helpers ----

    private fun ensureTitle(session: ACPSession, message: String): ACPSession {
        if (session.title.isNotBlank()) return session
        val title = deriveTitle(message)
        return locked {
            val current = sessions[session.id] ?: session
            val updated = if (current.title.isBlank()) current.copy(title = title) else current
            sessions[session.id] = updated
            updated
        }
    }

    private fun deriveTitle(message: String): String {
        val singleLine = message.trim().replace(WHITESPACE_REGEX, " ")
        if (singleLine.isEmpty()) return "New chat"
        return if (singleLine.length <= TITLE_LIMIT) {
            singleLine
        } else {
            singleLine.take(TITLE_LIMIT - 1).trimEnd() + "…"
        }
    }

    private fun needsPermission(message: String): Boolean =
        message.contains("permission", ignoreCase = true) ||
            message.contains("approve", ignoreCase = true)

    private fun needsDemoRender(message: String): Boolean =
        DEMO_RENDER_KEYWORDS.any { keyword -> message.contains(keyword, ignoreCase = true) }

    private fun readHtmlRender(sessionId: String, renderId: String): CanvasChatHTMLRender = locked {
        htmlRenders["$sessionId::$renderId"]
            ?: throw RpcException(RpcMethods.ChatService.READ_HTML_RENDER, "not found: $renderId")
    }

    private fun listArtifacts(sessionId: String): List<CanvasChatArtifact> = locked {
        sessionArtifacts[sessionId].orEmpty().toList()
    }

    private fun readArtifact(sessionId: String, artifactId: String): RepoFileContent = locked {
        val artifact = sessionArtifacts[sessionId]?.firstOrNull { it.id == artifactId }
            ?: throw RpcException(RpcMethods.ChatService.READ_ARTIFACT, "not found: $artifactId")
        val file = artifactFiles[artifact.id]
            ?: throw RpcException(RpcMethods.ChatService.READ_ARTIFACT, "content not found: $artifactId")
        file.copy(
            path = file.path.ifBlank { artifact.path },
            absPath = file.absPath.ifBlank { artifact.absPath },
            mimeType = file.mimeType.ifBlank { artifact.mimeType },
        )
    }

    private fun readArtifactBinary(sessionId: String, artifactId: String): RepoBinaryContent = locked {
        sessionArtifacts[sessionId]?.firstOrNull { it.id == artifactId }
            ?: throw RpcException(RpcMethods.ChatService.READ_ARTIFACT_BINARY, "not found: $artifactId")
        artifactBinaries[artifactId]
            ?: throw RpcException(
                RpcMethods.ChatService.READ_ARTIFACT_BINARY,
                "binary preview unavailable: $artifactId",
            )
    }

    private fun isInterrupted(turn: TurnState): Boolean = turn.interrupted

    private fun repoPathForBoard(boardId: String): String = locked {
        val projectId = boardProject[boardId] ?: return@locked ""
        projects.firstOrNull { it.id == projectId }?.repoPath.orEmpty()
    }

    private fun activityKey(session: ACPSession): String =
        listOf(session.lastTurnAt, session.lastMessageAt, session.createdAt)
            .filter { it.isNotBlank() }
            .maxOrNull()
            .orEmpty()

    private fun normalizeRepo(path: String): String =
        path.trim().replace('\\', '/').trimEnd('/').lowercase(Locale.ROOT)

    private fun nowIso(): String = Instant.now().toString()

    private fun nextSeq(): Long = seq.incrementAndGet()

    private fun <T> locked(block: () -> T): T = synchronized(lock, block)

    private fun argString(args: JsonArray, index: Int): String =
        (args.getOrNull(index) as? JsonPrimitive)?.contentOrNull.orEmpty()

    private fun argInt(args: JsonArray, index: Int): Int =
        (args.getOrNull(index) as? JsonPrimitive)?.contentOrNull?.toIntOrNull() ?: 0

    private fun argBool(args: JsonArray, index: Int): Boolean =
        (args.getOrNull(index) as? JsonPrimitive)?.contentOrNull?.toBooleanStrictOrNull() ?: false

    private fun <T> encode(serializer: KSerializer<T>, value: T): JsonElement =
        FabrikJson.encodeToJsonElement(serializer, value)

    private fun <T> encodeList(serializer: KSerializer<T>, values: List<T>): JsonElement =
        encode(ListSerializer(serializer), values)

    private suspend fun dispatch(method: String, args: JsonArray): JsonElement? {
        val handler = handlers[method]
            ?: throw RpcException(method, "unknown method: $method")
        return handler(args)
    }

    private val handlers: Map<String, suspend (JsonArray) -> JsonElement?> = mapOf(
        RpcMethods.SERVER_PERMISSIONS to { _ ->
            encode(PermissionsView.serializer(), permissions)
        },
        RpcMethods.CanvasService.LIST_PROJECTS to { _ ->
            encodeList(CanvasProject.serializer(), locked { projects.toList() })
        },
        RpcMethods.WorkspaceService.GET_RECENT_REPOS to { _ ->
            encodeList(RecentRepo.serializer(), MockDemoFixtures.recentRepos())
        },
        RpcMethods.ServerInfoService.BROWSE_DIRECTORIES to { args ->
            encode(ServerDirBrowseResult.serializer(), MockDemoFixtures.browseDirectories(argString(args, 0)))
        },
        RpcMethods.ChatService.LIST_PROJECT_SESSIONS to { args ->
            encodeList(ACPSession.serializer(), projectSessionsFor(argString(args, 0)))
        },
        RpcMethods.ChatService.LIST_ACTIVE_SESSIONS to { _ ->
            encodeList(ActiveChatSession.serializer(), activeSessionsSnapshot())
        },
        RpcMethods.ChatService.ACP_DISCOVERY to { _ ->
            encodeList(ProviderDiscovery.serializer(), providers)
        },
        RpcMethods.ChatService.LIST_MODELS to { args ->
            encodeList(ProviderModel.serializer(), modelsFor(argString(args, 0)))
        },
        RpcMethods.ChatService.HISTORY to { args ->
            encodeList(ChatMessage.serializer(), historyFor(argString(args, 0), argInt(args, 1)))
        },
        RpcMethods.ChatService.ACTIVE_TURN to { args ->
            encode(ActiveChatTurn.serializer(), activeTurnFor(argString(args, 0)))
        },
        RpcMethods.ChatService.LIST_QUEUE to { args ->
            encode(CanvasChatQueueEvent.serializer(), queueSnapshot(argString(args, 0)))
        },
        RpcMethods.ChatService.READ_HTML_RENDER to { args ->
            encode(
                CanvasChatHTMLRender.serializer(),
                readHtmlRender(argString(args, 0), argString(args, 1)),
            )
        },
        RpcMethods.ChatService.LIST_ARTIFACTS to { args ->
            encodeList(CanvasChatArtifact.serializer(), listArtifacts(argString(args, 0)))
        },
        RpcMethods.ChatService.READ_ARTIFACT to { args ->
            encode(
                RepoFileContent.serializer(),
                readArtifact(argString(args, 0), argString(args, 1)),
            )
        },
        RpcMethods.ChatService.READ_ARTIFACT_BINARY to { args ->
            encode(
                RepoBinaryContent.serializer(),
                readArtifactBinary(argString(args, 0), argString(args, 1)),
            )
        },
        RpcMethods.ChatService.ENSURE_PROJECT_BOARD to { args ->
            encode(CanvasBoard.serializer(), ensureBoard(argString(args, 0)))
        },
        RpcMethods.ChatService.START_WITH_OPTIONS to { args ->
            encode(ACPSession.serializer(), startSession(args))
        },
        RpcMethods.ChatService.SEND_STREAM to { args ->
            encode(ChatSendResult.serializer(), streamTurn(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.SEND to { args ->
            encode(ChatSendResult.serializer(), streamTurn(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.ENQUEUE to { args ->
            encode(ChatQueueItem.serializer(), enqueueSession(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.REMOVE_QUEUED to { args ->
            removeQueuedItem(argString(args, 0), argString(args, 1))
            null
        },
        RpcMethods.ChatService.STEER_DIRECT to { args ->
            encode(SteerOutcome.serializer(), steerSession(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.STEER to { args ->
            encode(SteerOutcome.serializer(), steerSession(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.RESUME_QUEUE to { args ->
            resumeQueue(argString(args, 0))
            null
        },
        RpcMethods.ChatService.INTERRUPT to { args ->
            interruptSession(argString(args, 0))
            null
        },
        RpcMethods.ChatService.CANCEL to { args ->
            interruptSession(argString(args, 0))
            null
        },
        RpcMethods.ChatService.REPLY_PERMISSION to { args ->
            completePermission(argString(args, 1), argString(args, 2))
            null
        },
        RpcMethods.ChatService.REPLY_QUESTION to { args ->
            completeQuestion(argString(args, 1), argString(args, 2))
            null
        },
        RpcMethods.ChatService.REJECT_QUESTION to { args ->
            completeQuestion(argString(args, 1), PROMPT_REJECTED)
            null
        },
        RpcMethods.ChatService.RENAME to { args ->
            encode(ACPSession.serializer(), renameSession(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.ARCHIVE to { args ->
            encode(ACPSession.serializer(), archiveSession(argString(args, 0), argBool(args, 1)))
        },
        RpcMethods.ChatService.CLOSE to { args ->
            encode(ACPSession.serializer(), closeSession(argString(args, 0)))
        },
        RpcMethods.ChatService.FORK to { args ->
            encode(ACPSession.serializer(), forkSession(argString(args, 0), argString(args, 1)))
        },
        RpcMethods.ChatService.COMPACT to { args ->
            encode(ACPSession.serializer(), compactSession(argString(args, 0)))
        },
        RpcMethods.ChatService.SET_PROVIDER to { args ->
            val sessionId = argString(args, 0)
            val provider = argString(args, 1)
            val model = argString(args, 2)
            encode(
                ACPSession.serializer(),
                updateSession(sessionId) { it.copy(provider = provider, model = model) },
            )
        },
        RpcMethods.ChatService.SET_THINKING to { args ->
            val sessionId = argString(args, 0)
            val level = argString(args, 1)
            encode(
                ACPSession.serializer(),
                updateSession(sessionId) { it.copy(thinkingLevel = level) },
            )
        },
        RpcMethods.ChatService.SET_AGENT to { args ->
            val sessionId = argString(args, 0)
            val agent = argString(args, 1)
            encode(
                ACPSession.serializer(),
                updateSession(sessionId) { it.copy(agent = agent) },
            )
        },
        RpcMethods.ChatService.SET_ACCESS_MODE to { args ->
            val sessionId = argString(args, 0)
            val mode = argString(args, 1)
            encode(
                ACPSession.serializer(),
                updateSession(sessionId) { it.copy(accessMode = mode) },
            )
        },
    )

    private class TurnState(
        val turnId: String,
        val sessionId: String,
        val startedAt: String,
    ) {
        val patches: MutableList<PatchEvent> = mutableListOf()
        val steered: MutableList<String> = mutableListOf()
        val interruptSignal: CompletableDeferred<Unit> = CompletableDeferred()

        @Volatile
        var interrupted: Boolean = false

        @Volatile
        var promptReply: CompletableDeferred<String>? = null

        @Volatile
        var promptId: String? = null
    }

    private companion object {
        const val DEFAULT_STEP_DELAY_MS = 60L
        const val EVENT_BUFFER_CAPACITY = 256
        const val RESYNC_BUFFER_CAPACITY = 4
        const val BOOT_ID = "mock-boot"
        const val CHECK_COMMAND = "./gradlew testDebugUnitTest"
        const val INTERRUPTED_TEXT = "_Turn interrupted._"
        const val PROMPT_INTERRUPTED = "__interrupted__"
        const val PROMPT_REJECTED = "reject"
        const val TITLE_LIMIT = 42
        const val TOOL_DURATION_MS = 1_284
        val WHITESPACE_REGEX = Regex("\\s+")
        val DEMO_RENDER_KEYWORDS = listOf("render", "chart", "visual", "graph")
    }
}
