package io.w4y.fabrik.feature.environments.viewmodel

import java.util.Locale

/** Result of interpreting the manual address / pasted link field. */
sealed interface ManualInputParseResult {
    /** The input is a `fabrik://pair...` link and should go through the pair-link flow. */
    data class PairLink(val raw: String) : ManualInputParseResult

    /**
     * The input is a bare `host[:port]`, `wss://host[:port]` or `https://host[:port]` address.
     * [explicitPort] is false when the port was omitted, so the controller may probe UDP 7421
     * first to learn a host's actual random TCP port.
     */
    data class Endpoint(
        val host: String,
        val port: Int,
        val explicitPort: Boolean,
    ) : ManualInputParseResult

    /** The input is not a usable address or pair link. */
    data class Failure(val detail: String) : ManualInputParseResult
}

/**
 * Smart parser for the manual / Tailscale input field. Accepts a pasted `fabrik://pair` link,
 * `host:port`, `wss://host:port` or `https://host:port`, with [DEFAULT_PORT] when the port is
 * omitted. Other schemes are rejected because Fabrik requires TLS.
 */
object ManualInputParser {
    /** Port used when the user omits one. */
    const val DEFAULT_PORT: Int = 7420

    private const val PAIR_PREFIX = "fabrik://"
    private const val WSS_PREFIX = "wss://"
    private const val HTTPS_PREFIX = "https://"
    private const val SCHEME_SEPARATOR = "://"
    private const val MIN_PORT = 1
    private const val MAX_PORT = 65535
    private const val EMPTY_MESSAGE =
        "Enter a host:port such as 100.64.0.1:7420, or paste a fabrik://pair link."
    private const val SCHEME_MESSAGE =
        "Fabrik requires TLS. Use host:port, wss://host:port, https://host:port, or a fabrik://pair link."
    private const val EMPTY_HOST_MESSAGE = "Enter a host, for example 100.64.0.1:7420."
    private const val INVALID_HOST_MESSAGE = "The host contains characters that are not valid in an address."
    private const val IPV6_MESSAGE = "Wrap IPv6 addresses in brackets, for example [fd7a::1]:7420."
    private const val PORT_MESSAGE = "The port must be a number between 1 and 65535."
    private val HOST_PATTERN = Regex("^[A-Za-z0-9._-]+$")
    private val IPV6_PATTERN = Regex("^[0-9A-Fa-f:.]+$")
    private val INVALID_AUTHORITY_CHARS = setOf('/', '?', '#', '@')

    /** Parses [raw] without throwing. */
    fun parse(raw: String): ManualInputParseResult {
        val input = raw.trim()
        return when {
            input.isEmpty() -> ManualInputParseResult.Failure(EMPTY_MESSAGE)
            input.startsWith(PAIR_PREFIX, ignoreCase = true) -> ManualInputParseResult.PairLink(input)
            else -> parseNonPairInput(input)
        }
    }

    private fun parseNonPairInput(input: String): ManualInputParseResult {
        val authority = stripScheme(input) ?: return ManualInputParseResult.Failure(SCHEME_MESSAGE)
        return when {
            authority.isEmpty() -> ManualInputParseResult.Failure(EMPTY_HOST_MESSAGE)
            authority.any { it in INVALID_AUTHORITY_CHARS || it.isWhitespace() } ->
                ManualInputParseResult.Failure(INVALID_HOST_MESSAGE)
            else -> parseAuthority(authority)
        }
    }

    private fun stripScheme(input: String): String? {
        val lower = input.lowercase(Locale.ROOT)
        return when {
            lower.startsWith(WSS_PREFIX) -> input.substring(WSS_PREFIX.length)
            lower.startsWith(HTTPS_PREFIX) -> input.substring(HTTPS_PREFIX.length)
            input.contains(SCHEME_SEPARATOR) -> null
            else -> input
        }
    }

    private fun parseAuthority(authority: String): ManualInputParseResult =
        if (authority.startsWith("[")) parseBracketedIpv6(authority) else parseHostPort(authority)

    private fun parseHostPort(authority: String): ManualInputParseResult {
        val colon = authority.lastIndexOf(':')
        val host = if (colon >= 0) authority.substring(0, colon) else authority
        val portText = if (colon >= 0) authority.substring(colon + 1) else null
        val hostError = validateHost(host)
        if (hostError != null) return ManualInputParseResult.Failure(hostError)
        val port = if (portText == null) DEFAULT_PORT else parsePort(portText)
        return if (port == null) {
            ManualInputParseResult.Failure(PORT_MESSAGE)
        } else {
            ManualInputParseResult.Endpoint(host, port, explicitPort = portText != null)
        }
    }

    private fun validateHost(host: String): String? = when {
        host.isEmpty() -> EMPTY_HOST_MESSAGE
        host.contains(':') -> IPV6_MESSAGE
        !HOST_PATTERN.matches(host) -> INVALID_HOST_MESSAGE
        else -> null
    }

    private fun parseBracketedIpv6(authority: String): ManualInputParseResult {
        val close = authority.indexOf(']')
        if (close <= 1) return ManualInputParseResult.Failure(IPV6_MESSAGE)
        val host = authority.substring(1, close)
        val rest = authority.substring(close + 1)
        if (!IPV6_PATTERN.matches(host)) return ManualInputParseResult.Failure(IPV6_MESSAGE)
        val port = when {
            rest.isEmpty() -> DEFAULT_PORT
            rest.startsWith(":") -> parsePort(rest.substring(1))
            else -> null
        } ?: return ManualInputParseResult.Failure(PORT_MESSAGE)
        return ManualInputParseResult.Endpoint(host, port, explicitPort = rest.isNotEmpty())
    }

    private fun parsePort(text: String): Int? {
        if (text.isEmpty() || !text.all { it.isDigit() }) return null
        val port = text.toIntOrNull() ?: return null
        return port.takeIf { it in MIN_PORT..MAX_PORT }
    }
}
