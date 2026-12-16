package io.w4y.fabrik.core.network

import io.w4y.fabrik.core.network.tls.LeafPinningTls
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.SecureRandom
import java.security.Signature
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.security.spec.ECGenParameterSpec
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocketFactory

/** Self-signed ECDSA P-256 TLS server certificate generated in-process for tests. */
class TestTlsIdentity private constructor(
    val certificate: X509Certificate,
    val fingerprint: String,
    val socketFactory: SSLSocketFactory,
) {
    companion object {
        private const val KEY_ALGORITHM = "EC"
        private const val CURVE = "secp256r1"
        private const val SIGNATURE_ALGORITHM = "SHA256withECDSA"
        private const val STORE_PASSWORD = "fabrik-test"

        fun create(): TestTlsIdentity {
            val generator = KeyPairGenerator.getInstance(KEY_ALGORITHM)
            generator.initialize(ECGenParameterSpec(CURVE))
            val keyPair = generator.generateKeyPair()
            val certDer = buildCertificateDer(keyPair.public.encoded) { data ->
                Signature.getInstance(SIGNATURE_ALGORITHM).run {
                    initSign(keyPair.private)
                    update(data)
                    sign()
                }
            }
            val factory = CertificateFactory.getInstance("X.509")
            val certificate = factory.generateCertificate(ByteArrayInputStream(certDer)) as X509Certificate
            val password = STORE_PASSWORD.toCharArray()
            val store = KeyStore.getInstance("PKCS12")
            store.load(null, null)
            store.setKeyEntry("fabrik-server", keyPair.private, password, arrayOf(certificate))
            val keyManagers = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
            keyManagers.init(store, password)
            val context = SSLContext.getInstance("TLS")
            context.init(keyManagers.keyManagers, null, SecureRandom())
            return TestTlsIdentity(
                certificate = certificate,
                fingerprint = LeafPinningTls.leafFingerprint(certificate),
                socketFactory = context.socketFactory,
            )
        }

        private fun buildCertificateDer(
            publicKeyInfo: ByteArray,
            sign: (ByteArray) -> ByteArray,
        ): ByteArray {
            val serial = BigInteger(1, ByteArray(16).also { SecureRandom().nextBytes(it) }).toByteArray()
            val algorithm = Der.sequence(Der.oid(1, 2, 840, 10045, 4, 3, 2))
            val name = Der.sequence(
                Der.set(
                    Der.sequence(
                        Der.oid(2, 5, 4, 3),
                        Der.utf8("fabrik-server"),
                    ),
                ),
            )
            val validity = Der.sequence(
                Der.utcTime("200101000000Z"),
                Der.utcTime("491231235959Z"),
            )
            val tbs = Der.sequence(
                Der.explicit(0, Der.integer(byteArrayOf(2))),
                Der.integer(serial),
                algorithm,
                name,
                validity,
                name,
                publicKeyInfo,
            )
            return Der.sequence(tbs, algorithm, Der.bitString(sign(tbs)))
        }
    }
}

/** Minimal DER encoder for the handful of X.509 structures the test certificate needs. */
private object Der {
    private const val TAG_SEQUENCE = 0x30
    private const val TAG_SET = 0x31
    private const val TAG_INTEGER = 0x02
    private const val TAG_OID = 0x06
    private const val TAG_UTF8 = 0x0C
    private const val TAG_UTC_TIME = 0x17
    private const val TAG_BIT_STRING = 0x03
    private const val TAG_CONTEXT_CONSTRUCTED = 0xA0
    private const val SHORT_LENGTH_MAX = 127
    private const val LONG_LENGTH_FLAG = 0x80
    private const val BYTE_MASK = 0xFF
    private const val BITS_PER_BYTE = 8
    private const val MAX_BASE128_BYTE = 0x7F
    private const val HIGH_BIT = 0x80

    fun sequence(vararg parts: ByteArray): ByteArray = tlv(TAG_SEQUENCE, concat(parts))

    fun set(vararg parts: ByteArray): ByteArray = tlv(TAG_SET, concat(parts))

    fun integer(value: ByteArray): ByteArray {
        val stripped = value.dropWhile { it == 0.toByte() }.toByteArray()
        val trimmed = if (stripped.isEmpty()) byteArrayOf(0) else stripped
        val positive = if ((trimmed[0].toInt() and HIGH_BIT) != 0) byteArrayOf(0) + trimmed else trimmed
        return tlv(TAG_INTEGER, positive)
    }

    fun oid(vararg arcs: Int): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(arcs[0] * 40 + arcs[1])
        for (index in 2 until arcs.size) {
            writeBase128(out, arcs[index])
        }
        return tlv(TAG_OID, out.toByteArray())
    }

    fun utf8(text: String): ByteArray = tlv(TAG_UTF8, text.toByteArray(Charsets.UTF_8))

    fun utcTime(text: String): ByteArray = tlv(TAG_UTC_TIME, text.toByteArray(Charsets.US_ASCII))

    fun bitString(bytes: ByteArray): ByteArray = tlv(TAG_BIT_STRING, byteArrayOf(0) + bytes)

    fun explicit(tagNumber: Int, content: ByteArray): ByteArray =
        tlv(TAG_CONTEXT_CONSTRUCTED or tagNumber, content)

    private fun tlv(tag: Int, content: ByteArray): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(tag)
        writeLength(out, content.size)
        out.write(content)
        return out.toByteArray()
    }

    private fun writeLength(out: ByteArrayOutputStream, length: Int) {
        if (length <= SHORT_LENGTH_MAX) {
            out.write(length)
            return
        }
        val bytes = mutableListOf<Int>()
        var remaining = length
        while (remaining > 0) {
            bytes.add(0, remaining and BYTE_MASK)
            remaining = remaining ushr BITS_PER_BYTE
        }
        out.write(LONG_LENGTH_FLAG or bytes.size)
        for (byte in bytes) out.write(byte)
    }

    private fun concat(parts: Array<out ByteArray>): ByteArray {
        val out = ByteArrayOutputStream()
        for (part in parts) out.write(part)
        return out.toByteArray()
    }

    private fun writeBase128(out: ByteArrayOutputStream, value: Int) {
        val stack = ArrayDeque<Int>()
        var remaining = value
        stack.addFirst(remaining and MAX_BASE128_BYTE)
        remaining = remaining ushr 7
        while (remaining > 0) {
            stack.addFirst((remaining and MAX_BASE128_BYTE) or HIGH_BIT)
            remaining = remaining ushr 7
        }
        while (stack.isNotEmpty()) out.write(stack.removeFirst())
    }
}
