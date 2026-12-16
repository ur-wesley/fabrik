package io.w4y.fabrik.core.network.discovery

import io.w4y.fabrik.core.protocol.DiscoveryProtocol
import io.w4y.fabrik.core.protocol.DiscoveryReply
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HexCodec
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import kotlin.concurrent.thread
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class HostDiscoveryProbeTest {
    @Test
    fun unicastProbeSendsMagicNonceAndParsesActualPortAndFingerprint(): Unit = runBlocking {
        val responder = Responder { nonce ->
            replyJson(nonce = HexCodec.encode(nonce), port = 54_321)
        }
        responder.use {
            val probe = HostDiscoveryProbe(
                port = it.port,
                nonceSource = { FIXED_NONCE.copyOf() },
                nowMs = { 9_000L },
            )
            val server = probe.probeHost("127.0.0.1", timeoutMs = 2_000L)

            assertNotNull(server)
            assertEquals("srv-1", server.serverId)
            assertEquals("Workstation", server.name)
            assertEquals("100.64.1.2", server.host)
            assertEquals(54_321, server.port)
            assertEquals(FINGERPRINT, server.fingerprint)
            assertEquals("2.4.0", server.appVersion)
            assertTrue(server.approval)
            assertEquals(9_000L, server.lastSeenEpochMs)
            val captured = withTimeout(1_000L) { it.lastProbe.await() }
            assertEquals(DiscoveryProtocol.PACKET_LENGTH, captured.size)
            assertEquals(DiscoveryProtocol.MAGIC, captured.copyOfRange(0, 5).toString(Charsets.US_ASCII))
            assertTrue(
                captured.copyOfRange(5, 5 + DiscoveryProtocol.NONCE_BYTES).contentEquals(FIXED_NONCE),
            )
        }
    }

    @Test
    fun mismatchedNonceReplyIsIgnoredAndTimesOut(): Unit = runBlocking {
        Responder { replyJson(nonce = "ff".repeat(16), port = 54_321) }.use { responder ->
            val probe = HostDiscoveryProbe(
                port = responder.port,
                nonceSource = { FIXED_NONCE.copyOf() },
            )
            val server = probe.probeHost("127.0.0.1", timeoutMs = 200L)
            assertNull(server)
        }
    }

    @Test
    fun silentHostTimesOutAndReturnsNull(): Unit = runBlocking {
        val silent = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val port = silent.localPort
        silent.close()
        val probe = HostDiscoveryProbe(port = port, nonceSource = { FIXED_NONCE.copyOf() })
        assertNull(probe.probeHost("127.0.0.1", timeoutMs = 150L))
    }

    private class Responder(
        private val buildReply: (ByteArray) -> ByteArray,
    ) : AutoCloseable {
        private val socket = DatagramSocket(0, InetAddress.getByName("127.0.0.1"))
        val port: Int = socket.localPort
        val lastProbe = CompletableDeferred<ByteArray>()

        init {
            thread(isDaemon = true, name = "host-discovery-probe-test") {
                val buffer = ByteArray(2048)
                try {
                    while (!socket.isClosed) {
                        val packet = DatagramPacket(buffer, buffer.size)
                        socket.receive(packet)
                        val data = packet.data.copyOf(packet.length)
                        val nonceStart = DiscoveryProtocol.MAGIC.length
                        val nonce = data.copyOfRange(nonceStart, nonceStart + DiscoveryProtocol.NONCE_BYTES)
                        lastProbe.complete(data)
                        val reply = buildReply(nonce)
                        socket.send(DatagramPacket(reply, reply.size, packet.address, packet.port))
                    }
                } catch (_: IOException) {
                    // Socket closed by the test.
                }
            }
        }

        override fun close() {
            runCatching { socket.close() }
        }
    }

    private companion object {
        val FIXED_NONCE = ByteArray(DiscoveryProtocol.NONCE_BYTES) { index -> (index + 1).toByte() }
        const val FINGERPRINT =
            "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"

        fun replyJson(
            nonce: String,
            serverId: String = "srv-1",
            name: String = "Workstation",
            host: String = "100.64.1.2",
            port: Int = 54_321,
            fingerprint: String = FINGERPRINT,
            appVersion: String = "2.4.0",
            approval: Boolean = true,
        ): ByteArray = FabrikJson.encodeToString(
            DiscoveryReply.serializer(),
            DiscoveryReply(
                version = 1,
                serverId = serverId,
                name = name,
                host = host,
                port = port,
                fingerprint = fingerprint,
                appVersion = appVersion,
                nonce = nonce,
                approval = approval,
            ),
        ).toByteArray(Charsets.UTF_8)
    }
}
