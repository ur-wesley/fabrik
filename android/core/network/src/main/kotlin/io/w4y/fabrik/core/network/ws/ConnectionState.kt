package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.protocol.PermissionsView

/** Lifecycle state of one remote Fabrik session. */
sealed interface ConnectionState {
    /** No connection and no reconnect loop running. */
    data object Disconnected : ConnectionState

    /** Dialing, handshaking or waiting for the initial permissions answer. */
    data object Connecting : ConnectionState

    /** Live session with the server's identity and this device's effective permissions. */
    data class Connected(
        val serverId: String,
        val bootId: String,
        val permissions: PermissionsView,
    ) : ConnectionState

    /** A transient failure happened; the loop retries after [nextRetryMs]. */
    data class Reconnecting(
        val attempt: Int,
        val nextRetryMs: Long,
        val lastError: String,
    ) : ConnectionState

    /** The device token was revoked or rejected (bye `revoked` or HTTP 401). Reconnect stops. */
    data object Revoked : ConnectionState

    /** The server certificate did not match the pinned fingerprint. Reconnect stops. */
    data class PinMismatch(val expected: String, val actual: String) : ConnectionState

    /** The server speaks an incompatible protocol or app version. Reconnect stops. */
    data class VersionMismatch(val serverVersion: String) : ConnectionState

    /** The session failed permanently for another reason. Reconnect stops. */
    data class Failed(val message: String) : ConnectionState
}

/** Why the consumer should reload its state from the server. */
enum class ResyncReason {
    /** First successful connection of this session. */
    INITIAL_CONNECT,

    /** The server restarted (its boot id changed), so sequence numbers restarted too. */
    BOOT_ID_CHANGED,

    /** The server sent a `resync` frame because missed events are no longer retained. */
    SERVER_RESYNC,

    /** Reconnected after a drop while no event sequence had been received yet. */
    RECONNECTED_NO_SEQ,
}
