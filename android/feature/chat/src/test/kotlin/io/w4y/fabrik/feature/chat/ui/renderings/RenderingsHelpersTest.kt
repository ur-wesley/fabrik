package io.w4y.fabrik.feature.chat.ui.renderings

import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class RenderingsHelpersTest {
    @Test
    fun parsesCsvWithQuotesEscapedQuotesAndEmbeddedNewlines() {
        val csv = "name,note,count\n\"Ada, A.\",\"said \"\"hi\"\"\",2\nGrace,\"line1\nline2\",3\n"
        val rows = parseDelimitedTable(csv, ',')
        assertEquals(3, rows.size)
        assertEquals(listOf("name", "note", "count"), rows[0])
        assertEquals(listOf("Ada, A.", "said \"hi\"", "2"), rows[1])
        assertEquals(listOf("Grace", "line1\nline2", "3"), rows[2])
    }

    @Test
    fun parsesTsvCrlfBomAndTrailingEmptyFields() {
        val tsv = "\uFEFFa\tb\r\n1\t\r\n"
        val rows = parseDelimitedTable(tsv, '\t')
        assertEquals(2, rows.size)
        assertEquals(listOf("a", "b"), rows[0])
        assertEquals(listOf("1", ""), rows[1])
        assertEquals('\t', artifactTableDelimiter("data/metrics.tsv"))
        assertEquals(',', artifactTableDelimiter("data/metrics.csv"))
        assertTrue(parseDelimitedTable("", ',').isEmpty())
    }

    @Test
    fun renderCacheLoadsOnceAndEvictsLeastRecentlyUsed() = runBlocking {
        val cache = HtmlRenderCache(maxEntries = 2)
        var loads = 0
        val loader: suspend (String, String) -> CanvasChatHTMLRender? = { session, id ->
            loads += 1
            CanvasChatHTMLRender(id = id, sessionId = session, title = id)
        }
        assertEquals("a", cache.load("s", "a", loader)?.id)
        assertEquals("a", cache.load("s", "a", loader)?.id)
        assertEquals("a", cache.cached("s", "a")?.id)
        assertEquals(1, loads)

        cache.load("s", "b", loader)
        // Touch "a" so "b" becomes the LRU entry.
        cache.cached("s", "a")
        cache.load("s", "c", loader)
        assertEquals("a", cache.cached("s", "a")?.id)
        assertEquals("c", cache.cached("s", "c")?.id)
        assertEquals(null, cache.cached("s", "b"))
    }

    @Test
    fun renderCacheDoesNotCacheFailures() = runBlocking {
        val cache = HtmlRenderCache(maxEntries = 2)
        var attempts = 0
        assertEquals(
            null,
            cache.load("s", "missing") { _, _ ->
                attempts += 1
                null
            },
        )
        assertEquals(1, attempts)
        val recovered = cache.load("s", "missing") { session, id ->
            attempts += 1
            CanvasChatHTMLRender(id = id, sessionId = session, title = "Recovered")
        }
        assertEquals("Recovered", recovered?.title)
        assertEquals(2, attempts)
    }
}
