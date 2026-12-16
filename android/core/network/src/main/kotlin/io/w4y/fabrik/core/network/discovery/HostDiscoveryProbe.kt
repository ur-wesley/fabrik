package io.w4y.fabrik.core.network.discovery

import io.w4y.fabrik.core.protocol.DiscoveryProtocol
import io.w4y.fabrik.core.protocol.HexCodec
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerializationException
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.SocketTimeoutException
import java.security.SecureRandom
import kotlin.text.CharCategory

/** Unicast discovery seam used to find a Fabrik host's actual TCP port on UDP 7421. */
interface HostProbe {
    /**
     * Sends one unicast `FBKD1` probe to [host] on UDP 7421 and returns the answering server,
     * or null when the host does not answer before [timeoutMs] elapses.
     */
    suspend fun probeHost(host: String, timeoutMs: Long = DEFAULT_TIMEOUT_MS): DiscoveredServer?

    companion object {
        const val DEFAULT_TIMEOUT_MS: Long = 1_500L
    }
}

/**
 * Production [HostProbe]: resolves [host] (including MagicDNS names) and exchanges one unicast
 * `FBKD1` probe with UDP 7421. The reply's matching nonce is required; its port and fingerprint
 * are the host's real TCP port and certificate fingerprint, even when the TCP port was random.
 */
class HostDiscoveryProbe(
    private val port: Int = DiscoveryProtocol.PORT,
    private val nonceSource: () -> ByteArray = { secureNonce() },
    private val nowMs: () -> Long = { System.currentTimeMillis() },
    private val resolver: (String) -> InetAddress = { InetAddress.getByName(it) },
) : HostProbe {
    override suspend fun probeHost(host: String, timeoutMs: Long): DiscoveredServer? =
        withContext(Dispatchers.IO) {
            val address = try {
                resolver(host)
            } catch (_: IOException) {
                return@withContext null
            }
            val nonce = nonceSource()
            require(nonce.size == DiscoveryProtocol.NONCE_BYTES) {
                "discovery nonce must be ${DiscoveryProtocol.NONCE_BYTES} bytes"
            }
            val socket = try {
                DatagramSocket()
            } catch (_: IOException) {
                return@withContext null
            }
            try {
                exchange(socket, address, host, nonce, timeoutMs)
            } catch (_: IOException) {
                null
            } finally {
                runCatching { socket.close() }
            }
        }

    private fun exchange(
        socket: DatagramSocket,
        address: InetAddress,
        probedHost: String,
        nonce: ByteArray,
        timeoutMs: Long,
    ): DiscoveredServer? {
        socket.connect(address, port)
        val probe = DiscoveryProtocol.encodeProbe(nonce)
        socket.send(DatagramPacket(probe, probe.size, address, port))
        val deadline = System.nanoTime() + timeoutMs.coerceAtLeast(1L) * NANOS_PER_MS
        val buffer = ByteArray(READ_BUFFER_BYTES)
        while (true) {
            val remainingMs = (deadline - System.nanoTime()) / NANOS_PER_MS
            if (remainingMs <= 0L) return null
            socket.soTimeout = remainingMs.coerceIn(1L, Int.MAX_VALUE.toLong()).toInt()
            val packet = DatagramPacket(buffer, buffer.size)
            try {
                socket.receive(packet)
            } catch (_: SocketTimeoutException) {
                return null
            }
            val reply = parseReply(packet.data.copyOf(packet.length), nonce, probedHost)
            if (reply != null) return reply
        }
    }

    private fun parseReply(raw: ByteArray, nonce: ByteArray, probedHost: String): DiscoveredServer? {
        val reply = try {
            DiscoveryProtocol.decodeReply(raw)
        } catch (_: SerializationException) {
            null
        } catch (_: IllegalArgumentException) {
            null
        } ?: return null
        if (reply.version != EXPECTED_VERSION || reply.serverId.isEmpty()) return null
        if (reply.port !in MIN_PORT..MAX_PORT) return null
        if (!nonceMatches(reply.nonce, nonce)) return null
        val replyHost = reply.host.trim()
        val host = if (replyHost.isNotEmpty() && DiscoveryAddressPolicy.isIpLiteral(replyHost)) {
            replyHost
        } else {
            probedHost
        }
        return DiscoveredServer(
            serverId = reply.serverId,
            name = displayName(reply.name, host, reply.port),
            host = host,
            port = reply.port,
            fingerprint = reply.fingerprint,
            appVersion = reply.appVersion,
            approval = reply.approval,
            lastSeenEpochMs = nowMs(),
        )
    }

    private fun nonceMatches(replyNonce: String, nonce: ByteArray): Boolean =
        HexCodec.encode(nonce).equals(replyNonce.trim(), ignoreCase = true)

    private fun displayName(raw: String, host: String, port: Int): String {
        val builder = StringBuilder()
        for (character in raw) {
            if (builder.length >= MAX_NAME_LENGTH) break
            if (!character.isISOControl() && character.category != CharCategory.FORMAT) {
                builder.append(character)
            }
        }
        val trimmed = builder.toString().trim()
        return if (trimmed.isEmpty()) "$host:$port" else trimmed
    }

    private companion object {
        const val EXPECTED_VERSION = 1
        const val MIN_PORT = 1
        const val MAX_PORT = 65_535
        const val MAX_NAME_LENGTH = 64
        const val READ_BUFFER_BYTES = 2048
        const val NANOS_PER_MS = 1_000_000L

        fun secureNonce(): ByteArray =
            ByteArray(DiscoveryProtocol.NONCE_BYTES).also { SecureRandom().nextBytes(it) }
    }
}
