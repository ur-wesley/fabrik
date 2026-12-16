package io.w4y.fabrik.core.protocol

import java.math.BigInteger
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/** SPAKE2 over NIST P-256 for the fabrik-pair-pake-v1 pairing handshake. */
object Spake2P256 {
    private const val PROTOCOL_ID = "fabrik-pair-pake-v1"
    private const val CLIENT_ID = "fabrik-client"
    private const val SERVER_ID = "fabrik-server"
    private const val W_LABEL = "fabrik-spake2-w-v1"
    private const val CLIENT_CONFIRM_LABEL = "fabrik-spake2-client-confirm-v1"
    private const val SERVER_CONFIRM_LABEL = "fabrik-spake2-server-confirm-v1"
    private const val HMAC_ALGORITHM = "HmacSHA256"
    private const val SHA_256_ALGORITHM = "SHA-256"
    private const val LENGTH_PREFIX_BYTES = 8
    private const val OKM2_PREFIX_BYTES = 16
    private const val HEX_LETTER_OFFSET = 10
    private const val BYTE_MASK = 0xFFL
    private const val BYTE_BITS = 8

    private val SECURE_RANDOM = SecureRandom()

    /** Client-side state produced by [clientStart]; secrets never appear in [toString]. */
    class ClientState internal constructor(
        internal val shareBytes: ByteArray,
        internal val clientScalar: BigInteger,
        internal val w: BigInteger,
        internal val normalizedFingerprint: String,
    ) {
        /** 65-byte SEC1 uncompressed client share pA. */
        val clientShareBytes: ByteArray get() = shareBytes.copyOf()

        /** Lowercase hex encoding of [clientShareBytes]. */
        val clientShareHex: String get() = HexCodec.encode(shareBytes)

        override fun toString(): String = "ClientState(redacted)"
    }

    /** Server-side result produced by [serverExchange]; secrets never appear in [toString]. */
    class ServerState internal constructor(
        private val shareBytes: ByteArray,
        val expectedClientConfirmHex: String,
        val serverConfirmHex: String,
    ) {
        /** 65-byte SEC1 uncompressed server share pB. */
        val serverShareBytes: ByteArray get() = shareBytes.copyOf()

        /** Lowercase hex encoding of [serverShareBytes]. */
        val serverShareHex: String get() = HexCodec.encode(shareBytes)

        /** Constant-time comparison of a client confirmation against the expected value. */
        fun verifyClientConfirm(clientConfirmHex: String): Boolean =
            constantTimeEquals(clientConfirmHex, expectedClientConfirmHex)

        override fun toString(): String = "ServerState(redacted)"
    }

    /** Derives the SPAKE2 password scalar w in [1, n-1] from short code and fingerprint. */
    fun deriveW(shortCode: String, fingerprint: String): BigInteger {
        val normalizedCode = requireValidShortCode(shortCode)
        val normalizedFingerprint = normalizeFingerprintStrict(fingerprint)
        return deriveWNormalized(normalizedCode, normalizedFingerprint)
    }

    /** 32-byte big-endian encoding of [deriveW]. */
    fun deriveWBytes(shortCode: String, fingerprint: String): ByteArray =
        P256Curve.encodeScalar(deriveW(shortCode, fingerprint))

    /** Picks a fresh uniform scalar in [1, n-1]. */
    fun randomScalar(): BigInteger {
        while (true) {
            val candidate = BigInteger(P256Curve.ORDER.bitLength(), SECURE_RANDOM)
            if (candidate.signum() > 0 && candidate < P256Curve.ORDER) {
                return candidate
            }
        }
    }

