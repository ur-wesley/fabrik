package io.w4y.fabrik.core.network.discovery

import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.util.Collections

/**
 * Tailscale address and interface helpers shared by discovery, the peer API client and the UI.
 *
 * Tailscale assigns IPv4 addresses from `100.64.0.0/10` and IPv6 addresses from
 * `fd7a:115c:a1e0::/48`. Android apps cannot run the `tailscale` CLI, so these checks look at
 * local network interfaces and address literals directly.
 */
object TailscaleNetwork {
    private const val BYTE_MASK = 0xFF
    private const val IPV4_PARTS = 4
    private const val MAX_PART_LENGTH = 3
    private const val IPV6_BYTES = 16
    private const val CGNAT_FIRST = 100
    private const val CGNAT_SECOND_MIN = 64
    private const val CGNAT_SECOND_MAX = 127
    private val IPV6_PREFIX = byteArrayOf(
        0xfd.toByte(),
        0x7a,
        0x11,
        0x5c,
        0xa1.toByte(),
        0xe0.toByte(),
    )

    /** Parses a Tailscale CGNAT IPv4 literal (`100.64.0.0/10`), or returns null. */
    fun parseTailscaleIpv4(host: String): InetAddress? {
        val octets = parseIpv4Octets(host.trim()) ?: return null
        val inRange = octets[0] == CGNAT_FIRST && octets[1] in CGNAT_SECOND_MIN..CGNAT_SECOND_MAX
        if (!inRange) return null
        val bytes = byteArrayOf(
            octets[0].toByte(),
            octets[1].toByte(),
            octets[2].toByte(),
            octets[3].toByte(),
        )
        return InetAddress.getByAddress(bytes)
    }

    /** Reports whether [host] is a Tailscale CGNAT IPv4 literal. */
    fun isTailscaleIpv4Host(host: String): Boolean = parseTailscaleIpv4(host) != null

    /** Reports whether [address] is an IPv4 address in `100.64.0.0/10`. */
    fun isTailscaleIpv4(address: InetAddress): Boolean =
        address is Inet4Address && isTailscaleIpv4Bytes(address.address)

    /** Reports whether [address] is an IPv6 address in `fd7a:115c:a1e0::/48`. */
    fun isTailscaleIpv6(address: InetAddress): Boolean =
        address is Inet6Address && isTailscaleIpv6Bytes(address.address)

    /** Reports whether any up, non-loopback interface has a Tailscale IPv4 or IPv6 address. */
    fun isTailscaleActive(
        interfaces: List<NetworkInterface> = listNetworkInterfaces(),
    ): Boolean = interfaces.any { iface ->
        iface.isUp && !iface.isLoopback && addressesOf(iface).any { address ->
            isTailscaleIpv4(address) || isTailscaleIpv6(address)
        }
    }

    /** Returns the local Tailscale CGNAT IPv4 addresses, so API peer discovery can skip this device. */
    fun localTailscaleIpv4s(
        interfaces: List<NetworkInterface> = listNetworkInterfaces(),
    ): Set<InetAddress> {
        val result = LinkedHashSet<InetAddress>()
        for (iface in interfaces) {
            if (!iface.isUp || iface.isLoopback) continue
            for (address in addressesOf(iface)) {
                if (isTailscaleIpv4(address)) result.add(address)
            }
        }
        return result
    }

    private fun parseIpv4Octets(host: String): IntArray? {
        val parts = host.split('.')
        if (parts.size != IPV4_PARTS) return null
        val octets = IntArray(IPV4_PARTS)
        for (index in parts.indices) {
            octets[index] = parseOctet(parts[index]) ?: return null
        }
        return octets
    }

    private fun parseOctet(part: String): Int? {
        if (part.isEmpty() || part.length > MAX_PART_LENGTH || !part.all { it.isDigit() }) return null
        return part.toIntOrNull()?.takeIf { it in 0..BYTE_MASK }
    }

    private fun isTailscaleIpv4Bytes(bytes: ByteArray): Boolean {
        if (bytes.size != IPV4_PARTS) return false
        val first = bytes[0].toInt() and BYTE_MASK
        val second = bytes[1].toInt() and BYTE_MASK
        return first == CGNAT_FIRST && second in CGNAT_SECOND_MIN..CGNAT_SECOND_MAX
    }

    private fun isTailscaleIpv6Bytes(bytes: ByteArray): Boolean {
        if (bytes.size != IPV6_BYTES) return false
        return IPV6_PREFIX.indices.all { bytes[it] == IPV6_PREFIX[it] }
    }

    private fun listNetworkInterfaces(): List<NetworkInterface> = try {
        Collections.list(NetworkInterface.getNetworkInterfaces())
    } catch (_: Exception) {
        emptyList()
    }

    private fun addressesOf(iface: NetworkInterface): List<InetAddress> = try {
        Collections.list(iface.inetAddresses)
    } catch (_: Exception) {
        emptyList()
    }
}
