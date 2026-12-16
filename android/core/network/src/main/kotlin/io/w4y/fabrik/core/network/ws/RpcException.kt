package io.w4y.fabrik.core.network.ws

/**
 * Failure of one remote RPC call. [method] is the RPC method name, and [message] is either the
 * server's error text or a local transport error.
 */
open class RpcException(
    val method: String,
    override val message: String,
    cause: Throwable? = null,
) : Exception(message, cause) {
    /** True when an older server rejected a method it does not know. */
    val isUnknownMethod: Boolean
        get() = message.contains("unknown method", ignoreCase = true)
}

/** The websocket carrying an in-flight call ended before its result arrived. */
internal class ConnectionLostException(method: String, message: String) : RpcException(method, message)
