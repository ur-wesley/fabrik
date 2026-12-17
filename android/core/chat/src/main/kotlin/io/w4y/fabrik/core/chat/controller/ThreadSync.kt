package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Result of the parallel thread snapshot load. */
internal data class ThreadSnapshot(
    val history: Result<List<ChatMessage>>,
    val activeTurn: Result<ActiveChatTurn?>,
    val queue: Result<CanvasChatQueueEvent>,
    val artifacts: Result<List<CanvasChatArtifact>>,
    val forwardedPrompts: Result<List<ForwardedPromptDto>> = Result.success(emptyList()),
)

/**
 * Refreshes the selected thread's history, active turn and queue. Requests are coalesced per
 * generation and session, and serialized through one mutex so a slow history call cannot interleave
 * with a newer reconciliation.
 */
internal class ThreadSync(
    private val gateway: ChatGateway,
    val scope: CoroutineScope,
    private val currentState: () -> ChatWorkspaceState,
    private val dispatch: (ChatAction) -> Unit,
    private val isCurrent: (Long) -> Boolean,
) {
    private val refreshMutex = Mutex()
    private val pendingRefreshes = ConcurrentHashMap<String, Boolean>()

    suspend fun fetchSnapshot(sessionId: String, limit: Int): ThreadSnapshot = coroutineScope {
        val boardId = boardIdFor(sessionId)
        val historyTask = async { safeCall { gateway.history(sessionId, limit) } }
        val turnTask = async { safeCall { gateway.activeTurn(sessionId) } }
        val queueTask = async { safeCall { gateway.listQueue(sessionId) } }
        val artifactsTask = async { safeCall { gateway.listArtifacts(sessionId) } }
        val promptsTask = async { fetchForwardedPrompts(boardId, sessionId) }
        ThreadSnapshot(
            history = historyTask.await(),
            activeTurn = turnTask.await(),
            queue = queueTask.await(),
            artifacts = artifactsTask.await(),
            forwardedPrompts = promptsTask.await(),
        )
    }

    private fun boardIdFor(sessionId: String): String {
        val thread = currentState().thread ?: return ""
        if (thread.session.id != sessionId) return ""
        return thread.session.boardId
    }

    private suspend fun fetchForwardedPrompts(
        boardId: String,
        sessionId: String,
    ): Result<List<ForwardedPromptDto>> {
        if (boardId.isBlank()) return Result.success(emptyList())
        return safeCall { gateway.listForwardedPrompts(boardId, sessionId) }
    }

    fun refreshArtifacts(gen: Long, sessionId: String) {
        scope.launch {
            if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return@launch
            val result = safeCall { gateway.listArtifacts(sessionId) }
            result.getOrNull()?.let { dispatch(ChatAction.ArtifactsLoaded(sessionId, it)) }
        }
    }

    fun maybeRefreshPending(gen: Long) {
        if (!isCurrent(gen)) return
        val snapshot = currentState()
        val thread = snapshot.thread ?: return
        val live = thread.liveTurn ?: return
        if (live.hasPendingRefresh) requestRefresh(gen, thread.session.id)
    }

    fun requestRefresh(gen: Long, sessionId: String) {
        if (!isCurrent(gen)) return
        val key = "$gen:$sessionId"
        if (pendingRefreshes.put(key, true) != null) return
        scope.launch {
            var lastSucceeded = true
            while (isCurrent(gen)) {
                pendingRefreshes[key] = false
                lastSucceeded = refreshMutex.withLock { refreshNow(gen, sessionId) }
                if (pendingRefreshes[key] != true && pendingRefreshes.remove(key, false)) break
            }
            if (!isCurrent(gen)) pendingRefreshes.remove(key)
            if (lastSucceeded) maybeRefreshPending(gen)
        }
    }

    suspend fun loadOlder(gen: Long, selected: String, requestedLimit: Int) {
        var succeeded = true
        refreshMutex.withLock {
            if (!isCurrent(gen) || currentState().selectedSessionId != selected) return@withLock
            val current = currentState().thread ?: return@withLock
            if (current.isLoadingHistory || !current.canLoadMore) return@withLock
            succeeded = applyHistoryRefresh(gen, selected, maxOf(requestedLimit, current.historyLimit))
        }
        if (succeeded) maybeRefreshPending(gen)
    }

    private suspend fun refreshNow(gen: Long, sessionId: String): Boolean {
        if (!isCurrent(gen)) return false
        val snapshot = currentState()
        if (snapshot.selectedSessionId != sessionId) return true
        val thread = snapshot.thread ?: return true
        if (thread.session.id != sessionId) return true
        return applyHistoryRefresh(gen, sessionId, thread.historyLimit.coerceAtLeast(1))
    }

    private suspend fun applyHistoryRefresh(gen: Long, sessionId: String, limit: Int): Boolean {
        val snapshot = fetchSnapshot(sessionId, limit)
        if (!isCurrent(gen) || currentState().selectedSessionId != sessionId) return false
        val messages = snapshot.history.getOrNull()
        if (messages == null) {
            val error = snapshot.history.exceptionOrNull()?.message ?: "Failed to load history"
            dispatch(ChatAction.ErrorBanner(error, sessionId))
            return false
        }
        dispatch(
            ChatAction.HistoryRefreshed(
                sessionId = sessionId,
                messages = messages,
                activeTurn = snapshot.activeTurn.getOrNull(),
                queue = snapshot.queue.getOrNull(),
                artifacts = snapshot.artifacts.getOrNull(),
                historyLimit = limit,
                reconcileTurn = snapshot.activeTurn.isSuccess,
            ),
        )
        snapshot.forwardedPrompts.getOrNull()?.takeIf { it.isNotEmpty() }?.let { prompts ->
            dispatch(ChatAction.ForwardedPromptsLoaded(sessionId = sessionId, prompts = prompts))
        }
        return true
    }
}
