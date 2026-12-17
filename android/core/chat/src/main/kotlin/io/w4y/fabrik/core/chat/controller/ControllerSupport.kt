package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.protocol.FabrikEvent
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.sync.Mutex

/** Runs a gateway call, turning ordinary failures into [Result] while letting cancellation propagate. */
@Suppress("TooGenericExceptionCaught")
internal suspend fun <T> safeCall(block: suspend () -> T): Result<T> = try {
    Result.success(block())
} catch (e: CancellationException) {
    throw e
} catch (e: Exception) {
    Result.failure(e)
}

/** Session id carried by a broadcast event, or null when the event is not session-scoped. */
internal fun eventSessionId(event: FabrikEvent): String? = when (event) {
    is FabrikEvent.ChatPatch -> event.payload.sessionId
    is FabrikEvent.ChatDone -> event.payload.sessionId
    is FabrikEvent.ChatError -> event.payload.sessionId
    is FabrikEvent.ChatQueue -> event.payload.sessionId
    is FabrikEvent.ChatHistoryChanged -> event.payload.sessionId
    is FabrikEvent.ChatSessionCreated -> event.payload.sessionId
    is FabrikEvent.ChatArtifactsChanged -> event.payload.sessionId
    is FabrikEvent.ChatPromptForwarded -> event.payload.sessionId
    is FabrikEvent.Unknown -> null
}

/** Returns the [Mutex] registered for [key], creating it on first use. */
internal fun mutexFor(map: ConcurrentHashMap<String, Mutex>, key: String): Mutex =
    map.computeIfAbsent(key) { Mutex() }
