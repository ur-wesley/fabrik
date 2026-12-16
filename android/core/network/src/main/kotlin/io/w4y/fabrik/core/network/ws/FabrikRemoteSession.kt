package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.protocol.FabrikEvent
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement

/**
 * Protocol v1 multiplexed RPC session with one Fabrik remote server.
 *
 * Implementations drive a background connection loop (dial, hello, permissions, events, resync,
 * reconnect with backoff) and correlate concurrent calls over one WebSocket. The interface lets
 * `:app` supply a debug Mock Environment without opening a socket.
 */
interface FabrikRemoteSession {
    val connectionState: StateFlow<ConnectionState>

    /** Typed broadcast events, in sequence order. */
    val events: SharedFlow<FabrikEvent>

    /** Signals that state must be reloaded, with the reason it was requested. */
    val resyncSignals: SharedFlow<ResyncReason>

    /** Starts the connection loop. Idempotent while the loop is active. */
    fun connect()

    /** Stops the connection loop, closes the socket and fails in-flight calls. */
    fun disconnect()

    /** Attempts an immediate reconnect, bypassing any backoff wait. */
    fun reconnectNow()

    /** Releases the session and any resources it owns; idempotent. Defaults to [disconnect]. */
    fun close() {
        disconnect()
    }

    /** Calls [method] with positional JSON [args] and decodes the result with [deserializer]. */
    suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T

    /** Calls [method] with positional JSON [args] and returns the raw JSON result (null for void). */
    suspend fun callJson(method: String, args: JsonArray): JsonElement?
}
