package io.w4y.fabrik.core.network.pairing

import okhttp3.Call
import okhttp3.Callback
import okhttp3.Response
import kotlinx.coroutines.suspendCancellableCoroutine
import java.io.IOException
import java.net.URI
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** Suspends until OkHttp finishes [Call], cancelling the call when the coroutine is cancelled. */
internal suspend fun Call.awaitResponse(): Response = suspendCancellableCoroutine { cont ->
    cont.invokeOnCancellation { cancel() }
    enqueue(object : Callback {
        override fun onFailure(call: Call, e: IOException) {
            if (cont.isActive) cont.resumeWithException(e)
        }

        override fun onResponse(call: Call, response: Response) {
            if (cont.isActive) {
                cont.resume(response)
            } else {
                response.close()
            }
        }
    })
}

/** URL helpers shared by the pairing client and its approval polling. */
internal object PairingEndpoints {
    private const val WSS_SCHEME = "wss://"
    private const val HTTPS_SCHEME = "https://"
    private const val MIN_PORT = 1
    private const val MAX_PORT = 65535

    fun wssUrl(host: String, port: Int): String = "$WSS_SCHEME${authority(host, port)}"

    /** Converts `wss://host:port` into the matching HTTPS base for REST calls. */
    fun httpsBase(wssUrl: String): String {
        val normalized = wssUrl.trim().trimEnd('/')
        require(normalized.startsWith(WSS_SCHEME, ignoreCase = true)) {
            "server URL must start with wss://"
        }
        return HTTPS_SCHEME + normalized.substring(WSS_SCHEME.length)
    }

    /** Extracts host and port from a `wss://host:port` URL. */
    fun hostPort(wssUrl: String): Pair<String, Int> {
        val uri = URI(wssUrl)
        val rawHost = uri.host ?: throw IllegalArgumentException("server URL has no host: $wssUrl")
        val host = rawHost.removePrefix("[").removeSuffix("]")
        val port = uri.port
        require(port in MIN_PORT..MAX_PORT) { "server URL has no valid port: $wssUrl" }
        return host to port
    }

    private fun authority(host: String, port: Int): String =
        if (host.contains(':')) "[$host]:$port" else "$host:$port"
}