    /** Starts the client side: returns pA and the state needed by [clientFinish]. */
    fun clientStart(
        shortCode: String,
        fingerprint: String,
        clientScalar: BigInteger = randomScalar(),
    ): ClientState {
        val normalizedCode = requireValidShortCode(shortCode)
        val normalizedFingerprint = normalizeFingerprintStrict(fingerprint)
        requireValidScalar(clientScalar, "client scalar")
        val w = deriveWNormalized(normalizedCode, normalizedFingerprint)
        val clientShare = P256Curve.add(
            P256Curve.scalarMultiply(clientScalar, P256Curve.G),
            P256Curve.scalarMultiply(w, P256Curve.M),
        )
        require(!clientShare.isInfinity) { "client share is point at infinity" }
        return ClientState(
            shareBytes = P256Curve.encodeUncompressed(clientShare),
            clientScalar = clientScalar,
            w = w,
            normalizedFingerprint = normalizedFingerprint,
        )
    }

    /** Runs the server side: validates pA, derives pB, and computes both key confirmations. */
    fun serverExchange(
        shortCode: String,
        fingerprint: String,
        clientShareBytes: ByteArray,
        serverScalar: BigInteger = randomScalar(),
    ): ServerState {
        val normalizedCode = requireValidShortCode(shortCode)
        val normalizedFingerprint = normalizeFingerprintStrict(fingerprint)
        requireValidScalar(serverScalar, "server scalar")
        val clientShare = P256Curve.decodeUncompressed(clientShareBytes)
        val w = deriveWNormalized(normalizedCode, normalizedFingerprint)
        val clientDiff = P256Curve.subtract(
            clientShare,
            P256Curve.scalarMultiply(w, P256Curve.M),
        )
        require(!clientDiff.isInfinity) { "invalid client share" }
        val shared = P256Curve.scalarMultiply(serverScalar, clientDiff)
        require(!shared.isInfinity) { "shared point is at infinity" }
        val serverShare = P256Curve.add(
            P256Curve.scalarMultiply(serverScalar, P256Curve.G),
            P256Curve.scalarMultiply(w, P256Curve.N),
        )
        require(!serverShare.isInfinity) { "server share is point at infinity" }
        val clientShareBytesCanonical = P256Curve.encodeUncompressed(clientShare)
        val serverShareBytes = P256Curve.encodeUncompressed(serverShare)
        val transcriptHash = transcriptHash(
            pA = clientShareBytesCanonical,
            pB = serverShareBytes,
            sharedPoint = P256Curve.encodeUncompressed(shared),
            wBytes = P256Curve.encodeScalar(w),
            normalizedFingerprint = normalizedFingerprint,
        )
        val (clientConfirm, serverConfirm) = confirmations(transcriptHash)
        return ServerState(
            shareBytes = serverShareBytes,
            expectedClientConfirmHex = clientConfirm,
            serverConfirmHex = serverConfirm,
        )
    }

    /**
     * Finishes the client side against the server share pB.
     * Returns (clientConfirmHex to send, expectedServerConfirmHex to verify).
     */
    fun clientFinish(clientState: ClientState, serverShareBytes: ByteArray): Pair<String, String> {
        val serverShare = P256Curve.decodeUncompressed(serverShareBytes)
        val serverDiff = P256Curve.subtract(
            serverShare,
            P256Curve.scalarMultiply(clientState.w, P256Curve.N),
        )
        require(!serverDiff.isInfinity) { "invalid server share" }
        val shared = P256Curve.scalarMultiply(clientState.clientScalar, serverDiff)
        require(!shared.isInfinity) { "shared point is at infinity" }
        val transcriptHash = transcriptHash(
            pA = clientState.shareBytes,
            pB = P256Curve.encodeUncompressed(serverShare),
            sharedPoint = P256Curve.encodeUncompressed(shared),
            wBytes = P256Curve.encodeScalar(clientState.w),
            normalizedFingerprint = clientState.normalizedFingerprint,
        )
        return confirmations(transcriptHash)
    }

    /** Compares two hex strings in constant time; returns false for malformed input. */
    fun constantTimeEquals(hexA: String, hexB: String): Boolean {
        if (hexA.length != hexB.length) return false
        var diff = 0
        for (index in hexA.indices) {
            val left = hexNibble(hexA[index])
            val right = hexNibble(hexB[index])
            if (left < 0 || right < 0) return false
            diff = diff or (left xor right)
        }
        return diff == 0
    }

