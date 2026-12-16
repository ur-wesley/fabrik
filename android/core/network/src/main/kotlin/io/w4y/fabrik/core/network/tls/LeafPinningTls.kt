package io.w4y.fabrik.core.network.tls

import io.w4y.fabrik.core.protocol.HexCodec
import okhttp3.ConnectionSpec
import okhttp3.TlsVersion
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocketFactory
import javax.net.ssl.X509TrustManager

/**
 * Leaf-certificate pinning for Fabrik's self-signed TLS 1.3 server.
 *
 * The pin is the SHA-256 digest of the DER-encoded leaf certificate, matching Go
 * `remoteserver.Fingerprint`. Chain and hostname verification are intentionally skipped because
 * the certificate is self-signed: the fingerprint is the trust anchor.
 */
object LeafPinningTls {
    /** Protocol name a Fabrik server must negotiate. */
    const val TLS_1_3_PROTOCOL: String = "TLSv1.3"

    private const val SSL_CONTEXT_PROTOCOL = "TLS"
    private const val SHA_256 = "SHA-256"
    private const val MAX_CAUSE_DEPTH = 16

    /** TLS 1.3-only connection spec used for every Fabrik HTTP and WebSocket connection. */
    val TLS_1_3: ConnectionSpec = ConnectionSpec.Builder(ConnectionSpec.MODERN_TLS)
        .tlsVersions(TlsVersion.TLS_1_3)
        .build()

    /** Accepts any hostname because the leaf fingerprint is the trust anchor. */
    val permissiveHostnameVerifier: HostnameVerifier = HostnameVerifier { _, _ -> true }

    /** Everything an OkHttp client needs to pin one fingerprint over TLS 1.3. */
    data class PinnedTls(
        val expectedFingerprint: String,
        val trustManager: X509TrustManager,
        val socketFactory: SSLSocketFactory,
        val hostnameVerifier: HostnameVerifier,
        val connectionSpec: ConnectionSpec,
    )

    /** Trims, lowercases and validates a 64-character hex fingerprint. */
    fun normalizeFingerprint(fingerprint: String): String {
        val normalized = HexCodec.normalizeFingerprint(fingerprint)
        require(HexCodec.isValidFingerprint(normalized)) {
            "TLS fingerprint must be a 64-character hex SHA-256 string"
        }
        return normalized
    }

    /** SHA-256 fingerprint of one leaf certificate, as lowercase hex. */
    fun leafFingerprint(certificate: X509Certificate): String = leafFingerprint(certificate.encoded)

    /** SHA-256 fingerprint of DER-encoded certificate bytes, as lowercase hex. */
    fun leafFingerprint(der: ByteArray): String =
        HexCodec.encode(MessageDigest.getInstance(SHA_256).digest(der))

    /** Trust manager that accepts a chain only when its leaf matches [expectedFingerprint]. */
    fun trustManager(expectedFingerprint: String): X509TrustManager =
        PinTrustManager(normalizeFingerprint(expectedFingerprint))

    /** Creates an [SSLContext] (TLS 1.3-capable) backed by [trustManager]. */
    fun sslContext(trustManager: X509TrustManager): SSLContext =
        SSLContext.getInstance(SSL_CONTEXT_PROTOCOL).apply {
            init(null, arrayOf(trustManager), SecureRandom())
        }

    /** Builds a complete pinned TLS bundle for [expectedFingerprint]. */
    fun create(expectedFingerprint: String): PinnedTls {
        val normalized = normalizeFingerprint(expectedFingerprint)
        val manager = PinTrustManager(normalized)
        return PinnedTls(
            expectedFingerprint = normalized,
            trustManager = manager,
            socketFactory = sslContext(manager).socketFactory,
            hostnameVerifier = permissiveHostnameVerifier,
            connectionSpec = TLS_1_3,
        )
    }

    /** Finds a [TlsPinMismatchException] anywhere in [throwable]'s cause chain. */
    fun findPinMismatch(throwable: Throwable?): TlsPinMismatchException? {
        var current = throwable
        var depth = 0
        while (current != null && depth < MAX_CAUSE_DEPTH) {
            if (current is TlsPinMismatchException) return current
            current = current.cause
            depth += 1
        }
        return null
    }
}

private class PinTrustManager(private val expectedFingerprint: String) : X509TrustManager {
    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) {
        throw CertificateException("client certificates are not used by Fabrik")
    }

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
        val leaf = chain.firstOrNull()
            ?: throw TlsPinMismatchException(expectedFingerprint, "")
        val actual = LeafPinningTls.leafFingerprint(leaf)
        val matches = MessageDigest.isEqual(
            expectedFingerprint.toByteArray(Charsets.US_ASCII),
            actual.toByteArray(Charsets.US_ASCII),
        )
        if (!matches) {
            throw TlsPinMismatchException(expectedFingerprint, actual)
        }
    }

    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}

/**
 * Trust-on-first-use pin: the first leaf certificate seen is remembered, and every later
 * handshake must present the same fingerprint.
 */
class TofuPin {
    private val lock = Any()
    private var learned: String? = null

    /** The fingerprint learned from the first handshake, or null before any handshake. */
    val fingerprint: String? get() = synchronized(lock) { learned }

    /** Trust manager that records the first leaf and pins every following one to it. */
    fun trustManager(): X509TrustManager = TofuTrustManager(this)

    internal fun verifyLeaf(leaf: X509Certificate?) {
        val actual = leaf?.let { LeafPinningTls.leafFingerprint(it) }.orEmpty()
        if (actual.isEmpty()) {
            throw TlsPinMismatchException(fingerprint.orEmpty(), "")
        }
        synchronized(lock) {
            val known = learned
            if (known == null) {
                learned = actual
            } else if (known != actual) {
                throw TlsPinMismatchException(known, actual)
            }
        }
    }
}

private class TofuTrustManager(private val pin: TofuPin) : X509TrustManager {
    override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) {
        throw CertificateException("client certificates are not used by Fabrik")
    }

    override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
        pin.verifyLeaf(chain.firstOrNull())
    }

    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}
