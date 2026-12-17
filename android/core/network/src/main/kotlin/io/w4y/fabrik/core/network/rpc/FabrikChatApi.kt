package io.w4y.fabrik.core.network.rpc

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
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import io.w4y.fabrik.core.protocol.RootRepoDiscovery
import io.w4y.fabrik.core.protocol.RpcMethods
import io.w4y.fabrik.core.protocol.ServerDirBrowseResult
import io.w4y.fabrik.core.protocol.ServerDirEntry
import io.w4y.fabrik.core.protocol.ServerInfo
import io.w4y.fabrik.core.protocol.ThreadWorktreeInfo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.serialization.KSerializer
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import java.time.Instant
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException
import java.util.Locale

/**
 * Strongly typed facade over [FabrikRemoteSession] covering every RPC the chat and environment
 * features need.
 *
 * The two mobile-oriented call methods (`ChatService.EnsureProjectBoard` and
 * `ChatService.ListProjectSessions`) transparently fall back to the older Canvas/Chat RPCs when a
 * server rejects them with `unknown method`.
 */
@Suppress("TooManyFunctions")
class FabrikChatApi(private val session: FabrikRemoteSession) {
    // ---- Projects and boards ----

    suspend fun listProjects(): List<CanvasProject> = session.call(
        RpcMethods.CanvasService.LIST_PROJECTS,
        jsonArgs(),
        listSerializer(CanvasProject.serializer()),
    )

    /**
     * Returns the project repos shown in the desktop GUI's workspace list
     * (`WorkspaceService.GetRecentRepos`). Servers filter this to the device's allowed repos.
     */
    suspend fun listRecentRepos(): List<RecentRepo> = session.call(
        RpcMethods.WorkspaceService.GET_RECENT_REPOS,
        jsonArgs(),
        listSerializer(RecentRepo.serializer()),
    )

    /** Lists subdirectories of [dir] under the server's shared roots (`ServerInfoService.BrowseDirectories`). */
    suspend fun browseDirectories(
        dir: String = "",
        showHidden: Boolean = false,
    ): ServerDirBrowseResult = session.call(
        RpcMethods.ServerInfoService.BROWSE_DIRECTORIES,
        jsonArgs(dir, showHidden),
        ServerDirBrowseResult.serializer(),
    )

    /**
     * Lists top-level repos under the server's shared roots. Returns an empty list on any failure,
     * so older servers keep working.
     */
    suspend fun discoverRootRepos(): List<RecentRepo> = discoverRootReposWithContainers().repos

    /**
     * Lists top-level repos under the server's shared roots and marks the roots that only act as
     * containers for discovered child projects. Single-root servers list the root's children
     * (preferring Git repos and `.fabrik` projects, then plain child folders); multi-root servers
     * keep roots that are Git repos themselves instead of probing their children. Returns an empty
     * discovery on any failure, so older servers keep working.
     */
    @Suppress("TooGenericExceptionCaught")
    suspend fun discoverRootReposWithContainers(): RootRepoDiscovery = try {
        val listing = browseDirectories("", false)
        if (listing.currentDir.isBlank()) {
            discoverMultiRootRepos(listing)
        } else {
            discoverSingleRootRepos(listing)
        }
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        RootRepoDiscovery()
    }

    private fun discoverSingleRootRepos(listing: ServerDirBrowseResult): RootRepoDiscovery {
        val root = listing.currentDir.trim()
        if (root.isEmpty()) return RootRepoDiscovery()
        val children = selectProjectEntries(listing.entries)
        if (children.isNotEmpty()) {
            return RootRepoDiscovery(
                repos = dedupeRootRepos(children),
                containerRoots = dedupeContainerRoots(listOf(root)),
            )
        }
        val rootEntry = ServerDirEntry(path = root, name = repoDisplayName(root))
        return RootRepoDiscovery(repos = dedupeRootRepos(listOf(rootEntry)))
    }

