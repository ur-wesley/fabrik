package io.w4y.fabrik.android.links

import android.app.Activity
import android.content.Context
import android.content.Intent
import androidx.core.net.toUri
import java.net.URI
import java.net.URISyntaxException
import java.util.Locale

/**
 * Policy for links tapped inside chat markdown.
 *
 * Only plain `http://` and `https://` URLs with a host are allowed; `javascript:`, `file:`,
 * `content:`, `intent:`, blank and malformed URLs are rejected before any intent is fired.
 */
object ExternalLinkPolicy {
    private val ALLOWED_SCHEMES = setOf("http", "https")

    /** True only for absolute `http`/`https` URLs that carry a non-blank host. */
    fun isSafeExternalUrl(url: String): Boolean {
        val trimmed = url.trim()
        if (trimmed.isEmpty()) return false
        val parsed = try {
            URI(trimmed)
        } catch (_: URISyntaxException) {
            return false
        }
        val scheme = parsed.scheme?.lowercase(Locale.ROOT)
        return scheme in ALLOWED_SCHEMES && !parsed.host.isNullOrBlank()
    }

    /**
     * Opens [url] in the user's browser when it passes [isSafeExternalUrl]. Never throws; returns
     * true when the browser intent was launched.
     */
    fun openExternalLink(context: Context, url: String): Boolean {
        val trimmed = url.trim()
        if (!isSafeExternalUrl(trimmed)) return false
        return runCatching {
            val intent = Intent(Intent.ACTION_VIEW, trimmed.toUri())
            if (context !is Activity) {
                intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            context.startActivity(intent)
            true
        }.getOrDefault(false)
    }
}
