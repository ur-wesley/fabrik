package io.w4y.fabrik.core.network.discovery

import java.net.InetAddress
import java.net.UnknownHostException

/**
 * Validation of discovery reply hosts and source addresses.
 *
 * Sources are restricted to loopback, Tailscale CGNAT (`100.64.0.0/10`) and private LAN ranges,
 * matching Go `remoteserver.AllowedIP`.
 */
internal object DiscoveryAddressPolicy {
    private const val BYTE_MASK = 0xFF
    private const val IPV4_BYTES = 4
    private const val IPV6_BYTES = 16
    private const val IPV4_MAPPED_PREFIX = 10
    private const val MAX_IPV4_PART = 255
    private const val MAX_PART_LENGTH = 3

    /** Reports whether [host] is a plain IP literal (no zone, brackets, hostname or port). */
    fun isIpLiteral(host: String): Boolean = parseLiteral(host) != null

    /** Reports whether a reply from [host] is allowed to be listed. */
    fun isAllowedSource(host: String): Boolean {
        val bytes = parseLiteral(host)?.address ?: return false
        val normalized = unmapIpv4(bytes)
        return when (normalized.size) {
            IPV4_BYTES -> isAllowedV4(normalized)
            IPV6_BYTES -> isAllowedV6(normalized)
            else -> false
        }
    }

    /** Reports whether [ipv4] is in RFC 1918 private space (used for directed broadcast targets). */
    fun isPrivateV4(ipv4: ByteArray): Boolean {
        if (ipv4.size != IPV4_BYTES) return false
        val first = ipv4[0].toInt() and BYTE_MASK
        val second = ipv4[1].toInt() and BYTE_MASK
        return when {
            first == 10 -> true
            first == 172 && second in 16..31 -> true
            first == 192 && second == 168 -> true
            else -> false
        }
    }

    private fun parseLiteral(value: String): InetAddress? {
        val trimmed = value.trim()
        if (trimmed.isEmpty()) return null
        val forbidden = trimmed.any { it == '[' || it == ']' || it == '%' || it == '/' }
        if (forbidden) return null
        if (trimmed.contains(':')) {
            return parseIpv6Literal(trimmed)
        }
        return parseIpv4Literal(trimmed)
    }

    private fun parseIpv4Literal(text: String): InetAddress? {
        val parts = text.split('.')
        if (parts.size != IPV4_BYTES) return null
        val numbers = IntArray(IPV4_BYTES)
        for (index in parts.indices) {
            numbers[index] = parseIpv4Part(parts[index]) ?: return null
        }
        return InetAddress.getByAddress(
            byteArrayOf(
                numbers[0].toByte(),
                numbers[1].toByte(),
                numbers[2].toByte(),
                numbers[3].toByte(),
            ),
        )
    }

    private fun parseIpv4Part(part: String): Int? {
        if (part.isEmpty() || part.length > MAX_PART_LENGTH || !part.all { it.isDigit() }) return null
        val number = part.toIntOrNull() ?: return null
        return number.takeIf { it in 0..MAX_IPV4_PART }
    }

    private fun parseIpv6Literal(text: String): InetAddress? {
        val allowed = text.all { it.isDigit() || it == ':' || it == '.' || it in 'a'..'f' || it in 'A'..'F' }
        if (!allowed) return null
        return try {
            InetAddress.getByName(text)
        } catch (_: UnknownHostException) {
            null
        }
    }

    private fun unmapIpv4(bytes: ByteArray): ByteArray {
        if (bytes.size != IPV6_BYTES) return bytes
        val mapped = (0 until IPV4_MAPPED_PREFIX).all { bytes[it].toInt() == 0 } &&
            bytes[10].toInt() == -1 && bytes[11].toInt() == -1
        return if (mapped) bytes.copyOfRange(12, IPV6_BYTES) else bytes
    }

    private fun isAllowedV4(ipv4: ByteArray): Boolean {
        if (ipv4.size != IPV4_BYTES) return false
        val first = ipv4[0].toInt() and BYTE_MASK
        val second = ipv4[1].toInt() and BYTE_MASK
        return when {
            first == 127 -> true
            isPrivateV4(ipv4) -> true
            first == 100 && second in 64..127 -> true
            else -> false
        }
    }

    private fun isAllowedV6(ipv6: ByteArray): Boolean {
        if (ipv6.size != IPV6_BYTES) return false
        val loopback = ipv6.take(15).all { it.toInt() == 0 } && ipv6[15].toInt() == 1
        val uniqueLocal = (ipv6[0].toInt() and 0xFE) == 0xFC
        return loopback || uniqueLocal
    }
}
