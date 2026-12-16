package io.w4y.fabrik.core.protocol

import java.math.BigInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * Verifies the shared cross-implementation PAKE contract fixture (test-fixtures/remote-v1/pake-v1.json)
 * against Kotlin's P256Curve, Spake2P256, ShortPairCode and PairApprovalResponse bit-for-bit.
 */
class PakeContractFixtureTest {
    private fun fixture() = ProtocolFixtures.json("pake-v1.json")

    @Test
    fun protocolVersionMatchesFixture() {
        val root = fixture()
        assertEquals(ProtocolConstants.PROTOCOL_VERSION, root.int("protocol_version"))
    }

    @Test
    fun spake2PointsMAndNMatchFixture() {
        val root = fixture()
        assertEquals(root.string("m_uncompressed"), HexCodec.encode(P256Curve.encodeUncompressed(P256Curve.M)))
        assertEquals(root.string("n_uncompressed"), HexCodec.encode(P256Curve.encodeUncompressed(P256Curve.N)))
    }

    @Test
    fun shortCodeNormalizationMatchesFixture() {
        val root = fixture()
        val normalized = ShortPairCode.normalize(root.string("short_code"))
        assertEquals(root.string("normalized_code"), normalized)
    }

    @Test
    fun deriveWBytesMatchesFixture() {
        val root = fixture()
        val wBytes = Spake2P256.deriveWBytes(root.string("short_code"), root.string("fingerprint"))
        assertEquals(root.string("w_hex"), HexCodec.encode(wBytes))
    }

    @Test
    fun clientStartMatchesFixture() {
        val root = fixture()
        val clientScalar = BigInteger(root.string("client_scalar_hex"), HEX_RADIX)
        val client = Spake2P256.clientStart(
            root.string("short_code"),
            root.string("fingerprint"),
            clientScalar,
        )
        assertEquals(root.string("client_share"), client.clientShareHex)
    }

    @Test
    fun serverExchangeMatchesFixture() {
        val root = fixture()
        val clientShareBytes = HexCodec.decode(root.string("client_share"))
        val serverScalar = BigInteger(root.string("server_scalar_hex"), HEX_RADIX)
        val server = Spake2P256.serverExchange(
            root.string("short_code"),
            root.string("fingerprint"),
            clientShareBytes,
            serverScalar,
        )
        assertEquals(root.string("server_share"), server.serverShareHex)
        assertEquals(root.string("client_confirm"), server.expectedClientConfirmHex)
        assertEquals(root.string("server_confirm"), server.serverConfirmHex)
    }

    @Test
    fun clientFinishMatchesFixture() {
        val root = fixture()
        val clientScalar = BigInteger(root.string("client_scalar_hex"), HEX_RADIX)
        val serverScalar = BigInteger(root.string("server_scalar_hex"), HEX_RADIX)
        val client = Spake2P256.clientStart(
            root.string("short_code"),
            root.string("fingerprint"),
            clientScalar,
        )
        val server = Spake2P256.serverExchange(
            root.string("short_code"),
            root.string("fingerprint"),
            client.clientShareBytes,
            serverScalar,
        )
        val finished = Spake2P256.clientFinish(client, server.serverShareBytes)
        assertEquals(
            Pair(root.string("client_confirm"), root.string("server_confirm")),
            finished,
        )
    }

    @Test
    fun headlessPairApprovalReplyDecodesFromFixture() {
        val root = fixture()
        val headless = FabrikJson.decodeFromString(
            PairApprovalResponse.serializer(),
            root.getValue("headless_pair_request_reply").toString(),
        )
        assertTrue(headless.shortCodeAvailable, "short_code_available should be true")
        assertTrue(headless.codeLogged, "code_logged should be true")
        assertTrue(headless.isCodeLogged)
    }

    private companion object {
        const val HEX_RADIX = 16
    }
}
