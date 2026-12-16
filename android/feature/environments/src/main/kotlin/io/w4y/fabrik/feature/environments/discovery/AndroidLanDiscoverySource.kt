package io.w4y.fabrik.feature.environments.discovery

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import io.w4y.fabrik.core.network.discovery.DiscoveryTransport
import io.w4y.fabrik.core.network.discovery.DualUdpDiscoveryTransport
import io.w4y.fabrik.core.network.discovery.LanDiscoveryScanner
import io.w4y.fabrik.core.network.discovery.PrivateBroadcastTargets
import io.w4y.fabrik.core.network.discovery.TailscaleNetwork
import io.w4y.fabrik.core.network.discovery.TailscalePeerClient
import io.w4y.fabrik.core.network.discovery.UdpDiscoveryTransport
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import java.io.IOException
import java.net.DatagramSocket
import java.net.InetSocketAddress

/**
 * Android [EnvironmentDiscoverySource] that wraps [LanDiscoveryScanner.observeServers] with a
 * non-reference-counted Wi-Fi multicast lock.
 *
 * LAN broadcasts use a Wi-Fi-bound socket while Tailscale unicast probes use the default
 * (VPN-routed) socket, so a Tailscale VpnService does not swallow LAN broadcasts. Unicast targets
 * include Tailscale API peers (when configured) and every saved Tailscale `100.x.y.z` host.
 * When Wi-Fi or the lock is unavailable (for example on an emulator) the scan still runs.
 */
class AndroidLanDiscoverySource(
    context: Context,
    private val repository: EnvironmentRepository,
    private val tailscalePeerClient: TailscalePeerClient = TailscalePeerClient(),
    private val scanner: LanDiscoveryScanner? = null,
) : EnvironmentDiscoverySource {
    private val appContext = context.applicationContext

    private val defaultScanner: LanDiscoveryScanner by lazy {
        LanDiscoveryScanner(
            targets = { PrivateBroadcastTargets.resolve() },
            unicastTargets = { resolveUnicastTargets() },
            transportFactory = { createTransport() },
        )
    }

    override fun observeServers(): Flow<List<DiscoveredServer>> = flow {
        val lock = acquireMulticastLock()
        try {
            (scanner ?: defaultScanner).observeServers().collect { servers -> emit(servers) }
        } finally {
            releaseMulticastLock(lock)
        }
    }

    private suspend fun resolveUnicastTargets(): List<String> {
        val savedHosts = repository.environments.value.mapNotNull { environment ->
            TailscaleNetwork.parseTailscaleIpv4(environment.host)?.hostAddress
        }
        val apiKey = repository.tailscaleApiKey()
        val apiHosts = if (apiKey != null) {
            tailscalePeerClient.fetchOnlinePeerIpv4s(apiKey).mapNotNull { it.hostAddress }
        } else {
            emptyList()
        }
        return (savedHosts + apiHosts).distinct()
    }

    private fun createTransport(): DiscoveryTransport {
        val lanSocket = runCatching { createWifiBoundSocket() }.getOrNull()
        val unicastSocket = runCatching { createDefaultSocket(broadcast = false) }.getOrNull()
        if (lanSocket != null && unicastSocket != null) {
            return DualUdpDiscoveryTransport(lanSocket, unicastSocket)
        }
        runCatching { lanSocket?.close() }
        runCatching { unicastSocket?.close() }
        return runCatching { UdpDiscoveryTransport() }
            .getOrElse { DualUdpDiscoveryTransport(newFallback(), newFallback()) }
    }

    private fun createWifiBoundSocket(): DatagramSocket {
        val socket = DatagramSocket(null)
        try {
            socket.reuseAddress = true
            socket.broadcast = true
            runCatching {
                val wifi = wifiNetwork()
                if (wifi != null) wifi.bindSocket(socket)
            }
            socket.bind(InetSocketAddress(0))
            return socket
        } catch (error: IOException) {
            runCatching { socket.close() }
            throw error
        }
    }

    private fun createDefaultSocket(broadcast: Boolean): DatagramSocket =
        DatagramSocket(null).apply {
            reuseAddress = true
            this.broadcast = broadcast
            bind(InetSocketAddress(0))
        }

    private fun newFallback(): DatagramSocket = createDefaultSocket(broadcast = false)

    private fun wifiNetwork(): Network? {
        val manager = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            ?: return null
        return manager.allNetworks.firstOrNull { network ->
            val capabilities = manager.getNetworkCapabilities(network) ?: return@firstOrNull false
            capabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) &&
                !capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
        }
    }

    private fun acquireMulticastLock(): WifiManager.MulticastLock? = try {
        val wifi = appContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
        val lock = wifi?.createMulticastLock(MULTICAST_LOCK_TAG)
        lock?.apply {
            setReferenceCounted(false)
            acquire()
        }
    } catch (_: SecurityException) {
        null
    }

    private fun releaseMulticastLock(lock: WifiManager.MulticastLock?) {
        if (lock == null || !lock.isHeld) return
        runCatching { lock.release() }
    }

    private companion object {
        const val MULTICAST_LOCK_TAG = "fabrik-lan-discovery"
    }
}
