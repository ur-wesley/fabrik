package io.w4y.fabrik.core.protocol

import java.nio.charset.StandardCharsets
import java.util.Locale
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/** Pair-code proof: hex(HMAC-SHA256(key = sha256(normalized code), msg = fingerprint)). */
object CodeProof {
    fun compute(code: String, fingerprintHex: String): String {
        val normalized = code.trim().lowercase(Locale.ROOT)
        val key = sha256(normalized.toByteArray(StandardCharsets.UTF_8))
        return hmacSha256Hex(key, fingerprintHex.toByteArray(StandardCharsets.UTF_8))
    }
}

/** Short authentication string shown on both sides during interactive pair approval. */
object SasCode {
    private const val MODULUS = 1_000_000L
    private const val DIGITS = 6
    private const val GROUP = 3
    private const val BYTE_MASK = 0xFFL
    private const val SHIFT_24 = 24
    private const val SHIFT_16 = 16
    private const val SHIFT_8 = 8

    /**
     * First four bytes of HMAC-SHA256(key = clientNonce || serverNonce, msg = fingerprintHex)
     * read big-endian, modulo 1_000_000, zero-padded to six digits as "NNN NNN".
     */
    fun compute(clientNonce: ByteArray, serverNonce: ByteArray, fingerprintHex: String): String {
        val key = clientNonce + serverNonce
        val mac = hmacSha256(key, fingerprintHex.toByteArray(StandardCharsets.UTF_8))
        val value = ((mac[0].toLong() and BYTE_MASK) shl SHIFT_24) or
            ((mac[1].toLong() and BYTE_MASK) shl SHIFT_16) or
            ((mac[2].toLong() and BYTE_MASK) shl SHIFT_8) or
            (mac[3].toLong() and BYTE_MASK)
        val digits = (value % MODULUS).toString().padStart(DIGITS, '0')
        return digits.substring(0, GROUP) + " " + digits.substring(GROUP)
    }
}

private object PairingCrypto {
    private const val HMAC_ALGORITHM = "HmacSHA256"
    private const val SHA_ALGORITHM = "SHA-256"

    fun sha256(bytes: ByteArray): ByteArray =
        java.security.MessageDigest.getInstance(SHA_ALGORITHM).digest(bytes)

    fun hmacSha256(key: ByteArray, message: ByteArray): ByteArray {
        val mac = Mac.getInstance(HMAC_ALGORITHM)
        mac.init(SecretKeySpec(key, HMAC_ALGORITHM))
        return mac.doFinal(message)
    }

    fun hmacSha256Hex(key: ByteArray, message: ByteArray): String =
        HexCodec.encode(hmacSha256(key, message))
}

private fun sha256(bytes: ByteArray): ByteArray = PairingCrypto.sha256(bytes)

private fun hmacSha256(key: ByteArray, message: ByteArray): ByteArray =
    PairingCrypto.hmacSha256(key, message)

private fun hmacSha256Hex(key: ByteArray, message: ByteArray): String =
    PairingCrypto.hmacSha256Hex(key, message)
