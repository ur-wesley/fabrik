package io.w4y.fabrik.core.network.discovery

import io.w4y.fabrik.core.protocol.DiscoveryProtocol
import io.w4y.fabrik.core.protocol.DiscoveryReply
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HexCodec
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class LanDiscoveryScannerTest {
    @Test
    fun probeBroadcastSendsFullProbeToEveryTarget(): Unit = runTest {
        val nonce = ByteArray(DiscoveryProtocol.NONCE_BYTES) { index -> (index + 1).toByte() }
        val clock = ManualClock()
        val transport = FakeTransport()
        val targets = listOf("192.168.1.255", "10.0.0.255")
        val scanner = scanner(clock, transport, targets = { targets }, nonceSource = { nonce.copyOf() })

        val probe = scanner.probeOnce()

        assertContentEquals(DiscoveryProtocol.encodeProbe(nonce), probe)
        assertEquals(probe.size, DiscoveryProtocol.PACKET_LENGTH)
        assertEquals(2, transport.sent.size)
        for (packet in transport.sent) {
            assertTrue(packet.host in targets)
            assertEquals(DiscoveryProtocol.PORT, packet.port)
            assertContentEquals(probe, packet.data)
        }
    }

    @Test
    fun validReplyIsListedWithServerFields(): Unit = runTest {
        val nonce = fixedNonce()
        val clock = ManualClock(5_000L)
        val transport = FakeTransport()
        val scanner = scanner(clock, transport, nonceSource = { nonce.copyOf() })
        scanner.probeOnce()

        val accepted = scanner.ingestReply(
            replyJson(nonce = HexCodec.encode(nonce), host = "192.168.1.20"),
            sourceHost = "192.168.1.20",
        )

        assertTrue(accepted)
        val server = scanner.snapshot().single()
        assertEquals("srv-1", server.serverId)
        assertEquals("Studio Mac", server.name)
        assertEquals("192.168.1.20", server.host)
        assertEquals(7420, server.port)
        assertEquals(FINGERPRINT_A, server.fingerprint)
        assertEquals("2.4.0", server.appVersion)
        assertTrue(server.approval)
        assertEquals(5_000L, server.lastSeenEpochMs)
        assertFalse(server.conflict)
    }

    @Test
    fun staleUnknownOrUntrustedRepliesAreRejected(): Unit = runTest {
        val nonce = fixedNonce()
        val clock = ManualClock(5_000L)
        val transport = FakeTransport()
        val scanner = scanner(clock, transport, nonceSource = { nonce.copyOf() })
        scanner.probeOnce()

        val unknownNonce = "ff".repeat(DiscoveryProtocol.NONCE_BYTES)
        assertFalse(
            scanner.ingestReply(replyJson(nonce = unknownNonce), sourceHost = "192.168.1.20"),
        )
        assertFalse(
            scanner.ingestReply(replyJson(nonce = HexCodec.encode(nonce)), sourceHost = "8.8.8.8"),
        )

        clock.nowMs += 15_001L
        assertFalse(
            scanner.ingestReply(replyJson(nonce = HexCodec.encode(nonce)), sourceHost = "192.168.1.20"),
        )
        assertTrue(scanner.snapshot().isEmpty())
    }

    @Test
    fun conflictingReplyFlagsEntryAndKeepsFirstSighting(): Unit = runTest {
        val nonce = fixedNonce()
        val clock = ManualClock(5_000L)
        val transport = FakeTransport()
        val scanner = scanner(clock, transport, nonceSource = { nonce.copyOf() })
        scanner.probeOnce()
        val nonceHex = HexCodec.encode(nonce)

        assertTrue(
            scanner.ingestReply(
                replyJson(nonce = nonceHex, host = "192.168.1.20", fingerprint = FINGERPRINT_A),
                sourceHost = "192.168.1.20",
            ),
        )
        clock.nowMs += 2_000L
        val forged = replyJson(
            nonce = nonceHex,
            host = "192.168.1.99",
            fingerprint = FINGERPRINT_B,
            name = "Forged",
        )
        assertTrue(scanner.ingestReply(forged, sourceHost = "192.168.1.99"))

        val server = scanner.snapshot().single()
        assertTrue(server.conflict)
        assertEquals("192.168.1.20", server.host)
        assertEquals(FINGERPRINT_A, server.fingerprint)
        assertEquals("Studio Mac", server.name)
        assertEquals(5_000L, server.lastSeenEpochMs)
    }

    @Test
    fun sameHostWithDifferentFingerprintIsAConflict(): Unit = runTest {
        val nonce = fixedNonce()
        val clock = ManualClock(5_000L)
        val transport = FakeTransport()
        val scanner = scanner(clock, transport, nonceSource = { nonce.copyOf() })
        scanner.probeOnce()
        val nonceHex = HexCodec.encode(nonce)

        assertTrue(
            scanner.ingestReply(
                replyJson(nonce = nonceHex, fingerprint = FINGERPRINT_A),
                sourceHost = "192.168.1.20",
            ),
        )
        assertTrue(
            scanner.ingestReply(
                replyJson(nonce = nonceHex, fingerprint = FINGERPRINT_B),
                sourceHost = "192.168.1.20",
            ),
        )

        val server = scanner.snapshot().single()
        assertTrue(server.conflict)
        assertEquals(FINGERPRINT_A, server.fingerprint)
    }

    @Test
    fun serverExpiresAfterEntryTtl(): Unit = runTest {
        val nonce = fixedNonce()
        val clock = ManualClock(5_000L)
        val transport = FakeTransport()
        val scanner = scanner(clock, transport, nonceSource = { nonce.copyOf() })
        scanner.probeOnce()
        assertTrue(
            scanner.ingestReply(
                replyJson(nonce = HexCodec.encode(nonce)),
                sourceHost = "192.168.1.20",
            ),
        )

        clock.nowMs += 15_000L
        assertEquals(1, scanner.snapshot().size)
        clock.nowMs += 1L
        assertTrue(scanner.snapshot().isEmpty())
    }

    @Test
    fun observeServersEmitsDiscoveredServers(): Unit = runBlocking {
        val nonce = fixedNonce()
        val transport = ReplyingTransport { probeNonce ->
            replyJson(nonce = HexCodec.encode(probeNonce))
        }
        val scanner = LanDiscoveryScanner(
            clock = ManualClock(5_000L),
            targets = { listOf("192.168.1.255") },
            transport = transport,
            probeIntervalMs = 60_000L,
            expiryTickMs = 60_000L,
            readPollTimeoutMs = 1_000L,
            nonceSource = { nonce.copyOf() },
        )

        val servers = withTimeoutOrNull(5_000L) {
            scanner.observeServers().first { it.isNotEmpty() }
        }

        assertEquals("srv-1", servers?.single()?.serverId)
        assertEquals(1, transport.sent.size)
    }

    @Test
    fun probeOnceSurvivesIOExceptionOnOneBroadcastTarget() = runTest {
        val nonce = fixedNonce()
        val transport = FlakyTransport(failingHost = "10.0.0.255")
        val targets = listOf("10.0.0.255", "192.168.1.255")
        val scanner = scanner(
            clock = ManualClock(5_000L),
            transport = transport,
            targets = { targets },
            nonceSource = { nonce.copyOf() },
        )

        val probe = scanner.probeOnce()

        assertContentEquals(DiscoveryProtocol.encodeProbe(nonce), probe)
        assertEquals(listOf("192.168.1.255"), transport.successfulHosts)
        assertEquals(2, transport.attempts.size)
    }

    @Test
    fun probeLoopSurvivesPerTargetIOExceptionAndKeepsProbingNextRounds() = runBlocking {
        val nonce = fixedNonce()
        val transport = FlakyTransport(failingHost = "10.0.0.255")
        val scanner = LanDiscoveryScanner(
            clock = ManualClock(5_000L),
            targets = { listOf("10.0.0.255", "192.168.1.255") },
            transport = transport,
            probeIntervalMs = 20L,
            expiryTickMs = 60_000L,
            readPollTimeoutMs = 1_000L,
            nonceSource = { nonce.copyOf() },
        )

        val job = launch(Dispatchers.Default) { scanner.observeServers().collect { } }
        try {
            withTimeout(5_000L) {
                while (transport.attempts.count { it == "192.168.1.255" } < 2) delay(5L)
            }
            assertTrue(transport.attempts.count { it == "10.0.0.255" } >= 2)
            assertTrue(transport.successfulHosts.count { it == "192.168.1.255" } >= 2)
        } finally {
            job.cancelAndJoin()
        }
    }

    @Test
    fun probeOnceRoutesLanBroadcastTargetsAndUnicastTargetsSeparately(): Unit = runTest {
        val nonce = fixedNonce()
        val transport = RoutingTransport()
        val scanner = LanDiscoveryScanner(
            clock = ManualClock(5_000L),
            targets = { listOf("192.168.1.255") },
            transport = transport,
            probeIntervalMs = 60_000L,
            expiryTickMs = 60_000L,
            readPollTimeoutMs = 1_000L,
            nonceSource = { nonce.copyOf() },
            unicastTargets = { listOf("100.64.1.2", "192.168.1.255", "100.64.1.3") },
        )

        val probe = scanner.probeOnce()

        assertEquals(listOf("192.168.1.255"), transport.lanSent.map { it.host })
        assertEquals(listOf("100.64.1.2", "100.64.1.3"), transport.unicastSent.map { it.host })
        assertTrue(transport.lanSent.all { it.port == DiscoveryProtocol.PORT && it.data.contentEquals(probe) })
        assertTrue(transport.unicastSent.all { it.port == DiscoveryProtocol.PORT && it.data.contentEquals(probe) })
    }

    @Test
    fun directedBroadcastComputesSubnetBroadcast() {
        assertContentEquals(
            byteArrayOf(192.toByte(), 168.toByte(), 1, 255.toByte()),
            PrivateBroadcastTargets.directedBroadcast(byteArrayOf(192.toByte(), 168.toByte(), 1, 10), 24),
        )
        assertContentEquals(
            byteArrayOf(10, 0, 15, 255.toByte()),
            PrivateBroadcastTargets.directedBroadcast(byteArrayOf(10, 0, 5, 7), 20),
        )
        assertNull(PrivateBroadcastTargets.directedBroadcast(byteArrayOf(10, 0, 5, 7), 32))
        assertNull(PrivateBroadcastTargets.directedBroadcast(byteArrayOf(10, 0, 5, 7), 0))
    }

    private fun scanner(
        clock: ManualClock,
        transport: DiscoveryTransport,
        targets: () -> List<String> = { listOf("192.168.1.255") },
        nonceSource: () -> ByteArray,
    ): LanDiscoveryScanner = LanDiscoveryScanner(
        clock = clock,
        targets = targets,
        transport = transport,
        probeIntervalMs = 60_000L,
        expiryTickMs = 60_000L,
        readPollTimeoutMs = 1_000L,
        nonceSource = nonceSource,
    )

    private fun replyJson(
        nonce: String,
        serverId: String = "srv-1",
        name: String = "Studio Mac",
        host: String = "192.168.1.20",
        port: Int = 7420,
        fingerprint: String = FINGERPRINT_A,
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

    private fun fixedNonce(): ByteArray =
        ByteArray(DiscoveryProtocol.NONCE_BYTES) { index -> (index + 1).toByte() }

    private class ManualClock(var nowMs: Long = 1_000_000L) : DiscoveryClock {
        override fun nowEpochMs(): Long = nowMs
    }

    private data class SentPacket(val data: ByteArray, val host: String, val port: Int)

    private class FakeTransport : DiscoveryTransport {
        val sent = mutableListOf<SentPacket>()
        private val incoming = Channel<ReceivedDatagram>(Channel.UNLIMITED)

        override suspend fun send(data: ByteArray, host: String, port: Int) {
            sent += SentPacket(data, host, port)
        }

        override suspend fun receive(timeoutMs: Long): ReceivedDatagram? =
            withTimeoutOrNull(timeoutMs) { incoming.receive() }

        override fun close() {
            incoming.close()
        }
    }

    private class ReplyingTransport(
        private val reply: (ByteArray) -> ByteArray,
    ) : DiscoveryTransport {
        val sent = mutableListOf<SentPacket>()
        private val incoming = Channel<ReceivedDatagram>(Channel.UNLIMITED)

        override suspend fun send(data: ByteArray, host: String, port: Int) {
            sent += SentPacket(data, host, port)
            val nonceStart = DiscoveryProtocol.MAGIC.length
            val nonce = data.copyOfRange(nonceStart, nonceStart + DiscoveryProtocol.NONCE_BYTES)
            incoming.trySend(ReceivedDatagram(reply(nonce), "192.168.1.20"))
        }

        override suspend fun receive(timeoutMs: Long): ReceivedDatagram? =
            withTimeoutOrNull(timeoutMs) { incoming.receive() }

        override fun close() {
            incoming.close()
        }
    }

    /** Transport that records broadcast and unicast sends separately. */
    private class RoutingTransport : DiscoveryTransport {
        val lanSent = mutableListOf<SentPacket>()
        val unicastSent = mutableListOf<SentPacket>()
        private val incoming = Channel<ReceivedDatagram>(Channel.UNLIMITED)

        override suspend fun send(data: ByteArray, host: String, port: Int) {
            lanSent += SentPacket(data, host, port)
        }

        override suspend fun sendUnicast(data: ByteArray, host: String, port: Int) {
            unicastSent += SentPacket(data, host, port)
        }

        override suspend fun receive(timeoutMs: Long): ReceivedDatagram? =
            withTimeoutOrNull(timeoutMs) { incoming.receive() }

        override fun close() {
            incoming.close()
        }
    }

    /** Transport that throws IOException for [failingHost] and records every send attempt. */
    private class FlakyTransport(private val failingHost: String) : DiscoveryTransport {
        val attempts = mutableListOf<String>()
        val successfulHosts = mutableListOf<String>()
        private val incoming = Channel<ReceivedDatagram>(Channel.UNLIMITED)

        override suspend fun send(data: ByteArray, host: String, port: Int) {
            attempts += host
            if (host == failingHost) throw IOException("interface unavailable: $host")
            successfulHosts += host
        }

        override suspend fun receive(timeoutMs: Long): ReceivedDatagram? =
            withTimeoutOrNull(timeoutMs) { incoming.receive() }

        override fun close() {
            incoming.close()
        }
    }

    private companion object {
        const val FINGERPRINT_A =
            "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"
        const val FINGERPRINT_B =
            "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
}
