package io.w4y.fabrik.core.network.discovery

import java.net.Inet4Address
import java.net.InetAddress
import java.net.InterfaceAddress
import java.net.NetworkInterface
import java.util.Collections

/**
 * Resolves the directed broadcast addresses of every active private IPv4 subnet on this device.
 *
 * Loopback, down interfaces, public addresses, IPv6 and `/32` host prefixes are skipped, mirroring
 * Go `remoteclient.ProbeTargets`.
 */
object PrivateBroadcastTargets {
    private const val BYTE_MASK = 0xFF
    private const val MIN_PREFIX_LENGTH = 1
    private const val MAX_PREFIX_LENGTH = 31
    private const val BITS_PER_BYTE = 8
    private const val IPV4_BYTES = 4

    /** Returns the directed broadcast hosts (`192.168.1.255`, ...) of all active private subnets. */
    fun resolve(): List<String> {
        val interfaces = try {
            NetworkInterface.getNetworkInterfaces()
        } catch (_: Exception) {
            null
        } ?: return emptyList()
        return resolve(Collections.list(interfaces))
    }

    internal fun resolve(interfaces: List<NetworkInterface>): List<String> {
        val targets = LinkedHashSet<String>()
        for (iface in interfaces) {
            if (!iface.isUp || iface.isLoopback) continue
            iface.interfaceAddresses
                .mapNotNull(::broadcastTargetOf)
                .forEach { targets.add(it) }
        }
        return targets.toList()
    }

    private fun broadcastTargetOf(address: InterfaceAddress): String? {
        val ipv4 = address.address as? Inet4Address ?: return null
        val bytes = ipv4.address
        if (!isPrivateIpv4(bytes)) return null
        val broadcast = directedBroadcast(bytes, address.networkPrefixLength.toInt()) ?: return null
        return InetAddress.getByAddress(broadcast).hostAddress
    }

    /** Returns the all-hosts address of [ipv4]/[prefixLength], or null when the input is invalid. */
    internal fun directedBroadcast(ipv4: ByteArray, prefixLength: Int): ByteArray? {
        if (ipv4.size != IPV4_BYTES || prefixLength !in MIN_PREFIX_LENGTH..MAX_PREFIX_LENGTH) return null
        val address = ((ipv4[0].toInt() and BYTE_MASK) shl 24) or
            ((ipv4[1].toInt() and BYTE_MASK) shl 16) or
            ((ipv4[2].toInt() and BYTE_MASK) shl BITS_PER_BYTE) or
            (ipv4[3].toInt() and BYTE_MASK)
        val mask = (-1) shl (32 - prefixLength)
        val broadcast = (address and mask) or mask.inv()
        return byteArrayOf(
            (broadcast ushr 24).toByte(),
            (broadcast ushr 16).toByte(),
            (broadcast ushr BITS_PER_BYTE).toByte(),
            broadcast.toByte(),
        )
    }

    private fun isPrivateIpv4(bytes: ByteArray): Boolean {
        val first = bytes[0].toInt() and BYTE_MASK
        val second = bytes[1].toInt() and BYTE_MASK
        return when {
            first == 10 -> true
            first == 172 && second in 16..31 -> true
            first == 192 && second == 168 -> true
            else -> false
        }
    }
}
