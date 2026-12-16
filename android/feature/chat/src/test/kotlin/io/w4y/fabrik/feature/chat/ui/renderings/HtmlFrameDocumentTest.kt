package io.w4y.fabrik.feature.chat.ui.renderings

import io.w4y.fabrik.core.designsystem.theme.fabrikDarkColors
import io.w4y.fabrik.core.designsystem.theme.fabrikLightColors
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class HtmlFrameDocumentTest {
    private val dark = fabrikDarkColors()
    private val light = fabrikLightColors()

    @Test
    fun themeVariablesCoverEveryDesktopKeyAndBothSchemes() {
        for (colors in listOf(light, dark)) {
            val variables = buildHtmlFrameThemeVariables(colors)
            assertEquals(HTML_FRAME_THEME_KEYS.size, variables.size)
            assertTrue(HTML_FRAME_THEME_KEYS.size >= 39)
            for (key in HTML_FRAME_THEME_KEYS) {
                assertTrue(variables.containsKey(key), "missing $key")
                assertTrue(variables.getValue(key).isNotBlank(), "blank $key")
                assertTrue(key.matches(Regex("^--[a-z0-9-]+$")), "bad key $key")
            }
            assertTrue(variables.containsKey("--accent"))
            assertTrue(variables.containsKey("--chart-1"))
            assertTrue(variables.containsKey("--chart-6"))
            assertFalse(variables.containsKey("--fg"))
            assertFalse(variables.containsKey("--danger"))
        }
    }

    @Test
    fun themeValuesAreInjectionSafe() {
        for (colors in listOf(light, dark)) {
            for (value in buildHtmlFrameThemeVariables(colors).values) {
                assertFalse(value.contains(';') || value.contains('{') || value.contains('}') || value.contains('<'))
            }
        }
    }

    @Test
    fun buildsFragmentWithExactCspThemeAndBridge() {
        val html = "<p class=\"probe\">hello chart</p>"
        val doc = buildHtmlFrameDocument(html, dark)
        assertTrue(doc.startsWith("<!DOCTYPE html>"))
        assertTrue(doc.contains("http-equiv=\"Content-Security-Policy\""))
        assertTrue(doc.contains(HTML_FRAME_CSP))
        assertTrue(HTML_FRAME_CSP.contains("connect-src 'none'"))
        assertTrue(HTML_FRAME_CSP.contains("form-action 'none'"))
        assertTrue(HTML_FRAME_CSP.contains("frame-ancestors 'none'"))
        assertTrue(doc.contains("id=\"fabrik-theme\""))
        assertTrue(doc.contains("color-scheme:dark"))
        assertTrue(doc.contains("--foreground:"))
        assertTrue(doc.contains("--chart-6:"))
        assertTrue(doc.contains("id=\"fabrik-base\""))
        assertTrue(doc.contains(HTML_FRAME_BASE_CSS))
        assertTrue(doc.contains("<body>$html</body>"))
        assertTrue(doc.contains("FabrikBridge"))
        assertTrue(doc.contains("postMessage"))
        assertTrue(doc.contains("ResizeObserver"))
        assertTrue(doc.contains("ui/notifications/size-changed"))
        assertTrue(doc.contains("ui/open-link"))
        assertTrue(doc.contains("ui/message"))
    }

    @Test
    fun injectsThemeIntoExistingHeadOfFullDocument() {
        val html = "<!doctype html><html><head><title>x</title></head><body><p>hi</p></body></html>"
        val doc = buildHtmlFrameDocument(html, light)
        assertEquals(1, Regex("<html", RegexOption.IGNORE_CASE).findAll(doc).count())
        assertTrue(doc.indexOf("fabrik-theme") > doc.indexOf("<head>"))
        assertTrue(doc.indexOf("fabrik-theme") < doc.indexOf("<title>"))
        assertTrue(doc.contains("<p>hi</p>"))
        assertTrue(doc.contains("color-scheme:light"))
    }

    @Test
    fun addsHeadWhenFullDocumentLacksOne() {
        val html = "<html lang=\"en\"><body><p>x</p></body></html>"
        val doc = buildHtmlFrameDocument(html, dark)
        assertEquals(1, Regex("<html", RegexOption.IGNORE_CASE).findAll(doc).count())
        assertTrue(doc.contains("<head>"))
        assertTrue(doc.indexOf("<head>") < doc.indexOf("fabrik-theme"))
        assertTrue(doc.indexOf("fabrik-theme") < doc.indexOf("<body>"))
    }

    @Test
    fun parsesSizeOpenLinkAndMessageBridgeEvents() {
        val size = assertNotNull(
            parseFrameBridgeMessage(
                """{"jsonrpc":"2.0","method":"ui/notifications/size-changed",""" +
                    """"params":{"height":812.4}}""",
            ),
        )
        assertEquals(FrameBridgeEvent.SizeChanged(812), size)
        val clamped = assertNotNull(
            parseFrameBridgeMessage("""{"method":"ui/notifications/size-changed","params":{"height":9999}}"""),
        )
        assertEquals(FrameBridgeEvent.SizeChanged(2000), clamped)

        val link = assertNotNull(
            parseFrameBridgeMessage(
                """{"jsonrpc":"2.0","method":"ui/open-link","params":{"url":"https://fabrik.dev"}}""",
            ),
        )
        assertEquals(FrameBridgeEvent.OpenLink("https://fabrik.dev"), link)

        val message = assertNotNull(
            parseFrameBridgeMessage(
                """{"jsonrpc":"2.0","method":"ui/message","params":{"prompt":"Run it","mode":"draft"}}""",
            ),
        )
        assertEquals(FrameBridgeEvent.Message("Run it", "draft"), message)

        val contentMessage = assertNotNull(
            parseFrameBridgeMessage(
                """{"method":"ui/message","params":{"content":[{"type":"text","text":"Hi"}]}}""",
            ),
        )
        assertEquals(FrameBridgeEvent.Message("Hi", "send"), contentMessage)

        assertNull(parseFrameBridgeMessage("not json"))
        assertNull(parseFrameBridgeMessage("""{"method":"ui/notifications/size-changed","params":{"height":0}}"""))
        assertNull(parseFrameBridgeMessage("""{"method":"ui/open-link","params":{}}"""))
        assertNull(parseFrameBridgeMessage("""{"method":"ui/message","params":{}}"""))
        assertNull(parseFrameBridgeMessage("""{"method":"other"}"""))
    }

    @Test
    fun validatesSafeExternalHttpUrlsOnly() {
        assertTrue(isSafeExternalHttpUrl("https://fabrik.dev/docs"))
        assertTrue(isSafeExternalHttpUrl("http://192.168.1.20:8080"))
        assertFalse(isSafeExternalHttpUrl("javascript:alert(1)"))
        assertFalse(isSafeExternalHttpUrl("file:///etc/passwd"))
        assertFalse(isSafeExternalHttpUrl("data:text/html,hi"))
        assertFalse(isSafeExternalHttpUrl("https://"))
        assertFalse(isSafeExternalHttpUrl(""))
    }

    @Test
    fun frameHeightGuardClampsAndFreezesRunawayGrowth() {
        val guard = FrameHeightGuard(10)
        assertEquals(80, guard.height)
        assertEquals(2000, guard.accept(9999, 0L))
        guard.reset(120)
        assertEquals(120, guard.height)
        var now = 1_000L
        repeat(20) {
            now += 10L
            guard.accept(guard.height + 5, now)
        }
        assertFalse(guard.frozen)
        guard.accept(guard.height + 5, now + 10L)
        assertTrue(guard.frozen)
        val frozenHeight = guard.height
        assertEquals(frozenHeight, guard.accept(1999, now + 20L))
    }

    @Test
    fun mermaidDocumentLoadsCdnAndHasOfflineSourceFallback() {
        val source = "graph TD\n  A --> B\n  B --> C"
        val doc = buildMermaidHtmlDocument(source, light)
        assertTrue(doc.contains("cdn.jsdelivr.net/npm/mermaid"))
        assertTrue(doc.contains("id=\"diagram\""))
        assertTrue(doc.contains("id=\"fallback\""))
        assertTrue(doc.contains("showFallback"))
        assertTrue(doc.contains("securityLevel"))
        assertTrue(doc.contains("graph TD"))
        assertTrue(doc.contains("A --&gt; B"))
        assertTrue(doc.contains("--chart-6:"))
        assertTrue(doc.contains("ui/notifications/size-changed"))
    }
}
