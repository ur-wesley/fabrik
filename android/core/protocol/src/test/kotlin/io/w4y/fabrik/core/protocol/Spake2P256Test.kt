package io.w4y.fabrik.core.protocol

import java.math.BigInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class Spake2P256Test {
    @Test
    fun wDerivationMatchesDeterministicReference() {
        val w = Spake2P256.deriveW(SHORT_CODE, FINGERPRINT)
        assertEquals(BigInteger(W_HEX, HEX_RADIX), w)
        assertTrue(w >= BigInteger.ONE && w < P256Curve.ORDER)
        val wBytes = Spake2P256.deriveWBytes(SHORT_CODE, FINGERPRINT)
        assertEquals(32, wBytes.size)
        assertEquals(W_HEX, HexCodec.encode(wBytes))
        assertEquals(w, Spake2P256.deriveW(SHORT_CODE_DIGITS, FINGERPRINT))
        assertEquals(w, Spake2P256.deriveW(" 739 418 ", FINGERPRINT.uppercase()))
        assertEquals(w, Spake2P256.deriveW("739\u00B7418", "  $FINGERPRINT  "))
        assertNotEquals(w, Spake2P256.deriveW("739-419", FINGERPRINT))
        assertNotEquals(w, Spake2P256.deriveW(SHORT_CODE, ALT_FINGERPRINT))
    }

    @Test
    fun deterministicPairingVectorMatchesReference() {
        val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, CLIENT_SCALAR)
        val server = Spake2P256.serverExchange(
            SHORT_CODE,
            FINGERPRINT,
            client.clientShareBytes,
            SERVER_SCALAR,
        )
        assertEquals(P_A_HEX, client.clientShareHex)
        assertEquals(P_B_HEX, server.serverShareHex)
        assertEquals(C_A_HEX, server.expectedClientConfirmHex)
        assertEquals(C_B_HEX, server.serverConfirmHex)
        assertTrue(HexCodec.decode(P_A_HEX).contentEquals(client.clientShareBytes))

        val w = Spake2P256.deriveW(SHORT_CODE, FINGERPRINT)
        val pB = P256Curve.decodeUncompressed(HexCodec.decode(P_B_HEX))
        val clientShared = P256Curve.scalarMultiply(
            CLIENT_SCALAR,
            P256Curve.subtract(pB, P256Curve.scalarMultiply(w, P256Curve.N)),
        )
        assertEquals(K_HEX, HexCodec.encode(P256Curve.encodeUncompressed(clientShared)))
        val pA = P256Curve.decodeUncompressed(HexCodec.decode(P_A_HEX))
        val serverShared = P256Curve.scalarMultiply(
            SERVER_SCALAR,
            P256Curve.subtract(pA, P256Curve.scalarMultiply(w, P256Curve.M)),
        )
        assertEquals(K_HEX, HexCodec.encode(P256Curve.encodeUncompressed(serverShared)))

        val (clientConfirm, expectedServerConfirm) =
            Spake2P256.clientFinish(client, server.serverShareBytes)
        assertEquals(C_A_HEX, clientConfirm)
        assertEquals(C_B_HEX, expectedServerConfirm)
        assertTrue(server.verifyClientConfirm(clientConfirm))
        assertTrue(Spake2P256.constantTimeEquals(expectedServerConfirm, server.serverConfirmHex))
    }

    @Test
    fun randomRoundTripSucceeds() {
        repeat(ROUND_TRIP_ITERATIONS) {
            val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT)
            val server = Spake2P256.serverExchange(
                SHORT_CODE,
                FINGERPRINT,
                client.clientShareBytes,
            )
            val (clientConfirm, expectedServerConfirm) =
                Spake2P256.clientFinish(client, server.serverShareBytes)
            assertTrue(server.verifyClientConfirm(clientConfirm))
            assertEquals(server.serverConfirmHex, expectedServerConfirm)
            assertTrue(Spake2P256.constantTimeEquals(server.serverConfirmHex, expectedServerConfirm))
            assertNotEquals(client.clientShareHex, server.serverShareHex)
        }
    }

    @Test
    fun wrongShortCodeFailsConfirmation() {
        val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, CLIENT_SCALAR)
        val server = Spake2P256.serverExchange(
            WRONG_SHORT_CODE,
            FINGERPRINT,
            client.clientShareBytes,
            SERVER_SCALAR,
        )
        val (clientConfirm, expectedServerConfirm) =
            Spake2P256.clientFinish(client, server.serverShareBytes)
        assertEquals(P_A_HEX, client.clientShareHex)
        assertFalse(server.verifyClientConfirm(clientConfirm))
        assertFalse(Spake2P256.constantTimeEquals(expectedServerConfirm, server.serverConfirmHex))
        assertNotEquals(C_A_HEX, server.expectedClientConfirmHex)
        assertNotEquals(C_B_HEX, server.serverConfirmHex)
    }

    @Test
    fun mismatchedFingerprintFailsConfirmation() {
        val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, CLIENT_SCALAR)
        val server = Spake2P256.serverExchange(
            SHORT_CODE,
            ALT_FINGERPRINT,
            client.clientShareBytes,
            SERVER_SCALAR,
        )
        val (clientConfirm, expectedServerConfirm) =
            Spake2P256.clientFinish(client, server.serverShareBytes)
        assertFalse(server.verifyClientConfirm(clientConfirm))
        assertFalse(Spake2P256.constantTimeEquals(expectedServerConfirm, server.serverConfirmHex))
        assertNotEquals(C_A_HEX, server.expectedClientConfirmHex)
        assertNotEquals(C_B_HEX, server.serverConfirmHex)
    }

    @Test
    fun invalidShortCodeAndFingerprintAreRejected() {
        val invalidCodes = listOf("", "73941", "7394189", "739-41a", "abcdef", "739\u00A0418")
        for (code in invalidCodes) {
            assertFailsWith<IllegalArgumentException>("code $code") {
                Spake2P256.deriveW(code, FINGERPRINT)
            }
            assertFailsWith<IllegalArgumentException>("code $code") {
                Spake2P256.clientStart(code, FINGERPRINT, CLIENT_SCALAR)
            }
        }
        val invalidFingerprints = listOf(
            "",
            "00".repeat(31),
            "zz".repeat(32),
            "00".repeat(33),
        )
        for (fingerprint in invalidFingerprints) {
            assertFailsWith<IllegalArgumentException>("fingerprint $fingerprint") {
                Spake2P256.deriveW(SHORT_CODE, fingerprint)
            }
            assertFailsWith<IllegalArgumentException>("fingerprint $fingerprint") {
                Spake2P256.clientStart(SHORT_CODE, fingerprint, CLIENT_SCALAR)
            }
        }
    }

    @Test
    fun invalidScalarsAreRejected() {
        val invalidScalars = listOf(
            BigInteger.ZERO,
            BigInteger.valueOf(-1),
            P256Curve.ORDER,
            P256Curve.ORDER.add(BigInteger.ONE),
        )
        val clientShare = HexCodec.decode(P_A_HEX)
        for (scalar in invalidScalars) {
            assertFailsWith<IllegalArgumentException> {
                Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, scalar)
            }
            assertFailsWith<IllegalArgumentException> {
                Spake2P256.serverExchange(SHORT_CODE, FINGERPRINT, clientShare, scalar)
            }
        }
    }

    @Test
    fun serverExchangeRejectsInvalidClientShare() {
        val offCurve = HexCodec.decode(P_A_HEX).also {
            it[64] = (it[64].toInt() xor 1).toByte()
        }
        val badShares = listOf(
            ByteArray(0),
            ByteArray(64),
            ByteArray(66),
            ByteArray(65),
            offCurve,
        )
        for (share in badShares) {
            assertFailsWith<IllegalArgumentException>("share size ${share.size}") {
                Spake2P256.serverExchange(SHORT_CODE, FINGERPRINT, share, SERVER_SCALAR)
            }
        }
        val validShare = HexCodec.decode(P_A_HEX)
        assertFailsWith<IllegalArgumentException> {
            Spake2P256.serverExchange("12345", FINGERPRINT, validShare, SERVER_SCALAR)
        }
        assertFailsWith<IllegalArgumentException> {
            Spake2P256.serverExchange(SHORT_CODE, "abcd", validShare, SERVER_SCALAR)
        }
    }

    @Test
    fun clientFinishRejectsInvalidServerShare() {
        val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, CLIENT_SCALAR)
        val offCurve = HexCodec.decode(P_B_HEX).also {
            it[64] = (it[64].toInt() xor 1).toByte()
        }
        val badShares = listOf(
            ByteArray(0),
            ByteArray(64),
            ByteArray(66),
            ByteArray(65),
            offCurve,
        )
        for (share in badShares) {
            assertFailsWith<IllegalArgumentException>("share size ${share.size}") {
                Spake2P256.clientFinish(client, share)
            }
        }
    }

    @Test
    fun constantTimeEqualsHandlesEqualAndDifferentValues() {
        assertTrue(Spake2P256.constantTimeEquals(C_A_HEX, C_A_HEX))
        assertTrue(Spake2P256.constantTimeEquals(C_A_HEX, C_A_HEX.uppercase()))
        assertFalse(Spake2P256.constantTimeEquals(C_A_HEX, C_B_HEX))
        assertFalse(Spake2P256.constantTimeEquals(C_A_HEX, C_A_HEX.dropLast(1)))
        assertFalse(Spake2P256.constantTimeEquals(C_A_HEX, "z".repeat(C_A_HEX.length)))
        val changed = C_A_HEX.dropLast(1) + if (C_A_HEX.last() == '0') "1" else "0"
        assertFalse(Spake2P256.constantTimeEquals(C_A_HEX, changed))
    }

    @Test
    fun toStringRedactsSecrets() {
        val client = Spake2P256.clientStart(SHORT_CODE, FINGERPRINT, CLIENT_SCALAR)
        val server = Spake2P256.serverExchange(
            SHORT_CODE,
            FINGERPRINT,
            client.clientShareBytes,
            SERVER_SCALAR,
        )
        val (clientConfirm, expectedServerConfirm) =
            Spake2P256.clientFinish(client, server.serverShareBytes)
        val w = Spake2P256.deriveW(SHORT_CODE, FINGERPRINT)
        val secrets = listOf(
            SHORT_CODE,
            SHORT_CODE_DIGITS,
            FINGERPRINT,
            CLIENT_SCALAR.toString(HEX_RADIX),
            SERVER_SCALAR.toString(HEX_RADIX),
            w.toString(HEX_RADIX),
            K_HEX,
            clientConfirm,
            server.serverConfirmHex,
            expectedServerConfirm,
        )
        val states = listOf(client.toString(), server.toString())
        for (state in states) {
            for (secret in secrets) {
                assertFalse(state.contains(secret), "state leaked $secret: $state")
            }
        }
        assertEquals("ClientState(redacted)", client.toString())
        assertEquals("ServerState(redacted)", server.toString())
    }

    private companion object {
        const val HEX_RADIX = 16
        const val ROUND_TRIP_ITERATIONS = 3
        const val SHORT_CODE = "739-418"
        const val SHORT_CODE_DIGITS = "739418"
        const val WRONG_SHORT_CODE = "739-419"
        const val FINGERPRINT =
            "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        const val ALT_FINGERPRINT =
            "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
        val CLIENT_SCALAR: BigInteger = BigInteger("11".repeat(32), HEX_RADIX)
        val SERVER_SCALAR: BigInteger = BigInteger("22".repeat(32), HEX_RADIX)
        const val W_HEX =
            "c390a125f3999d143ce3f736dd874980132a1065e41b98b1083f85934490" +
                "e3e7"
        const val P_A_HEX =
            "047901d3057734cd2a9b77c1ac595f94dd379e230127b47067a47e67d97e" +
                "411e82341167d7e99ed11dfff6e809d8f1a4cdc27b4a2f352db5aa07b95c" +
                "70a0ef8cb9"
        const val P_B_HEX =
            "0448e523a1e40178bf3aeeb85aceac249b31f00883e600b004bf9335d538" +
                "47bfaecdb94008bb45463acd49a062a43ed1b364873e623f4679b5424a3c" +
                "f6d47c806b"
        const val K_HEX =
            "04ccfc261f58193c98ca4ad4a53bbac6f0ee29bc4d48438090446908622c" +
                "a79af621d4c088f30a3527103b969ed229ee6372b316e85a4b348ec7c1f0" +
                "43c8ff7095"
        const val C_A_HEX =
            "072f823a0a0f93ed277f90a150007ebe2da8b3497c2dcd7c261add08f406" +
                "71e9"
        const val C_B_HEX =
            "69f047da9ae89257fd77f6d9459630e76e75c340c0f0f9d670314e9c3ce5" +
                "7020"
    }
}
