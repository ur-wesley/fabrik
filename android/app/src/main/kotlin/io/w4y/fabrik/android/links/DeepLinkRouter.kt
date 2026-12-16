package io.w4y.fabrik.android.links

import android.content.Intent
import java.net.URI
import java.net.URISyntaxException

/**
 * Safely extracts `fabrik://pair` deep links from Android intents.
 *
 * Any unrelated scheme, host or malformed URI is ignored so launcher and browser intents never
 * reach the pairing flow.
 */
object DeepLinkRouter {
    private const val SCHEME = "fabrik"
    private const val HOST = "pair"

    /** Returns the raw `fabrik://pair` URI carried by [intent], or null for unrelated intents. */
    fun extractPairLink(intent: Intent?): String? {
        val raw = intent?.data?.toString() ?: intent?.dataString ?: return null
        return filterPairLink(raw)
    }

    /** Validates and returns [raw] when it is a `fabrik://pair` URI, otherwise null. */
    fun filterPairLink(raw: String?): String? {
        val trimmed = raw?.trim().orEmpty()
        if (trimmed.isEmpty()) return null
        val parsed = try {
            URI(trimmed)
        } catch (_: URISyntaxException) {
            return null
        }
        val matches = parsed.scheme.equals(SCHEME, ignoreCase = true) &&
            parsed.host.equals(HOST, ignoreCase = true)
        return trimmed.takeIf { matches }
    }
}
