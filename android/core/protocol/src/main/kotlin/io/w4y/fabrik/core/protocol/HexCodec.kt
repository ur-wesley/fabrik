package io.w4y.fabrik.core.protocol

import java.util.Locale

/** Hex encoding helpers and fingerprint validation shared by pairing and TLS pinning. */
object HexCodec {
    private const val HEX_DIGITS = "0123456789abcdef"
    private const val BASE_16 = 16
    private const val NIBBLE_MASK = 0x0F
    private const val BYTE_MASK = 0xFF
    private const val NIBBLE_BITS = 4
    private val FINGERPRINT_REGEX = Regex("^[0-9a-f]{64}$")
    private val HEX_REGEX = Regex("^[0-9a-fA-F]*$")

    /** Encodes bytes as lowercase hex. */
    fun encode(bytes: ByteArray): String {
        val out = StringBuilder(bytes.size * 2)
        for (byte in bytes) {
            val value = byte.toInt() and BYTE_MASK
            out.append(HEX_DIGITS[value ushr NIBBLE_BITS])
            out.append(HEX_DIGITS[value and NIBBLE_MASK])
        }
        return out.toString()
    }

    /** Decodes hex (either case) into bytes. Throws [IllegalArgumentException] on malformed input. */
    fun decode(hex: String): ByteArray {
        require(hex.length % 2 == 0) { "hex string must have an even length" }
        require(HEX_REGEX.matches(hex)) { "hex string contains non-hex characters" }
        val out = ByteArray(hex.length / 2)
        for (i in out.indices) {
            val hi = Character.digit(hex[i * 2], BASE_16)
            val lo = Character.digit(hex[i * 2 + 1], BASE_16)
            out[i] = ((hi shl NIBBLE_BITS) or lo).toByte()
        }
        return out
    }

    /** Trims and lowercases a certificate fingerprint. */
    fun normalizeFingerprint(value: String): String = value.trim().lowercase(Locale.ROOT)

    /** Reports whether [value] is a 64-character hex SHA-256 fingerprint (case-insensitive, trimmed). */
    fun isValidFingerprint(value: String): Boolean = FINGERPRINT_REGEX.matches(normalizeFingerprint(value))
}
