package io.w4y.fabrik.core.protocol

import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class DiscoveryFixtureTest {
    @Test
    fun probeBytesMatchFixture() {
        val root = ProtocolFixtures.json("discovery.json")
        assertEquals(ProtocolConstants.PROTOCOL_VERSION, root.int("protocol_version"))
        assertEquals(DiscoveryProtocol.MAGIC, root.string("magic"))
        assertEquals(DiscoveryProtocol.NONCE_BYTES, root.int("nonce_length"))
        assertEquals(DiscoveryProtocol.PACKET_LENGTH, root.int("probe_length"))

        val nonce = HexCodec.decode(root.string("nonce_hex"))
        assertEquals(DiscoveryProtocol.NONCE_BYTES, nonce.size)
        val probe = DiscoveryProtocol.encodeProbe(nonce)
        assertEquals(DiscoveryProtocol.PACKET_LENGTH, probe.size)
        assertEquals(root.string("probe_hex"), HexCodec.encode(probe))
        assertEquals(root.string("probe_base64"), Base64.getEncoder().encodeToString(probe))
        assertTrue(HexCodec.encode(probe).startsWith(HexCodec.encode(DiscoveryProtocol.MAGIC.toByteArray())))
    }

    @Test
    fun replyDecodesFromFixtureJson() {
        val root = ProtocolFixtures.json("discovery.json")
        val replyJson = root.obj("reply")
        val decoded = DiscoveryProtocol.decodeReply(replyJson.toString().toByteArray(Charsets.UTF_8))
        assertEquals(1, decoded.version)
        assertEquals(1, decoded.v)
        assertEquals("srv-7f3a2c1d", decoded.serverId)
        assertEquals("Studio Mac", decoded.name)
        assertEquals("100.64.0.7", decoded.host)
        assertEquals(7420, decoded.port)
        assertEquals(
            "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40",
            decoded.fingerprint,
        )
        assertEquals("2.4.0", decoded.appVersion)
        assertEquals(root.string("nonce_hex"), decoded.nonce)
        assertTrue(decoded.approval)
    }

    @Test
    fun encodeProbeRejectsWrongNonceLength() {
        assertFailsWith<IllegalArgumentException> {
            DiscoveryProtocol.encodeProbe(ByteArray(DiscoveryProtocol.NONCE_BYTES - 1))
        }
        assertFailsWith<IllegalArgumentException> {
            DiscoveryProtocol.encodeProbe(ByteArray(DiscoveryProtocol.NONCE_BYTES + 1))
        }
        assertFailsWith<IllegalArgumentException> {
            DiscoveryProtocol.encodeProbe(ByteArray(0))
        }
    }
}
