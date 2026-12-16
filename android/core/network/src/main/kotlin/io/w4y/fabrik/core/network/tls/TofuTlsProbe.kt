package io.w4y.fabrik.core.network.tls

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import java.security.SecureRandom
import java.security.cert.X509Certificate
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLException
import javax.net.ssl.SSLPeerUnverifiedException
import javax.net.ssl.SSLSocket
import javax.net.ssl.X509TrustManager

/**
 * Opens a TLS 1.3 connection to a Fabrik host and captures its leaf certificate fingerprint
 * without trusting the system CA store.
 *
 * This is the headless/TOFU pairing path: the learned fingerprint is bound to the pair proof or
 * shown to the user, and every later request is pinned to it.
 */
object TofuTlsProbe {
    private const val DEFAULT_TIMEOUT_MS = 10_000L
    private const val SSL_CONTEXT_PROTOCOL = "TLS"

    /** Fingerprint plus negotiated TLS protocol captured by a probe. */
    data class TlsProbeResult(
        val fingerprint: String,
        val protocol: String,
    )

    /** Probes [host]:[port] and returns the leaf DER SHA-256 fingerprint. */
    suspend fun probe(host: String, port: Int, timeoutMs: Long = DEFAULT_TIMEOUT_MS): String =
        withContext(Dispatchers.IO) { probeBlocking(host, port, timeoutMs).fingerprint }

    /** Blocking variant of [probe] that also reports the negotiated protocol (TLS 1.3 only). */
    fun probeBlocking(
        host: String,
        port: Int,
        timeoutMs: Long = DEFAULT_TIMEOUT_MS,
    ): TlsProbeResult {
        val timeout = timeoutMs.coerceIn(1L, Int.MAX_VALUE.toLong()).toInt()
        val raw = Socket()
        try {
            raw.connect(InetSocketAddress(host, port), timeout)
            raw.soTimeout = timeout
            val tls = wrap(raw, host, port)
            try {
                tls.startHandshake()
                return readResult(tls)
            } finally {
                runCatching { tls.close() }
            }
        } finally {
            runCatching { raw.close() }
        }
    }

    private fun wrap(raw: Socket, host: String, port: Int): SSLSocket {
        val context = SSLContext.getInstance(SSL_CONTEXT_PROTOCOL)
        context.init(null, arrayOf(CaptureTrustManager), SecureRandom())
        val socket = context.socketFactory.createSocket(raw, host, port, true) as SSLSocket
        socket.enabledProtocols = arrayOf(LeafPinningTls.TLS_1_3_PROTOCOL)
        val params = socket.sslParameters
        params.endpointIdentificationAlgorithm = null
        socket.sslParameters = params
        return socket
    }

    private fun readResult(socket: SSLSocket): TlsProbeResult {
        val session = socket.session
        val protocol = session.protocol
        val leaf = session.peerCertificates.firstOrNull() as? X509Certificate
            ?: throw SSLPeerUnverifiedException("server presented no certificate")
        if (protocol != LeafPinningTls.TLS_1_3_PROTOCOL) {
            throw SSLException("server negotiated $protocol; Fabrik requires TLS 1.3")
        }
        return TlsProbeResult(
            fingerprint = LeafPinningTls.leafFingerprint(leaf),
            protocol = protocol,
        )
    }

    /** Accepts any server certificate: the probe only records it, the pin is enforced afterwards. */
    private object CaptureTrustManager : X509TrustManager {
        override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = Unit

        override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) = Unit

        override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
    }
}
