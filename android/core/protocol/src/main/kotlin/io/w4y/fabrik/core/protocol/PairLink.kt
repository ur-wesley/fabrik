package io.w4y.fabrik.core.protocol

import java.net.URI
import java.net.URISyntaxException
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.util.Locale

/** A parsed `fabrik://pair` link. */
data class PairLink(
    val wssUrl: String,
    val host: String,
    val port: Int,
    val fingerprint: String,
    val code: String,
)

/** Outcome of parsing a pair link without throwing. */
sealed interface PairLinkParseResult {
    data class Success(val link: PairLink) : PairLinkParseResult
    data class Failure(val message: String) : PairLinkParseResult
}

/** Builds and validates `fabrik://pair?u=<wss-url>&fp=<sha256>&c=<fbk-code>` links. */
object PairLinkParser {
    private const val SCHEME = "fabrik"
    private const val HOST = "pair"
    private const val LINK_PREFIX = "fabrik://pair"
    private const val WSS_SCHEME = "wss"
    private const val MIN_PORT = 1
    private const val MAX_PORT = 65535
    private const val HEX_RADIX = 16
    private val CODE_REGEX = Regex("^fbk-[a-z2-7]{26}$")
    private val FINGERPRINT_REGEX = Regex("^[0-9a-f]{64}$")
    private val SAFE_CHARS = ('A'..'Z').toSet() + ('a'..'z').toSet() +
        ('0'..'9').toSet() + setOf('-', '_', '.', '~')

    /** Formats a link exactly like Go `BuildPairLink`. */
    fun format(wssUrl: String, fingerprint: String, code: String): String =
        "$LINK_PREFIX?u=${queryEscape(wssUrl)}&fp=$fingerprint&c=${queryEscape(code)}"

    /** Formats an already parsed [PairLink]. */
    fun format(link: PairLink): String = format(link.wssUrl, link.fingerprint, link.code)

    /** Parses and validates a link, throwing [IllegalArgumentException] on invalid input. */
    fun parse(uri: String): PairLink = when (val result = parseResult(uri)) {
        is PairLinkParseResult.Success -> result.link
        is PairLinkParseResult.Failure -> throw IllegalArgumentException(result.message)
    }

    /** Parses and validates a link, returning a structured result instead of throwing. */
    @Suppress("ReturnCount")
    fun parseResult(rawUri: String): PairLinkParseResult {
        val parsed = try {
            URI(rawUri)
        } catch (_: URISyntaxException) {
            return PairLinkParseResult.Failure("pair link: not a valid URL")
        }
        if (!parsed.scheme.equals(SCHEME, ignoreCase = true) || parsed.host != HOST) {
            return PairLinkParseResult.Failure("pair link must start with fabrik://pair")
        }
        val query = parseQuery(parsed.rawQuery)
            ?: return PairLinkParseResult.Failure("pair link: invalid query encoding")
        val rawServer = query["u"]
            ?: return PairLinkParseResult.Failure(SERVER_URL_ERROR)
        val server = parseServerUrl(rawServer)
            ?: return PairLinkParseResult.Failure(SERVER_URL_ERROR)
        val fp = (query["fp"] ?: "").lowercase(Locale.ROOT)
        if (!FINGERPRINT_REGEX.matches(fp)) {
            return PairLinkParseResult.Failure(
                "pair link fp must be a 64-character hex SHA-256 fingerprint",
            )
        }
        val code = query["c"] ?: ""
        if (!CODE_REGEX.matches(code)) {
            return PairLinkParseResult.Failure("pair link c must be a fbk- pairing code")
        }
        return PairLinkParseResult.Success(
            PairLink(
                wssUrl = "wss://${server.authority}",
                host = server.host,
                port = server.port,
                fingerprint = fp,
                code = code,
            ),
        )
    }

    private const val SERVER_URL_ERROR =
        "pair link needs u=wss://host:port with no path, query, fragment or userinfo"

    private data class ParsedServer(val authority: String, val host: String, val port: Int)

    private fun parseQuery(rawQuery: String?): Map<String, String>? {
        if (rawQuery.isNullOrEmpty()) return emptyMap()
        val out = LinkedHashMap<String, String>()
        for (pair in rawQuery.split('&')) {
            if (pair.isEmpty()) continue
            val eq = pair.indexOf('=')
            val rawKey = if (eq >= 0) pair.substring(0, eq) else pair
            val rawValue = if (eq >= 0) pair.substring(eq + 1) else ""
            val key = decodeComponent(rawKey) ?: return null
            val value = decodeComponent(rawValue) ?: return null
            if (!out.containsKey(key)) out[key] = value
        }
        return out
    }

    private fun decodeComponent(value: String): String? = try {
        URLDecoder.decode(value, StandardCharsets.UTF_8)
    } catch (_: IllegalArgumentException) {
        null
    }

    private fun parseServerUrl(raw: String): ParsedServer? {
        val uri = try {
            URI(raw)
        } catch (_: URISyntaxException) {
            return null
        }
        val authority = if (isValidServerUri(uri, raw)) uri.rawAuthority else null
        val hostPort = authority?.let { splitAuthority(it) }
        val port = hostPort?.let { parsePort(it.second) }
        if (authority == null || hostPort == null || port == null) return null
        return ParsedServer(authority, hostPort.first, port)
    }

    private fun isValidServerUri(uri: URI, raw: String): Boolean {
        val schemeOk = uri.scheme.equals(WSS_SCHEME, ignoreCase = true)
        val noUserInfo = uri.rawUserInfo == null
        val noQuery = uri.rawQuery == null && !raw.endsWith("?")
        val noFragment = uri.rawFragment == null && !raw.contains("#")
        val path = uri.rawPath
        val pathOk = path.isNullOrEmpty() || path == "/"
        val authority = uri.rawAuthority
        val authorityOk = !authority.isNullOrEmpty() && !authority.contains('@')
        return schemeOk && noUserInfo && noQuery && noFragment && pathOk && authorityOk
    }

    private fun splitAuthority(authority: String): Pair<String, String>? {
        if (authority.startsWith("[")) return splitBracketedAuthority(authority)
        val colon = authority.lastIndexOf(':')
        if (colon <= 0) return null
        val host = authority.substring(0, colon)
        return if (host.contains(':')) null else host to authority.substring(colon + 1)
    }

    private fun splitBracketedAuthority(authority: String): Pair<String, String>? {
        val close = authority.indexOf(']')
        val rest = if (close > 1) authority.substring(close + 1) else ""
        if (close <= 1 || !rest.startsWith(":")) return null
        return authority.substring(1, close) to rest.substring(1)
    }

    private fun parsePort(portText: String): Int? {
        if (portText.isEmpty() || !portText.all { it.isDigit() }) return null
        val port = portText.toIntOrNull() ?: return null
        return port.takeIf { it in MIN_PORT..MAX_PORT }
    }

    private fun queryEscape(value: String): String {
        val bytes = value.toByteArray(StandardCharsets.UTF_8)
        val out = StringBuilder(bytes.size)
        for (byte in bytes) {
            val code = byte.toInt() and 0xFF
            val char = code.toChar()
            when {
                char in SAFE_CHARS -> out.append(char)
                char == ' ' -> out.append('+')
                else -> {
                    out.append('%')
                    out.append("0123456789ABCDEF"[code ushr 4])
                    out.append("0123456789ABCDEF"[code and HEX_RADIX - 1])
                }
            }
        }
        return out.toString()
    }
}
