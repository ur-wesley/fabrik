package io.w4y.fabrik.core.network.discovery

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.IOException
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.SocketTimeoutException

/** Injectable clock so discovery tests can advance time without sleeping. */
fun interface DiscoveryClock {
    fun nowEpochMs(): Long
}

/** Production wall clock. */
object SystemDiscoveryClock : DiscoveryClock {
    override fun nowEpochMs(): Long = System.currentTimeMillis()
}

/** One UDP datagram received by the scanner's socket. */
class ReceivedDatagram(
    val data: ByteArray,
    val sourceHost: String,
)

/**
 * UDP transport seam for [LanDiscoveryScanner]. Production uses [UdpDiscoveryTransport];
 * unit tests inject an in-memory fake so no real Wi-Fi or sockets are touched.
 *
 * [send] is used for LAN broadcast targets and [sendUnicast] for Tailscale peer unicast targets.
 * On Android the two routes use different sockets so a Tailscale VPN does not swallow LAN
 * broadcasts; test fakes can keep the default [sendUnicast] implementation.
 */
interface DiscoveryTransport {
    suspend fun send(data: ByteArray, host: String, port: Int)

    /** Sends a unicast probe; defaults to [send] for transports that use a single socket. */
    suspend fun sendUnicast(data: ByteArray, host: String, port: Int) = send(data, host, port)

    /** Waits up to [timeoutMs] for one datagram, or returns null when the timeout elapses. */
    suspend fun receive(timeoutMs: Long): ReceivedDatagram?

    fun close()
}

/** DatagramSocket-backed transport with broadcast enabled for directed subnet broadcasts. */
class UdpDiscoveryTransport(
    private val socket: DatagramSocket = createDiscoverySocket(broadcast = true),
) : DiscoveryTransport {
    override suspend fun send(data: ByteArray, host: String, port: Int) = withContext(Dispatchers.IO) {
        sendDatagram(socket, data, host, port)
    }

    override suspend fun receive(timeoutMs: Long): ReceivedDatagram? = withContext(Dispatchers.IO) {
        receiveDatagram(socket, timeoutMs)
    }

    override fun close() {
        runCatching { socket.close() }
    }
}

/**
 * Two-socket transport: LAN broadcasts go out through [lanSocket] (bound to Wi-Fi on Android)
 * and Tailscale unicast probes through [unicastSocket] (routed through the VPN). Receives poll
 * the LAN socket for half the timeout and the unicast socket for the remainder.
 */
class DualUdpDiscoveryTransport(
    private val lanSocket: DatagramSocket,
    private val unicastSocket: DatagramSocket,
) : DiscoveryTransport {
    init {
        runCatching { lanSocket.broadcast = true }
    }

    override suspend fun send(data: ByteArray, host: String, port: Int) = withContext(Dispatchers.IO) {
        sendDatagram(lanSocket, data, host, port)
    }

    override suspend fun sendUnicast(data: ByteArray, host: String, port: Int) = withContext(Dispatchers.IO) {
        sendDatagram(unicastSocket, data, host, port)
    }

    override suspend fun receive(timeoutMs: Long): ReceivedDatagram? = withContext(Dispatchers.IO) {
        val total = timeoutMs.coerceAtLeast(1L)
        val lanWait = (total / 2).coerceAtLeast(1L)
        receiveDatagram(lanSocket, lanWait)
            ?: receiveDatagram(unicastSocket, (total - lanWait).coerceAtLeast(1L))
    }

    override fun close() {
        runCatching { lanSocket.close() }
        runCatching { unicastSocket.close() }
    }
}

internal fun createDiscoverySocket(broadcast: Boolean): DatagramSocket =
    DatagramSocket(null).apply {
        reuseAddress = true
        this.broadcast = broadcast
        bind(InetSocketAddress(0))
    }

private fun sendDatagram(socket: DatagramSocket, data: ByteArray, host: String, port: Int) {
    val address = InetAddress.getByName(host)
    socket.send(DatagramPacket(data, data.size, address, port))
}

private fun receiveDatagram(socket: DatagramSocket, timeoutMs: Long): ReceivedDatagram? {
    val buffer = ByteArray(READ_BUFFER_BYTES)
    val packet = DatagramPacket(buffer, buffer.size)
    socket.soTimeout = timeoutMs.coerceIn(1L, Int.MAX_VALUE.toLong()).toInt()
    return try {
        socket.receive(packet)
        ReceivedDatagram(
            data = packet.data.copyOf(packet.length),
            sourceHost = packet.address?.hostAddress.orEmpty(),
        )
    } catch (_: SocketTimeoutException) {
        null
    } catch (_: IOException) {
        null
    }
}

private const val READ_BUFFER_BYTES = 2048