    private fun deriveWNormalized(normalizedCode: String, normalizedFingerprint: String): BigInteger {
        val prk = hmacSha256(utf8(normalizedFingerprint), utf8(normalizedCode))
        val label = utf8(W_LABEL)
        val okm1 = hmacSha256(prk, label + byteArrayOf(1))
        val okm2 = hmacSha256(prk, okm1 + label + byteArrayOf(2))
        val okm = okm1 + okm2.copyOfRange(0, OKM2_PREFIX_BYTES)
        val wRaw = BigInteger(1, okm)
        return wRaw.mod(P256Curve.ORDER.subtract(BigInteger.ONE)).add(BigInteger.ONE)
    }

    private fun requireValidShortCode(shortCode: String): String =
        requireNotNull(ShortPairCode.normalize(shortCode)) { "invalid short pair code" }

    private fun normalizeFingerprintStrict(fingerprint: String): String {
        val normalized = HexCodec.normalizeFingerprint(fingerprint)
        require(HexCodec.isValidFingerprint(normalized)) { "invalid TLS fingerprint" }
        return normalized
    }

    private fun requireValidScalar(scalar: BigInteger, label: String) {
        require(scalar.signum() > 0 && scalar < P256Curve.ORDER) { "$label must be in [1, n-1]" }
    }

    private fun transcriptHash(
        pA: ByteArray,
        pB: ByteArray,
        sharedPoint: ByteArray,
        wBytes: ByteArray,
        normalizedFingerprint: String,
    ): ByteArray {
        val ad = utf8("$PROTOCOL_ID|$normalizedFingerprint")
        val transcript = lenPrefixed(utf8(CLIENT_ID)) +
            lenPrefixed(utf8(SERVER_ID)) +
            lenPrefixed(pA) +
            lenPrefixed(pB) +
            lenPrefixed(sharedPoint) +
            lenPrefixed(wBytes) +
            lenPrefixed(ad)
        return sha256(transcript)
    }

    private fun confirmations(transcriptHash: ByteArray): Pair<String, String> {
        val clientKey = hmacSha256(transcriptHash, utf8(CLIENT_CONFIRM_LABEL))
        val serverKey = hmacSha256(transcriptHash, utf8(SERVER_CONFIRM_LABEL))
        val clientConfirm = hmacSha256Hex(clientKey, transcriptHash)
        val serverConfirm = hmacSha256Hex(serverKey, transcriptHash)
        return clientConfirm to serverConfirm
    }

    private fun lenPrefixed(value: ByteArray): ByteArray {
        val out = ByteArray(LENGTH_PREFIX_BYTES + value.size)
        var length = value.size.toLong()
        for (index in 0 until LENGTH_PREFIX_BYTES) {
            out[index] = (length and BYTE_MASK).toByte()
            length = length ushr BYTE_BITS
        }
        value.copyInto(out, LENGTH_PREFIX_BYTES)
        return out
    }

    private fun hmacSha256(key: ByteArray, message: ByteArray): ByteArray {
        val mac = Mac.getInstance(HMAC_ALGORITHM)
        mac.init(SecretKeySpec(key, HMAC_ALGORITHM))
        return mac.doFinal(message)
    }

    private fun hmacSha256Hex(key: ByteArray, message: ByteArray): String =
        HexCodec.encode(hmacSha256(key, message))

    private fun sha256(bytes: ByteArray): ByteArray =
        MessageDigest.getInstance(SHA_256_ALGORITHM).digest(bytes)

    private fun hexNibble(char: Char): Int = when (char) {
        in '0'..'9' -> char - '0'
        in 'a'..'f' -> char - 'a' + HEX_LETTER_OFFSET
        in 'A'..'F' -> char - 'A' + HEX_LETTER_OFFSET
        else -> -1
    }

    private fun utf8(value: String): ByteArray = value.toByteArray(StandardCharsets.UTF_8)
}
