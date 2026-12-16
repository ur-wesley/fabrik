package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.HISTORY_PAGE_SIZE
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.chat.reducer.ChatReducer
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.firstOrNull
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.supervisorScope
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Imperative shell around [ChatReducer]: owns subscriptions, RPC side effects, per-thread send/queue
 * serialization and generation-guarded reconciliation.
 *
 * Every state change goes through [ChatReducer.reduce], so transitions stay deterministic and
 * unit-testable. All coroutines run in a child supervisor job of [scope]; call [close] to cancel them.
 */
@Suppress("TooManyFunctions")
class ChatController(
    private val gateway: ChatGateway,
    scope: CoroutineScope,
) {
    private val controllerJob = SupervisorJob(scope.coroutineContext[Job])
    private val controllerScope = CoroutineScope(scope.coroutineContext + controllerJob)

    private val _state = MutableStateFlow(ChatWorkspaceState())

    /** The current workspace state. */
    val state: StateFlow<ChatWorkspaceState> = _state.asStateFlow()

    private var environmentJob: Job? = null
    private var refreshJob: Job? = null
    private val eventBufferLock = Any()
    private var bufferGeneration: Long = -1
    private var bufferingSessionId: String? = null
    private val bufferedEvents = mutableListOf<FabrikEvent>()
    private val sendMutexes = ConcurrentHashMap<String, Mutex>()
    private val queueMutexes = ConcurrentHashMap<String, Mutex>()

    @Volatile
    private var threadSync: ThreadSync? = null

    private val workspaceLoader = WorkspaceLoader(
        gateway = gateway,
        currentState = { state.value },
        dispatch = ::dispatch,
        isCurrent = ::isCurrent,
    )

    /** Binds the controller to an environment, resets state and starts loading workspace data. */
    fun bindEnvironment(environmentId: String, environmentName: String? = null) {
        environmentJob?.cancel()
        refreshJob?.cancel()
        synchronized(eventBufferLock) {
            resetSelection()
            dispatch(ChatAction.SwitchEnvironment(environmentId, environmentName))
        }
        val gen = state.value.connectionGeneration
        environmentJob = controllerScope.launch {
            supervisorScope {
                launch { collectEvents(gen) }
                launch { collectResync(gen) }
                launch { collectConnection(gen) }
                launch { collectPermissions(gen) }
                if (gateway.connectionState.firstOrNull() == true) {
                    launch { workspaceLoader.load(gen) }
                }
            }
        }
    }

    /** Selects a thread and loads its history, active turn and queue in parallel, buffering live events. */
    fun selectSession(sessionId: String?, session: ACPSession? = null) {
        val gen = currentGeneration()
        synchronized(eventBufferLock) {
            if (!isCurrent(gen)) return
            val resolved = sessionId?.let(::findSession) ?: session
            resetSelection()
            dispatch(ChatAction.SelectSession(sessionId, resolved))
            if (sessionId == null) return
            bufferingSessionId = sessionId
            bufferGeneration = gen
            // A second visit to the same session owns independent reads and refresh serialization.
            val job = SupervisorJob(controllerJob)
            val reads = CoroutineScope(controllerScope.coroutineContext + job)
            val sync = ThreadSync(
                gateway = gateway,
                scope = reads,
                currentState = { state.value },
                dispatch = { action ->
                    synchronized(eventBufferLock) {
                        if (job.isActive && isCurrent(gen) && state.value.selectedSessionId == sessionId) {
                            dispatch(action)
                        }
                    }
                },
                isCurrent = { job.isActive && it == gen && isCurrent(gen) },
            )
            threadSync = sync
            reads.launch { loadSelectedSnapshot(sync, gen, sessionId, resolved) }
        }
    }

    /** Loads the next older page of history for the selected thread. */
    fun loadOlderHistory() {
        val gen = currentGeneration()
        val sync = threadSync ?: return
        val snapshot = state.value
        val thread = snapshot.thread ?: return
        val selected = thread.session.id
        if (!isCurrent(gen) || snapshot.selectedSessionId != selected) return
        if (thread.isLoadingHistory || !thread.canLoadMore) return
        val requestedLimit = thread.historyLimit + HISTORY_PAGE_SIZE
        sync.scope.launch { sync.loadOlder(gen, selected, requestedLimit) }
    }

    /** Ensures the project board, starts a new chat session with the given options, and selects it. */
    fun createNewChat(
        repoPath: String,
        provider: String,
        model: String,
        agent: String = "",
        thinkingLevel: String = "",
        accessMode: String = "",
    ) {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        if (!state.value.canChat) {
            dispatch(ChatAction.ErrorBanner("Chat permission is required"))
            return
        }
        controllerScope.launch {
            val boardResult = safeCall { gateway.ensureProjectBoard(repoPath) }
            if (!isCurrent(gen)) return@launch
            val board = boardResult.getOrNull()
            if (board == null) {
                val error = boardResult.exceptionOrNull()?.message ?: "Failed to prepare project"
                dispatch(ChatAction.ErrorBanner(error))
                return@launch
            }
            val sessionResult = safeCall {
                gateway.startWithOptions(board.id, provider, model, "", agent, thinkingLevel, accessMode)
            }
            if (!isCurrent(gen)) return@launch
            val session = sessionResult.getOrNull()
            if (session == null) {
                val error = sessionResult.exceptionOrNull()?.message ?: "Failed to start chat"
                dispatch(ChatAction.ErrorBanner(error))
                return@launch
            }
            dispatch(ChatAction.SessionUpdated(session, repoPath))
            selectSession(session.id, session)
        }
    }

    /** Submits the current draft. Serialized per thread and never auto-retried on reconnect. */
    fun sendMessage() {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        val snapshot = state.value
        if (!canSendNow(snapshot)) return
        val selected = snapshot.selectedSessionId ?: return
        controllerScope.launch { sendSerialized(gen, selected) }
    }

    /** Queues [text] behind the running turn (or starts it when idle). */
    fun queueMessage(text: String) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val gen = currentGeneration()
        if (!isCurrent(gen) || !state.value.canChat) return
        val selected = state.value.selectedSessionId ?: return
        controllerScope.launch {
            mutexFor(queueMutexes, "$gen:$selected").withLock {
                if (!isCurrent(gen) || state.value.selectedSessionId != selected) return@withLock
                val result = safeCall { gateway.enqueue(selected, trimmed) }
                if (!isCurrent(gen)) return@withLock
                result.fold(
                    onSuccess = {
                        dismissBusyPrompt(selected, trimmed)
                        clearDraftIfMatches(selected, trimmed)
                        threadSync?.requestRefresh(gen, selected)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Queue failed", selected)) },
                )
            }
        }
    }

    /** Steers [text] into the running turn, queueing it when live injection is unavailable. */
    fun steerMessage(text: String) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val gen = currentGeneration()
        if (!isCurrent(gen) || !state.value.canChat) return
        val selected = state.value.selectedSessionId ?: return
        controllerScope.launch {
            mutexFor(queueMutexes, "$gen:$selected").withLock {
                if (!isCurrent(gen) || state.value.selectedSessionId != selected) return@withLock
                val result = safeCall { gateway.steerDirect(selected, trimmed) }
                if (!isCurrent(gen)) return@withLock
                result.fold(
                    onSuccess = {
                        dismissBusyPrompt(selected, trimmed)
                        clearDraftIfMatches(selected, trimmed)
                        threadSync?.requestRefresh(gen, selected)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Steer failed", selected)) },
                )
            }
        }
    }

    /** Removes one queued message from the selected session's queue. */
    fun removeQueued(queueId: String) {
        runSelected("Remove queued") { sessionId -> gateway.removeQueued(sessionId, queueId) }
    }

    /** Resumes a paused queue for the selected session. */
    fun resumeQueue() {
        runSelected("Resume queue") { sessionId -> gateway.resumeQueue(sessionId) }
    }

    /** Interrupts the running turn (pausing the queue). */
    fun interrupt() {
        runSelected("Interrupt") { sessionId -> gateway.interrupt(sessionId) }
    }

    /** Cancels the running session turn. */
    fun cancel() {
        runSelected("Cancel") { sessionId -> gateway.cancel(sessionId) }
    }

    /** Answers a pending permission prompt. */
    fun replyPermission(requestId: String, decision: String, message: String = "") {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                val result = safeCall { gateway.replyPermission(sessionId, requestId, decision, message) }
                if (!isCurrent(gen) || state.value.selectedSessionId != sessionId) return@launch
                result.fold(
                    onSuccess = { dispatch(ChatAction.PermissionAnswered(requestId)) },
                    onFailure = {
                        dispatch(ChatAction.ErrorBanner(it.message ?: "Permission reply failed", sessionId))
                    },
                )
            }
        }
    }

    /** Submits answers for a pending question form. */
    fun replyQuestion(formId: String, answerJson: String) {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                val result = safeCall { gateway.replyQuestion(sessionId, formId, answerJson) }
                if (!isCurrent(gen) || state.value.selectedSessionId != sessionId) return@launch
                result.fold(
                    onSuccess = { dispatch(ChatAction.QuestionAnswered(formId)) },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Question reply failed", sessionId)) },
                )
            }
        }
    }

    /** Rejects a pending question form. */
    fun rejectQuestion(formId: String) {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                val result = safeCall { gateway.rejectQuestion(sessionId, formId) }
                if (!isCurrent(gen) || state.value.selectedSessionId != sessionId) return@launch
                result.fold(
                    onSuccess = { dispatch(ChatAction.QuestionAnswered(formId)) },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Question reject failed", sessionId)) },
                )
            }
        }
    }

    /** Changes the session provider and model. */
    fun setProvider(provider: String, model: String) {
        withSelectedSession { gen, sessionId ->
            updateSession(gen, sessionId, "Update provider failed") { gateway.setProvider(sessionId, provider, model) }
        }
    }

    /** Changes the session thinking level. */
    fun setThinking(level: String) {
        withSelectedSession { gen, sessionId ->
            updateSession(gen, sessionId, "Update thinking failed") { gateway.setThinking(sessionId, level) }
        }
    }

    /** Changes the session agent. */
    fun setAgent(agent: String) {
        withSelectedSession { gen, sessionId ->
            updateSession(gen, sessionId, "Update agent failed") { gateway.setAgent(sessionId, agent) }
        }
    }

    /** Changes the session access mode. */
    fun setAccessMode(mode: String) {
        withSelectedSession { gen, sessionId ->
            updateSession(gen, sessionId, "Update access mode failed") { gateway.setAccessMode(sessionId, mode) }
        }
    }

    /** Renames the session with [sessionId] (defaults to the selected one). */
    fun renameSession(title: String, sessionId: String? = null) {
        val trimmed = title.trim()
        if (trimmed.isEmpty()) return
        withTargetSession(sessionId) { gen, target ->
            updateSession(gen, target, "Rename failed") { gateway.rename(target, trimmed) }
        }
    }

    /** Archives or unarchives the session with [sessionId] (defaults to the selected one). */
    fun archiveSession(archived: Boolean, sessionId: String? = null) {
        withTargetSession(sessionId) { gen, target ->
            controllerScope.launch {
                val result = safeCall { gateway.archive(target, archived) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { updated ->
                        dispatch(ChatAction.SessionUpdated(updated))
                        if (archived) dispatch(ChatAction.SessionRemoved(target))
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Archive failed", target)) },
                )
            }
        }
    }

    /** Closes/deletes the session with [sessionId] (defaults to the selected one). */
    fun deleteSession(sessionId: String? = null) {
        withTargetSession(sessionId) { gen, target ->
            controllerScope.launch {
                val result = safeCall { gateway.close(target) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { dispatch(ChatAction.SessionRemoved(target)) },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Delete failed", target)) },
                )
            }
        }
    }

    /** Forks the selected session at [messageId] and selects the new session. */
    fun forkSession(messageId: String) {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                val result = safeCall { gateway.fork(sessionId, messageId) }
                if (!isCurrent(gen)) return@launch
                val forked = result.getOrNull()
                if (forked == null) {
                    dispatch(ChatAction.ErrorBanner(result.exceptionOrNull()?.message ?: "Fork failed", sessionId))
                    return@launch
                }
                val repoPath = state.value.projects
                    .firstOrNull { group -> group.sessions.any { it.id == sessionId } }
                    ?.project?.repoPath
                dispatch(ChatAction.SessionUpdated(forked, repoPath))
                selectSession(forked.id, forked)
            }
        }
    }

    /** Compacts the selected session and refreshes its history. */
    fun compactSession() {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                val result = safeCall { gateway.compact(sessionId) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = {
                        dispatch(ChatAction.SessionUpdated(it))
                        threadSync?.requestRefresh(gen, sessionId)
                    },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Compact failed", sessionId)) },
                )
            }
        }
    }

    /** Loads the model list for [provider]. */
    fun loadModels(provider: String) {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        controllerScope.launch {
            val result = safeCall { gateway.listModels(provider) }
            if (!isCurrent(gen)) return@launch
            result.fold(
                onSuccess = { dispatch(ChatAction.ModelsLoaded(provider, it)) },
                onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "Failed to load models")) },
            )
        }
    }

    /** Reloads the workspace and the selected thread without sending anything. */
    fun refreshWorkspace() {
        val gen = currentGeneration()
        if (!isCurrent(gen) || refreshJob?.isActive == true) return
        refreshJob = controllerScope.launch {
            setRefreshing(gen, true)
            try {
                resync(gen)
            } finally {
                setRefreshing(gen, false)
            }
        }
    }

    private fun setRefreshing(gen: Long, refreshing: Boolean) {
        _state.update { current ->
            if (current.connectionGeneration == gen) current.copy(isRefreshing = refreshing) else current
        }
    }

    /** Updates the selected thread's draft. */
    fun updateDraft(text: String) {
        dispatch(ChatAction.DraftChanged(text))
    }

    /** Loads one inline HTML render for a session; returns null when the read fails or is unavailable. */
    suspend fun readHtmlRender(sessionId: String, renderId: String): CanvasChatHTMLRender? =
        safeCall { gateway.readHtmlRender(sessionId, renderId) }.getOrNull()

    /** Loads one text artifact for a session; returns null on failure. */
    suspend fun readArtifact(sessionId: String, artifactId: String): RepoFileContent? =
        safeCall { gateway.readArtifact(sessionId, artifactId) }.getOrNull()

    /** Loads one binary artifact for a session; returns null on failure. */
    suspend fun readArtifactBinary(sessionId: String, artifactId: String): RepoBinaryContent? =
        safeCall { gateway.readArtifactBinary(sessionId, artifactId) }.getOrNull()

    /** Expands or collapses one project group. */
    fun toggleProjectExpanded(projectId: String) {
        dispatch(ChatAction.ToggleProjectExpanded(projectId))
    }

    /** Dismisses the selected thread's banner (or every banner when [sessionId] is null). */
    fun dismissError(sessionId: String? = null) {
        dispatch(ChatAction.DismissError(sessionId))
    }

    /** Dismisses a busy-queue or delivery-unknown send state. */
    fun dismissSendState() {
        dispatch(ChatAction.DismissSendState)
    }

    /** Cancels every coroutine started by this controller. */
    fun close() {
        environmentJob?.cancel()
        refreshJob?.cancel()
        controllerJob.cancel()
    }

    // ---- collectors & event pump ----

    private suspend fun collectEvents(gen: Long) {
        gateway.events.collect { event ->
            if (isCurrent(gen)) handleEvent(event, gen)
        }
    }

    private suspend fun collectResync(gen: Long) {
        gateway.resyncSignals.collect {
            if (isCurrent(gen)) controllerScope.launch { resync(gen) }
        }
    }

    private suspend fun collectConnection(gen: Long) {
        gateway.connectionState.collect { connected ->
            if (isCurrent(gen)) dispatch(ChatAction.ConnectionChanged(connected))
        }
    }

    private suspend fun collectPermissions(gen: Long) {
        gateway.permissions.collect { permissions ->
            if (isCurrent(gen)) dispatch(ChatAction.PermissionsLoaded(permissions))
        }
    }

    private fun handleEvent(event: FabrikEvent, gen: Long) {
        val sessionId = eventSessionId(event)
        var buffered = false
        synchronized(eventBufferLock) {
            if (!isCurrent(gen)) return
            if (sessionId != null && bufferGeneration == gen && sessionId == bufferingSessionId) {
                bufferedEvents.add(event)
                buffered = true
            } else {
                dispatch(ChatAction.EventReceived(event))
            }
        }
        if (buffered) return
        handleEventSideEffects(event, gen)
        threadSync?.maybeRefreshPending(gen)
    }

    private fun handleEventSideEffects(event: FabrikEvent, gen: Long) {
        if (!isCurrent(gen)) return
        when (event) {
            is FabrikEvent.ChatDone -> refreshIfSelected(gen, event.payload.sessionId)
            is FabrikEvent.ChatError -> if (!event.payload.rejected) refreshIfSelected(gen, event.payload.sessionId)
            is FabrikEvent.ChatHistoryChanged -> refreshIfSelected(gen, event.payload.sessionId)
            is FabrikEvent.ChatArtifactsChanged -> refreshArtifactsIfSelected(gen, event.payload.sessionId)
            is FabrikEvent.ChatSessionCreated -> controllerScope.launch { workspaceLoader.load(gen) }
            else -> Unit
        }
    }

    private fun refreshIfSelected(gen: Long, sessionId: String) {
        if (sessionId.isNotEmpty() && state.value.selectedSessionId == sessionId) {
            threadSync?.requestRefresh(gen, sessionId)
        }
    }

    private fun refreshArtifactsIfSelected(gen: Long, sessionId: String) {
        if (sessionId.isEmpty() || state.value.selectedSessionId != sessionId) return
        threadSync?.refreshArtifacts(gen, sessionId)
    }

    // ---- loading & reconciliation ----

    private suspend fun resync(gen: Long) {
        workspaceLoader.load(gen)
        if (!isCurrent(gen)) return
        val selected = state.value.selectedSessionId ?: return
        threadSync?.requestRefresh(gen, selected)
    }

    private suspend fun loadSelectedSnapshot(sync: ThreadSync, gen: Long, sessionId: String, resolved: ACPSession?) {
        val snapshot = sync.fetchSnapshot(sessionId, HISTORY_PAGE_SIZE)
        val action = ChatAction.ThreadSnapshotsLoaded(
            sessionId = sessionId,
            session = resolved,
            messages = snapshot.history.getOrNull().orEmpty(),
            activeTurn = snapshot.activeTurn.getOrNull(),
            queue = snapshot.queue.getOrNull(),
            artifacts = snapshot.artifacts.getOrNull(),
            historyLimit = HISTORY_PAGE_SIZE,
        )
        val replayed = synchronized(eventBufferLock) {
            if (threadSync !== sync || !isCurrent(gen) || state.value.selectedSessionId != sessionId) return
            dispatch(action)
            val events = bufferedEvents.toList()
            bufferedEvents.clear()
            bufferingSessionId = null
            bufferGeneration = -1
            events.forEach { dispatch(ChatAction.EventReceived(it)) }
            snapshot.history.exceptionOrNull()?.let { error ->
                dispatch(ChatAction.ErrorBanner(error.message ?: "Failed to load history", sessionId))
            }
            events
        }
        replayed.forEach { handleEventSideEffects(it, gen) }
        sync.maybeRefreshPending(gen)
    }

    private fun resetSelection() {
        threadSync?.scope?.cancel()
        threadSync = null
        bufferingSessionId = null
        bufferedEvents.clear()
        bufferGeneration = -1
    }

    // ---- send helpers ----

    private fun canSendNow(snapshot: ChatWorkspaceState): Boolean {
        if (!snapshot.canChat) {
            dispatch(ChatAction.ErrorBanner("Chat permission is required", snapshot.selectedSessionId))
            return false
        }
        val thread = snapshot.thread ?: return false
        if (snapshot.selectedSessionId == null || thread.session.id != snapshot.selectedSessionId) return false
        if (thread.sendState is SendState.Sending) return false
        return thread.draft.trim().isNotEmpty()
    }

    private suspend fun sendSerialized(gen: Long, selected: String) {
        mutexFor(sendMutexes, "$gen:$selected").withLock {
            val current = state.value
            if (!isCurrent(gen) || current.selectedSessionId != selected) return@withLock
            val thread = current.thread ?: return@withLock
            if (thread.sendState is SendState.Sending) return@withLock
            val text = thread.draft.trim()
            if (text.isEmpty()) return@withLock
            dispatch(ChatAction.SendStarted(text))
            val result = safeCall { gateway.sendStream(selected, text) }
            if (!isCurrent(gen) || state.value.selectedSessionId != selected) return@withLock
            handleSendResult(gen, selected, text, result)
        }
    }

    private fun handleSendResult(gen: Long, sessionId: String, text: String, result: Result<Unit>) {
        val error = result.exceptionOrNull()
        when {
            error == null -> {
                dispatch(ChatAction.SendConfirmed)
                threadSync?.requestRefresh(gen, sessionId)
            }

            isBusyError(error) -> dispatch(ChatAction.SendRejectedBusy(text))
            else -> {
                dispatch(ChatAction.SendUncertain(text, error.message ?: "Send failed"))
                threadSync?.requestRefresh(gen, sessionId)
            }
        }
    }

    // ---- command helpers ----

    private fun withSelectedSession(block: (Long, String) -> Unit) {
        withTargetSession(null, block)
    }

    private fun withTargetSession(requested: String?, block: (Long, String) -> Unit) {
        val gen = currentGeneration()
        if (!isCurrent(gen)) return
        val sessionId = requested ?: state.value.selectedSessionId ?: return
        block(gen, sessionId)
    }

    private fun runSelected(name: String, call: suspend (String) -> Unit) {
        withSelectedSession { gen, sessionId ->
            controllerScope.launch {
                if (!isCurrent(gen) || state.value.selectedSessionId != sessionId) return@launch
                val result = safeCall { call(sessionId) }
                if (!isCurrent(gen)) return@launch
                result.fold(
                    onSuccess = { threadSync?.requestRefresh(gen, sessionId) },
                    onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: "$name failed", sessionId)) },
                )
            }
        }
    }

    private fun updateSession(
        gen: Long,
        sessionId: String,
        failureMessage: String,
        call: suspend () -> ACPSession,
    ) {
        controllerScope.launch {
            val result = safeCall(call)
            if (!isCurrent(gen)) return@launch
            result.fold(
                onSuccess = { dispatch(ChatAction.SessionUpdated(it)) },
                onFailure = { dispatch(ChatAction.ErrorBanner(it.message ?: failureMessage, sessionId)) },
            )
        }
    }

    private fun dismissBusyPrompt(sessionId: String, text: String) {
        val thread = state.value.thread ?: return
        if (thread.session.id != sessionId) return
        val send = thread.sendState
        if (send is SendState.BusyPromptQueue && send.submittedText == text) {
            dispatch(ChatAction.DismissSendState)
        }
    }

    private fun clearDraftIfMatches(sessionId: String, text: String) {
        val thread = state.value.thread ?: return
        if (thread.session.id == sessionId && thread.draft.trim() == text) {
            dispatch(ChatAction.DraftChanged(""))
        }
    }

    private fun findSession(sessionId: String): ACPSession? =
        state.value.projects.asSequence().flatMap { it.sessions.asSequence() }.firstOrNull { it.id == sessionId }

    private fun currentGeneration(): Long = state.value.connectionGeneration

    private fun isCurrent(gen: Long): Boolean =
        state.value.connectionGeneration == gen && state.value.environmentId != null

    private fun dispatch(action: ChatAction) {
        _state.update { current -> ChatReducer.reduce(current, action) }
    }
}
