package io.w4y.fabrik.core.network.tls

import okhttp3.OkHttpClient
import java.util.concurrent.TimeUnit

/**
 * Builds pinned and trust-on-first-use [OkHttpClient] instances for Fabrik.
 *
 * Every client speaks TLS 1.3 only, never adds an `Origin` header (OkHttp does not set one for
 * plain HTTP or WebSocket requests), and carries a 30 second WebSocket ping interval by default.
 */
object FabrikOkHttpFactory {
    private const val MILLIS_PER_SECOND = 1_000L

    /** Timeouts for one client, all in milliseconds. Zero disables that timeout in OkHttp. */
    data class Timeouts(
        val connectTimeoutMs: Long = 10 * MILLIS_PER_SECOND,
        val readTimeoutMs: Long = 30 * MILLIS_PER_SECOND,
        val writeTimeoutMs: Long = 15 * MILLIS_PER_SECOND,
        val callTimeoutMs: Long = 30 * MILLIS_PER_SECOND,
        val pingIntervalMs: Long = 30 * MILLIS_PER_SECOND,
    ) {
        companion object {
            /** Defaults for pairing and one-shot HTTP requests. */
            val DEFAULT: Timeouts = Timeouts()

            /** Long-lived WebSocket defaults: no read/call timeout, 30 s ping keepalive. */
            val WEB_SOCKET: Timeouts = Timeouts(readTimeoutMs = 0L, callTimeoutMs = 0L)
        }
    }

    /** Creates a client pinned to [fingerprint] over TLS 1.3. */
    fun pinned(fingerprint: String, timeouts: Timeouts = Timeouts.DEFAULT): OkHttpClient =
        pinned(LeafPinningTls.create(fingerprint), timeouts)

    /** Creates a client from an already built [LeafPinningTls.PinnedTls] bundle. */
    fun pinned(tls: LeafPinningTls.PinnedTls, timeouts: Timeouts = Timeouts.DEFAULT): OkHttpClient =
        builder(tls.socketFactory, tls.trustManager, tls.hostnameVerifier, tls.connectionSpec, timeouts)
            .build()

    /** Creates a client that learns and pins the first leaf certificate it sees ([pin]). */
    fun tofu(pin: TofuPin, timeouts: Timeouts = Timeouts.DEFAULT): OkHttpClient {
        val trustManager = pin.trustManager()
        return builder(
            socketFactory = LeafPinningTls.sslContext(trustManager).socketFactory,
            trustManager = trustManager,
            hostnameVerifier = LeafPinningTls.permissiveHostnameVerifier,
            connectionSpec = LeafPinningTls.TLS_1_3,
            timeouts = timeouts,
        ).build()
    }

    private fun builder(
        socketFactory: javax.net.ssl.SSLSocketFactory,
        trustManager: javax.net.ssl.X509TrustManager,
        hostnameVerifier: javax.net.ssl.HostnameVerifier,
        connectionSpec: okhttp3.ConnectionSpec,
        timeouts: Timeouts,
    ): OkHttpClient.Builder = OkHttpClient.Builder()
        .connectTimeout(timeouts.connectTimeoutMs.coerceAtLeast(0L), TimeUnit.MILLISECONDS)
        .readTimeout(timeouts.readTimeoutMs.coerceAtLeast(0L), TimeUnit.MILLISECONDS)
        .writeTimeout(timeouts.writeTimeoutMs.coerceAtLeast(0L), TimeUnit.MILLISECONDS)
        .callTimeout(timeouts.callTimeoutMs.coerceAtLeast(0L), TimeUnit.MILLISECONDS)
        .pingInterval(timeouts.pingIntervalMs.coerceAtLeast(0L), TimeUnit.MILLISECONDS)
        .sslSocketFactory(socketFactory, trustManager)
        .hostnameVerifier(hostnameVerifier)
        .connectionSpecs(listOf(connectionSpec))
}
