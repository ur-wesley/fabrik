package io.w4y.fabrik.feature.chat.ui.renderings

import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender

/**
 * Small in-memory LRU for inline HTML pages. The transcript only carries render references, so
 * this keeps scrolled/recomposed cards from re-reading the same page. Failures are never cached.
 */
internal class HtmlRenderCache(private val maxEntries: Int = DEFAULT_MAX_ENTRIES) {
    private val lock = Any()
    private val entries = LinkedHashMap<String, CanvasChatHTMLRender>()

    fun cached(sessionId: String, renderId: String): CanvasChatHTMLRender? = synchronized(lock) {
        val key = key(sessionId, renderId)
        val found = entries.remove(key) ?: return null
        entries[key] = found
        found
    }

    suspend fun load(
        sessionId: String,
        renderId: String,
        loader: suspend (String, String) -> CanvasChatHTMLRender?,
    ): CanvasChatHTMLRender? {
        cached(sessionId, renderId)?.let { return it }
        val loaded = loader(sessionId, renderId) ?: return null
        synchronized(lock) {
            val key = key(sessionId, renderId)
            entries.remove(key)
            entries[key] = loaded
            while (entries.size > maxEntries) {
                val oldest = entries.keys.firstOrNull() ?: break
                entries.remove(oldest)
            }
        }
        return loaded
    }

    fun clear() {
        synchronized(lock) { entries.clear() }
    }

    private fun key(sessionId: String, renderId: String): String = "$sessionId::$renderId"

    private companion object {
        const val DEFAULT_MAX_ENTRIES = 32
    }
}

/** Process-wide render cache used by [HtmlRenderCard]. */
internal object HtmlRenderCacheStore {
    private val cache = HtmlRenderCache()

    fun cached(sessionId: String, renderId: String): CanvasChatHTMLRender? =
        cache.cached(sessionId, renderId)

    suspend fun load(
        sessionId: String,
        renderId: String,
        loader: suspend (String, String) -> CanvasChatHTMLRender?,
    ): CanvasChatHTMLRender? = cache.load(sessionId, renderId, loader)
}