    private suspend fun discoverMultiRootRepos(listing: ServerDirBrowseResult): RootRepoDiscovery {
        val rootEntries = multiRootEntries(listing)
        val parts = coroutineScope {
            rootEntries.map { entry -> async { discoverMultiRootEntry(entry) } }.awaitAll()
        }
        return RootRepoDiscovery(
            repos = dedupeRootRepos(parts.flatMap { it.repos }),
            containerRoots = dedupeContainerRoots(parts.flatMap { it.containerRoots }),
        )
    }

    private fun multiRootEntries(listing: ServerDirBrowseResult): List<ServerDirEntry> {
        val entries = listing.entries.filter { it.path.isNotBlank() }
        if (entries.isNotEmpty()) return entries.distinctBy { repoPathDedupeKey(it.path) }
        return listing.roots
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .distinct()
            .take(MAX_ROOT_PROBES)
            .map { root -> ServerDirEntry(path = root, name = repoDisplayName(root)) }
    }

    @Suppress("TooGenericExceptionCaught")
    private suspend fun discoverMultiRootEntry(entry: ServerDirEntry): RootRepoPart {
        if (entry.isGitRepo || entry.hasFabrik) {
            return RootRepoPart(listOf(entry), emptyList())
        }
        val root = entry.path.trim()
        if (root.isEmpty()) return RootRepoPart(emptyList(), emptyList())
        return try {
            val children = selectProjectEntries(browseDirectories(root, false).entries)
            if (children.isNotEmpty()) {
                RootRepoPart(children, listOf(root))
            } else {
                RootRepoPart(listOf(entry), listOf(root))
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            RootRepoPart(emptyList(), emptyList())
        }
    }

    /** Prefers Git repos and `.fabrik` projects; falls back to plain non-noise child folders. */
    private fun selectProjectEntries(entries: List<ServerDirEntry>): List<ServerDirEntry> {
        val candidates = entries.filter { entry ->
            val path = entry.path.trim()
            if (path.isEmpty()) return@filter false
            val name = entryName(entry)
            !name.startsWith(".") && !isNonProjectDir(name)
        }
        val projects = candidates.filter { it.isGitRepo || it.hasFabrik }
        return projects.ifEmpty { candidates }
    }

    private fun entryName(entry: ServerDirEntry): String {
        val name = entry.name.trim()
        return if (name.isEmpty()) repoDisplayName(entry.path) else name
    }

    private fun isNonProjectDir(name: String): Boolean =
        NON_PROJECT_DIR_NAMES.any { it.equals(name, ignoreCase = true) }

    private fun dedupeContainerRoots(paths: List<String>): Set<String> {
        val seen = HashSet<String>()
        val roots = LinkedHashSet<String>()
        for (raw in paths) {
            val normalized = normalizeRepoPath(raw)
            val key = repoPathDedupeKey(normalized)
            if (key.isEmpty() || !seen.add(key)) continue
            roots += normalized
        }
        return roots
    }

    private data class RootRepoPart(
        val repos: List<ServerDirEntry>,
        val containerRoots: List<String>,
    )

    private fun dedupeRootRepos(entries: List<ServerDirEntry>): List<RecentRepo> {
        val seen = HashSet<String>()
        val repos = ArrayList<RecentRepo>(entries.size)
        for (entry in entries) {
            val path = entry.path.trim()
            val key = repoPathDedupeKey(path)
            if (key.isEmpty() || !seen.add(key)) continue
            val name = entry.name.trim().ifBlank { repoDisplayName(path) }
            repos += RecentRepo(path = path, name = name, parent = repoParent(path))
        }
        return repos
    }

    private fun repoPathDedupeKey(path: String): String {
        val normalized = normalizeRepoPath(path)
        if (normalized.isEmpty()) return ""
        val unc = normalized.startsWith("//")
        val drive = normalized.length >= 2 && normalized[0].isLetter() && normalized[1] == ':'
        return if (unc || drive) normalized.lowercase(Locale.ROOT) else normalized
    }

    private fun repoDisplayName(path: String): String =
        normalizeRepoPath(path).substringAfterLast('/').ifBlank { path }

    private fun repoParent(path: String): String {
        val normalized = normalizeRepoPath(path)
        val slash = normalized.lastIndexOf('/')
        return if (slash <= 0) "" else normalized.substring(0, slash)
    }

    /** Creates a canvas project linked to [repoPath] (mirrors the desktop GUI's new-project flow). */
    suspend fun createProject(title: String, repoPath: String): CanvasProject = session.call(
        RpcMethods.CanvasService.CREATE_PROJECT,
        jsonArgs(title, repoPath),
        CanvasProject.serializer(),
    )

    suspend fun listBoards(projectId: String): List<CanvasBoard> = session.call(
        RpcMethods.CanvasService.LIST_BOARDS,
        jsonArgs(projectId),
        listSerializer(CanvasBoard.serializer()),
    )

    suspend fun createBoard(projectId: String, title: String): CanvasBoard = session.call(
        RpcMethods.CanvasService.CREATE_BOARD,
        jsonArgs(projectId, title),
        CanvasBoard.serializer(),
    )

    /**
     * Lists project files matching a composer `@` query
     * (`CanvasService.ListProjectFiles(boardID, repoPath, query, limit)`).
     */
    suspend fun listProjectFiles(
        boardId: String,
        repoPath: String,
        query: String = "",
        limit: Int = 24,
    ): List<CanvasProjectFile> = session.call(
        RpcMethods.CanvasService.LIST_PROJECT_FILES,
        jsonArgs(boardId, repoPath, query, limit),
        listSerializer(CanvasProjectFile.serializer()),
    )

    /**
     * Resolves the project linked to [repoPath] and returns its board, creating the default
     * `Main` board when the project has none. Falls back to `ListProjects` + `ListBoards` +
     * `CreateBoard("Main")` when the server does not know `ChatService.EnsureProjectBoard`.
     */
    suspend fun ensureProjectBoard(repoPath: String): CanvasBoard {
        return try {
            session.call(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                jsonArgs(repoPath),
                CanvasBoard.serializer(),
            )
        } catch (e: RpcException) {
            if (!e.isUnknownMethod) throw e
            ensureProjectBoardLegacy(repoPath)
        }
    }

    /**
     * Returns every non-archived chat session of the project linked to [repoPath], newest
     * activity first. Falls back to `ListProjects` + `ListBoards` + `ListSessions` when the
     * server does not know `ChatService.ListProjectSessions`.
     */
    suspend fun listProjectSessions(repoPath: String): List<ACPSession> {
        return try {
            session.call(
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
                jsonArgs(repoPath),
                listSerializer(ACPSession.serializer()),
            )
        } catch (e: RpcException) {
            if (!e.isUnknownMethod) throw e
            listProjectSessionsLegacy(repoPath)
        }
    }

    // ---- Sessions ----

    suspend fun listActiveSessions(): List<ActiveChatSession> = session.call(
        RpcMethods.ChatService.LIST_ACTIVE_SESSIONS,
        jsonArgs(),
        listSerializer(ActiveChatSession.serializer()),
    )

    suspend fun listSessions(boardId: String): List<ACPSession> = session.call(
        RpcMethods.ChatService.LIST_SESSIONS,
        jsonArgs(boardId),
        listSerializer(ACPSession.serializer()),
    )

    suspend fun getSession(sessionId: String): ACPSession = session.call(
        RpcMethods.ChatService.GET_SESSION,
        jsonArgs(sessionId),
        ACPSession.serializer(),
    )

    suspend fun startSession(
        boardId: String,
        provider: String,
        model: String,
        scopeJson: String = "{}",
        agent: String = "",
        thinkingLevel: String = "",
        accessMode: String = "",
    ): ACPSession = session.call(
        RpcMethods.ChatService.START_WITH_OPTIONS,
        jsonArgs(boardId, provider, model, scopeJson, agent, thinkingLevel, accessMode),
        ACPSession.serializer(),
    )

    suspend fun renameSession(sessionId: String, title: String): ACPSession = session.call(
        RpcMethods.ChatService.RENAME,
        jsonArgs(sessionId, title),
        ACPSession.serializer(),
    )

    suspend fun archiveSession(sessionId: String, archived: Boolean = true): ACPSession = session.call(
        RpcMethods.ChatService.ARCHIVE,
        jsonArgs(sessionId, archived),
        ACPSession.serializer(),
    )

    suspend fun closeSession(sessionId: String): ACPSession = session.call(
        RpcMethods.ChatService.CLOSE,
        jsonArgs(sessionId),
        ACPSession.serializer(),
    )

    suspend fun forkSession(sessionId: String, messageId: String = ""): ACPSession = session.call(
        RpcMethods.ChatService.FORK,
        jsonArgs(sessionId, messageId),
        ACPSession.serializer(),
    )

    suspend fun compactSession(sessionId: String): ACPSession = session.call(
        RpcMethods.ChatService.COMPACT,
        jsonArgs(sessionId),
        ACPSession.serializer(),
    )

    /** Compacts [sessionId] with the user's focus instructions (`CompactWithInstructions`). */
    suspend fun compactWithInstructions(sessionId: String, instructions: String): ACPSession = session.call(
        RpcMethods.ChatService.COMPACT_WITH_INSTRUCTIONS,
        jsonArgs(sessionId, instructions),
        ACPSession.serializer(),
    )

    /** Creates an isolated git worktree for the thread (`CreateWorktree(boardID, sessionID, slug)`). */
    suspend fun createWorktree(
        boardId: String,
        sessionId: String,
        slug: String = "",
    ): ThreadWorktreeInfo = session.call(
        RpcMethods.ChatService.CREATE_WORKTREE,
        jsonArgs(boardId, sessionId, slug),
        ThreadWorktreeInfo.serializer(),
    )

    /** Resolves the session's skills and MCP state (`GetSessionTools(sessionID, repoPath)`). */
    suspend fun getSessionTools(sessionId: String, repoPath: String): ChatSessionToolsState = session.call(
        RpcMethods.ChatService.GET_SESSION_TOOLS,
        jsonArgs(sessionId, repoPath),
        ChatSessionToolsState.serializer(),
    )

    // ---- Chat stream and queue ----

    suspend fun history(sessionId: String, limit: Int = 50): List<ChatMessage> = session.call(
        RpcMethods.ChatService.HISTORY,
        jsonArgs(sessionId, limit),
        listSerializer(ChatMessage.serializer()),
    )

    suspend fun activeTurn(sessionId: String): ActiveChatTurn = session.call(
        RpcMethods.ChatService.ACTIVE_TURN,
        jsonArgs(sessionId),
        ActiveChatTurn.serializer(),
    )

    // ---- Renderings and artifacts ----

    suspend fun readHtmlRender(sessionId: String, renderId: String): CanvasChatHTMLRender = session.call(
        RpcMethods.ChatService.READ_HTML_RENDER,
        jsonArgs(sessionId, renderId),
        CanvasChatHTMLRender.serializer(),
    )

    suspend fun listArtifacts(sessionId: String): List<CanvasChatArtifact> = session.call(
        RpcMethods.ChatService.LIST_ARTIFACTS,
        jsonArgs(sessionId),
        listSerializer(CanvasChatArtifact.serializer()),
    )

    suspend fun readArtifact(sessionId: String, artifactId: String): RepoFileContent = session.call(
        RpcMethods.ChatService.READ_ARTIFACT,
        jsonArgs(sessionId, artifactId),
        RepoFileContent.serializer(),
    )

    suspend fun readArtifactBinary(sessionId: String, artifactId: String): RepoBinaryContent = session.call(
        RpcMethods.ChatService.READ_ARTIFACT_BINARY,
        jsonArgs(sessionId, artifactId),
        RepoBinaryContent.serializer(),
    )

    suspend fun sendStream(sessionId: String, message: String): ChatSendResult = session.call(
        RpcMethods.ChatService.SEND_STREAM,
        jsonArgs(sessionId, message),
        ChatSendResult.serializer(),
    )

    /**
     * Streams a turn with attachments (`SendStreamWithAttachments(sessionID, message, attachmentsJSON)`).
     * [attachmentsJson] is the JSON array from `ChatAttachments.encodeJson`.
     */
    suspend fun sendStreamWithAttachments(
        sessionId: String,
        message: String,
        attachmentsJson: String,
    ): ChatSendResult = session.call(
        RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS,
        jsonArgs(sessionId, message, attachmentsJson),
        ChatSendResult.serializer(),
    )

    suspend fun interrupt(sessionId: String) {
        callUnit(RpcMethods.ChatService.INTERRUPT, jsonArgs(sessionId))
    }

    suspend fun cancel(sessionId: String) {
        callUnit(RpcMethods.ChatService.CANCEL, jsonArgs(sessionId))
    }

    suspend fun listQueue(sessionId: String): CanvasChatQueueEvent = session.call(
        RpcMethods.ChatService.LIST_QUEUE,
        jsonArgs(sessionId),
        CanvasChatQueueEvent.serializer(),
    )

    suspend fun enqueue(
        sessionId: String,
        message: String,
        attachmentsJson: String = "[]",
    ): ChatQueueItem = session.call(
        RpcMethods.ChatService.ENQUEUE,
        jsonArgs(sessionId, message, attachmentsJson),
        ChatQueueItem.serializer(),
    )

    suspend fun removeQueued(sessionId: String, queueId: String) {
        callUnit(RpcMethods.ChatService.REMOVE_QUEUED, jsonArgs(sessionId, queueId))
    }

    /** Rewrites a queued message body, keeping its queue position (`EditQueued`). */
    suspend fun editQueued(sessionId: String, queueId: String, body: String): ChatQueueItem = session.call(
        RpcMethods.ChatService.EDIT_QUEUED,
        jsonArgs(sessionId, queueId, body),
        ChatQueueItem.serializer(),
    )

    /**
     * Moves [queueId] before [beforeQueueId], or to the end when [beforeQueueId] is empty
     * (Go `ReorderQueued(sessionID, queueID, beforeQueueID)`).
     */
    suspend fun reorderQueued(sessionId: String, queueId: String, beforeQueueId: String = "") {
        callUnit(RpcMethods.ChatService.REORDER_QUEUED, jsonArgs(sessionId, queueId, beforeQueueId))
    }

    /** Moves a queued message to the head and interrupts the running turn (Go `Steer(sessionID, queueID)`). */
    suspend fun steerQueued(sessionId: String, queueId: String) {
        callUnit(RpcMethods.ChatService.STEER, jsonArgs(sessionId, queueId))
    }

    suspend fun steerDirect(
        sessionId: String,
        message: String,
        attachmentsJson: String = "[]",
    ): SteerOutcome {
        return try {
            session.call(
                RpcMethods.ChatService.STEER_DIRECT,
                jsonArgs(sessionId, message, attachmentsJson),
                SteerOutcome.serializer(),
            )
        } catch (e: RpcException) {
            if (!e.isUnknownMethod) throw e
            steerDirectLegacy(sessionId, message, attachmentsJson)
        }
    }

    private suspend fun steerDirectLegacy(
        sessionId: String,
        message: String,
        attachmentsJson: String,
    ): SteerOutcome {
        val item = enqueue(sessionId, message, attachmentsJson)
        callUnit(RpcMethods.ChatService.STEER, jsonArgs(sessionId, item.id))
        return SteerOutcome(mode = STEER_FALLBACK_MODE, startNow = false)
    }

    suspend fun resumeQueue(sessionId: String) {
        callUnit(RpcMethods.ChatService.RESUME_QUEUE, jsonArgs(sessionId))
    }

    // ---- Providers, models and session settings ----

    suspend fun acpDiscovery(): List<ProviderDiscovery> = session.call(
        RpcMethods.ChatService.ACP_DISCOVERY,
        jsonArgs(),
        listSerializer(ProviderDiscovery.serializer()),
    )

    suspend fun listModels(provider: String): List<ProviderModel> = session.call(
        RpcMethods.ChatService.LIST_MODELS,
        jsonArgs(provider),
        listSerializer(ProviderModel.serializer()),
    )

    suspend fun setProvider(sessionId: String, provider: String, model: String): ACPSession = session.call(
        RpcMethods.ChatService.SET_PROVIDER,
        jsonArgs(sessionId, provider, model),
        ACPSession.serializer(),
    )

    suspend fun setThinking(sessionId: String, thinkingLevel: String): ACPSession = session.call(
        RpcMethods.ChatService.SET_THINKING,
        jsonArgs(sessionId, thinkingLevel),
        ACPSession.serializer(),
    )

    suspend fun setAgent(sessionId: String, agent: String): ACPSession = session.call(
        RpcMethods.ChatService.SET_AGENT,
        jsonArgs(sessionId, agent),
        ACPSession.serializer(),
    )

    suspend fun setAccessMode(sessionId: String, accessMode: String): ACPSession = session.call(
        RpcMethods.ChatService.SET_ACCESS_MODE,
        jsonArgs(sessionId, accessMode),
        ACPSession.serializer(),
    )

    // ---- Interactive prompts ----

    suspend fun replyPermission(
        sessionId: String,
        requestId: String,
        decision: String,
        message: String = "",
    ) {
        callUnit(
            RpcMethods.ChatService.REPLY_PERMISSION,
            jsonArgs(sessionId, requestId, decision, message),
        )
    }

    suspend fun replyQuestion(sessionId: String, formId: String, answerJson: String) {
        callUnit(
            RpcMethods.ChatService.REPLY_QUESTION,
            jsonArgs(sessionId, formId, answerJson),
        )
    }

    suspend fun rejectQuestion(sessionId: String, formId: String) {
        callUnit(RpcMethods.ChatService.REJECT_QUESTION, jsonArgs(sessionId, formId))
    }

    /** Lists pending prompts forwarded into [sessionId] (`ChatService.ListForwardedPrompts`). */
    suspend fun listForwardedPrompts(boardId: String, sessionId: String): List<ForwardedPromptDto> = session.call(
        RpcMethods.ChatService.LIST_FORWARDED_PROMPTS,
        jsonArgs(boardId, sessionId),
        listSerializer(ForwardedPromptDto.serializer()),
    )

    /** Replies to a forwarded permission prompt with `once`, `always` or `reject`. */
    suspend fun replyForwardedPermission(
        boardId: String,
        sessionId: String,
        requestId: String,
        outcome: String,
    ) {
        callUnit(
            RpcMethods.ChatService.REPLY_FORWARDED_PERMISSION,
            jsonArgs(boardId, sessionId, requestId, outcome),
        )
    }

    // ---- Server ----

    suspend fun serverInfo(): ServerInfo = session.call(
        RpcMethods.ServerInfoService.INFO,
        jsonArgs(),
        ServerInfo.serializer(),
    )

    suspend fun permissions(): PermissionsView = session.call(
        RpcMethods.SERVER_PERMISSIONS,
        jsonArgs(),
        PermissionsView.serializer(),
    )

    /**
     * Revokes this device's own token. The server closes the socket with a `bye revoked` frame
     * instead of sending a result, so a connection-closed failure is expected and treated as
     * success.
     */
    suspend fun revokeSelf() {
        try {
            session.callJson(RpcMethods.SERVER_REVOKE_SELF, jsonArgs())
        } catch (e: RpcException) {
            if (!isExpectedRevokeClose(e)) throw e
        }
    }

    private suspend fun callUnit(method: String, args: JsonArray) {
        session.callJson(method, args)
    }

    private suspend fun ensureProjectBoardLegacy(repoPath: String): CanvasBoard {
        val project = findProject(repoPath) ?: createProjectForRepo(repoPath)
        val boards = listBoards(project.id)
        return boards.firstOrNull() ?: createBoard(project.id, DEFAULT_BOARD_TITLE)
    }

    /**
     * Mirrors the desktop GUI: a GUI project that has no canvas row yet gets one on first chat,
     * so the mobile `+` works for every project the GUI lists.
     */
    private suspend fun createProjectForRepo(repoPath: String): CanvasProject {
        val trimmed = repoPath.trim()
        val title = normalizeRepoPath(trimmed).substringAfterLast('/').ifBlank { trimmed }
        return createProject(title, trimmed)
    }

    private suspend fun listProjectSessionsLegacy(repoPath: String): List<ACPSession> {
        val project = findProject(repoPath) ?: return emptyList()
        val sessions = mutableListOf<ACPSession>()
        for (board in listBoards(project.id)) {
            sessions += listSessions(board.id).filter { it.archivedAt.isBlank() }
        }
        return sessions.sortedWith(Comparator { first, second -> compareSessionsNewestFirst(first, second) })
    }

    private suspend fun findProject(repoPath: String): CanvasProject? {
        val target = normalizeRepoPath(repoPath)
        if (target.isEmpty()) return null
        val projects = listProjects()
        val exact = projects.firstOrNull { project ->
            project.repoPath?.let { normalizeRepoPath(it) == target } == true
        }
        if (exact != null) return exact
        return projects.firstOrNull { project ->
            project.repoPath?.let { normalizeRepoPath(it).equals(target, ignoreCase = true) } == true
        }
    }

    private fun normalizeRepoPath(path: String): String =
        path.trim().replace('\\', '/').trimEnd('/')

    private fun compareSessionsNewestFirst(first: ACPSession, second: ACPSession): Int {
        val firstTime = activityInstant(first)
        val secondTime = activityInstant(second)
        val timeOrder = if (firstTime != null && secondTime != null) {
            secondTime.compareTo(firstTime)
        } else {
            activityFallback(second).compareTo(activityFallback(first))
        }
        if (timeOrder != 0) return timeOrder
        val createdOrder = compareTimestampsDescending(first.createdAt, second.createdAt)
        return if (createdOrder != 0) createdOrder else second.id.compareTo(first.id)
    }

    private fun activityInstant(session: ACPSession): Instant? =
        listOf(session.lastTurnAt, session.lastMessageAt, session.createdAt)
            .mapNotNull(::parseInstant)
            .maxOrNull()

    private fun activityFallback(session: ACPSession): String =
        listOf(session.lastTurnAt, session.lastMessageAt, session.createdAt)
            .map { it.trim() }
            .maxOrNull()
            .orEmpty()

    private fun compareTimestampsDescending(first: String, second: String): Int {
        val firstTime = parseInstant(first)
        val secondTime = parseInstant(second)
        return if (firstTime != null && secondTime != null) {
            secondTime.compareTo(firstTime)
        } else {
            second.trim().compareTo(first.trim())
        }
    }

    private fun parseInstant(raw: String): Instant? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        return try {
            Instant.parse(trimmed)
        } catch (_: DateTimeParseException) {
            try {
                OffsetDateTime.parse(trimmed).toInstant()
            } catch (_: DateTimeParseException) {
                null
            }
        }
    }

    private fun isExpectedRevokeClose(error: RpcException): Boolean {
        val text = error.message.lowercase(Locale.ROOT)
        return REVOKE_CLOSE_HINTS.any { text.contains(it) }
    }

    private fun jsonArgs(vararg values: Any?): JsonArray = JsonArray(values.map(::toJsonElement))

    private fun toJsonElement(value: Any?): JsonElement = when (value) {
        null -> JsonNull
        is JsonElement -> value
        is String -> JsonPrimitive(value)
        is Number -> JsonPrimitive(value)
        is Boolean -> JsonPrimitive(value)
        else -> JsonPrimitive(value.toString())
    }

    private fun <T> listSerializer(serializer: KSerializer<T>): KSerializer<List<T>> = ListSerializer(serializer)

    private companion object {
        const val DEFAULT_BOARD_TITLE = "Main"
        const val STEER_FALLBACK_MODE = "queued"
        const val MAX_ROOT_PROBES = 16
        val NON_PROJECT_DIR_NAMES = setOf(
            "node_modules",
            "dist",
            "build",
            "target",
            "vendor",
            "__pycache__",
            "tmp",
        )
        val REVOKE_CLOSE_HINTS = listOf("connection lost", "revoked", "closed", "disconnected")
    }
}
