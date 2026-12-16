package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.ui.graphics.Color
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.protocol.FabrikJson
import java.net.URI
import java.util.Locale
import kotlin.math.roundToInt
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.put

/** Exact CSP the desktop `HtmlFrame` injects into every sandboxed document. */
const val HTML_FRAME_CSP: String =
    "default-src 'none'; script-src 'unsafe-inline' https://cdn.jsdelivr.net https://cdnjs.cloudflare.com " +
        "https://unpkg.com; style-src 'unsafe-inline' https://fonts.googleapis.com; " +
        "font-src data: https://fonts.gstatic.com; img-src data: blob: https:; connect-src 'none'; " +
        "form-action 'none'; base-uri 'none'; frame-ancestors 'none'"

/** Clean base reset injected before user markup. */
const val HTML_FRAME_BASE_CSS: String =
    "html{box-sizing:border-box;padding:8px;background:transparent;color:var(--foreground);" +
        "font-family:var(--font-sans);font-size:14px;line-height:1.5;scrollbar-width:none}" +
        "body{margin:0}code,pre{font-family:var(--font-mono)}" +
        ":focus-visible{outline:2px solid var(--ring)}"

/** All theme variables the desktop frame exposes on `:root`. */
val HTML_FRAME_THEME_KEYS: List<String> = listOf(
    "--background",
    "--foreground",
    "--muted",
    "--muted-foreground",
    "--card",
    "--card-foreground",
    "--popover",
    "--popover-foreground",
    "--secondary",
    "--secondary-foreground",
    "--border",
    "--input",
    "--ring",
    "--primary",
    "--primary-foreground",
    "--accent",
    "--accent-foreground",
    "--accent-surface",
    "--accent-surface-foreground",
    "--destructive",
    "--destructive-foreground",
    "--destructive-surface",
    "--warning",
    "--warning-foreground",
    "--warning-surface",
    "--success",
    "--success-foreground",
    "--info",
    "--info-foreground",
    "--code-background",
    "--code-foreground",
    "--chart-1",
    "--chart-2",
    "--chart-3",
    "--chart-4",
    "--chart-5",
    "--chart-6",
    "--radius",
    "--font-sans",
    "--font-mono",
)

/** Event posted by a sandboxed frame through the Android bridge. */
sealed interface FrameBridgeEvent {
    data class SizeChanged(val height: Int) : FrameBridgeEvent
    data class OpenLink(val url: String) : FrameBridgeEvent
    data class Message(val text: String, val mode: String) : FrameBridgeEvent
}

private const val MIN_FRAME_HEIGHT = 80
private const val MAX_FRAME_HEIGHT = 2000
private const val UNSAFE_CSS_CHARS = ";{}<>"
private val FULL_DOCUMENT_PATTERN = Regex(
    """^\s*(?:<!doctype\b[^>]*>\s*)*(?:<!--[\s\S]*?-->\s*)*<html\b[^>]*>""",
    RegexOption.IGNORE_CASE,
)
private val HEAD_OPEN_PATTERN = Regex("""^<head\b[^>]*>""", RegexOption.IGNORE_CASE)
private val BODY_SCRIPT_STYLE_PATTERN = Regex("""^<(?:body|script|style)\b""", RegexOption.IGNORE_CASE)
private val CODE_OPEN_PATTERN = Regex("""^<code\b""", RegexOption.IGNORE_CASE)
private val CODE_CLOSE_PATTERN = Regex("""</code\s*>""", RegexOption.IGNORE_CASE)
private val HTTP_SCHEME_PATTERN = Regex("""^https?://""", RegexOption.IGNORE_CASE)
private val CHART_COLORS_LIGHT = listOf("#0d9488", "#d97706", "#9333ea", "#e11d48", "#65a30d")
private val CHART_COLORS_DARK = listOf("#2dd4bf", "#fbbf24", "#c084fc", "#fb7185", "#a3e635")

/** Builds the 40 CSS `:root` variables from the active Fabrik palette (same set as desktop). */
fun buildHtmlFrameThemeVariables(colors: FabrikColors): Map<String, String> {
    val base = linkedMapOf(
        "--background" to cssColor(colors.bgBase),
        "--foreground" to cssColor(colors.textFg),
        "--muted" to cssColor(colors.bgSunken),
        "--muted-foreground" to cssColor(colors.textMuted),
        "--card" to cssColor(colors.bgSurface),
        "--card-foreground" to cssColor(colors.textFg),
        "--popover" to cssColor(colors.bgSurface),
        "--popover-foreground" to cssColor(colors.textFg),
        "--secondary" to cssColor(colors.bgSunken),
        "--secondary-foreground" to cssColor(colors.textFg),
        "--border" to cssColor(colors.borderLine),
        "--input" to cssColor(colors.borderLine),
        "--ring" to cssColor(colors.accent),
        "--primary" to cssColor(colors.btnPrimary),
        "--primary-foreground" to cssColor(colors.btnPrimaryFg),
        "--accent" to cssColor(colors.accent),
        "--accent-foreground" to cssColor(colors.onAccent),
        "--accent-surface" to cssColor(colors.accentSubtle),
        "--accent-surface-foreground" to cssColor(colors.accentText),
        "--destructive" to cssColor(colors.dangerStatus.fg),
        "--destructive-foreground" to cssColor(if (colors.isDark) Color.Black else Color.White),
        "--destructive-surface" to cssColor(colors.dangerStatus.bg),
        "--warning" to cssColor(colors.warningStatus.fg),
        "--warning-foreground" to cssColor(colors.textFg),
        "--warning-surface" to cssColor(colors.warningStatus.bg),
        "--success" to cssColor(colors.successStatus.fg),
        "--success-foreground" to cssColor(colors.successStatus.fg),
        "--info" to cssColor(colors.infoStatus.fg),
        "--info-foreground" to cssColor(colors.infoStatus.fg),
        "--code-background" to cssColor(colors.bgSunken),
        "--code-foreground" to cssColor(colors.textFg),
        "--chart-1" to cssColor(colors.accent),
        "--radius" to "0.5rem",
        "--font-sans" to "'IBM Plex Sans', system-ui, sans-serif",
        "--font-mono" to "'JetBrains Mono Variable', Consolas, monospace",
    )
    val charts = if (colors.isDark) CHART_COLORS_DARK else CHART_COLORS_LIGHT
    for (index in charts.indices) {
        base["--chart-${index + 2}"] = charts[index]
    }
    return HTML_FRAME_THEME_KEYS.associateWith { key -> sanitizeCssValue(base[key].orEmpty()) }
}

/** Builds the sandboxed document for an agent-authored HTML snippet or full page. */
fun buildHtmlFrameDocument(html: String, colors: FabrikColors): String {
    val block = headBlock(colors)
    val full = FULL_DOCUMENT_PATTERN.find(html)
    if (full != null) {
        val rootEnd = full.range.last + 1
        val headEnd = injectableHeadEnd(html, rootEnd)
        if (headEnd != null) {
            return html.substring(0, headEnd) + block + html.substring(headEnd)
        }
        return html.substring(0, rootEnd) + "<head><meta charset=\"utf-8\">" + block +
            "</head>" + html.substring(rootEnd)
    }
    return "<!DOCTYPE html><html><head><meta charset=\"utf-8\">" + block +
        "</head><body>" + html + "</body></html>"
}

/** Builds a themed, auto-sizing Mermaid document with an offline source fallback. */
fun buildMermaidHtmlDocument(mermaidCode: String, colors: FabrikColors): String {
    val mermaidConfig = buildMermaidThemeConfig(colors)
    val body = buildString {
        append("<div id=\"diagram\" class=\"diagram\"></div>")
        append("<pre id=\"fallback\" class=\"fallback\" hidden>")
        append(escapeHtml(mermaidCode))
        append("</pre>")
        append("<script type=\"module\">")
        append("const source = ")
        append(jsStringLiteral(mermaidCode))
        append(";")
        append("const fallback = document.getElementById('fallback');")
        append("const host = document.getElementById('diagram');")
        append("function showFallback() {")
        append("  host.hidden = true; fallback.hidden = false;")
        append("  if (window.fabrikHostPost) { window.fabrikHostPost('ui/notifications/size-changed', ")
        append("{ height: Math.max(120, Math.ceil(document.body.scrollHeight)) }); }")
        append("}")
        append("const timer = setTimeout(showFallback, 9000);")
        append("try {")
        append("  const mod = await import('https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs');")
        append("  const mermaid = mod.default;")
        append("  mermaid.initialize(")
        append(mermaidConfig)
        append(");")
        append("  const rendered = await mermaid.render('fabrik-mermaid-svg', source);")
        append("  host.hidden = false; host.innerHTML = rendered.svg;")
        append("  clearTimeout(timer);")
        append("  fallback.hidden = true;")
        append("} catch (err) {")
        append("  clearTimeout(timer);")
        append("  showFallback();")
        append("}")
        append("</script>")
    }
    val extraStyle = "<style id=\"fabrik-mermaid\">" +
        ".diagram{display:flex;justify-content:center;overflow-x:auto;padding:8px 4px}" +
        ".diagram[hidden]{display:none}.diagram svg{max-width:100%;height:auto}" +
        ".fallback{margin:0;white-space:pre-wrap;word-break:break-word;font-family:var(--font-mono);" +
        "font-size:12px;color:var(--foreground);background:var(--code-background);padding:12px;" +
        "border-radius:var(--radius)}" +
        "</style>"
    val document = buildHtmlFrameDocument(body, colors)
    return document.replaceFirst("</head>", extraStyle + "</head>")
}

/** Parses one raw bridge message posted by the WebView JavaScript interface. */
@Suppress("ReturnCount")
fun parseFrameBridgeMessage(raw: String): FrameBridgeEvent? {
    val root = runCatching { FabrikJson.parseToJsonElement(raw) }.getOrNull() as? JsonObject ?: return null
    val method = root.stringValue("method")?.trim().orEmpty()
    val params = root["params"] as? JsonObject ?: JsonObject(emptyMap())
    return when (method) {
        "ui/notifications/size-changed" -> parseSizeEvent(params)
        "ui/open-link" -> parseOpenLinkEvent(params)
        "ui/message" -> parseMessageEvent(params)
        else -> null
    }
}

/** True when [rawUrl] is a safe http/https URL that may be opened externally. */
fun isSafeExternalHttpUrl(rawUrl: String): Boolean {
    val trimmed = rawUrl.trim()
    if (!HTTP_SCHEME_PATTERN.containsMatchIn(trimmed)) return false
    return try {
        val uri = URI(trimmed)
        val scheme = uri.scheme?.lowercase(Locale.ROOT)
        (scheme == "http" || scheme == "https") && !uri.host.isNullOrBlank()
    } catch (_: Exception) {
        false
    }
}

/** Clamps a frame height to the desktop bounds. */
fun clampHtmlFrameHeight(rawHeight: Int): Int = rawHeight.coerceIn(MIN_FRAME_HEIGHT, MAX_FRAME_HEIGHT)

private fun parseSizeEvent(params: JsonObject): FrameBridgeEvent? {
    val numeric = (params["height"] as? JsonPrimitive)?.contentOrNull?.toDoubleOrNull() ?: return null
    if (!numeric.isFinite() || numeric <= 0) return null
    return FrameBridgeEvent.SizeChanged(clampHtmlFrameHeight(numeric.roundToInt()))
}

private fun parseOpenLinkEvent(params: JsonObject): FrameBridgeEvent? {
    val url = params.stringValue("url")?.trim().orEmpty()
    if (url.isEmpty()) return null
    return FrameBridgeEvent.OpenLink(url)
}

private fun parseMessageEvent(params: JsonObject): FrameBridgeEvent? {
    val text = extractMessageText(params)
    if (text.isEmpty()) return null
    val mode = if (params.stringValue("mode")?.trim() == "draft") "draft" else "send"
    return FrameBridgeEvent.Message(text, mode)
}

private fun extractMessageText(params: JsonObject): String {
    params.stringValue("text")?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
    params.stringValue("prompt")?.trim()?.takeIf { it.isNotEmpty() }?.let { return it }
    val content = params["content"] as? JsonArray ?: return ""
    val lines = content.mapNotNull { item ->
        val obj = item as? JsonObject ?: return@mapNotNull null
        if (obj.stringValue("type") != "text") return@mapNotNull null
        obj.stringValue("text")?.trim()?.takeIf { it.isNotEmpty() }
    }
    return lines.joinToString("\n")
}

private fun headBlock(colors: FabrikColors): String {
    val variables = buildHtmlFrameThemeVariables(colors)
    val declarations = variables.entries.joinToString(";") { "${it.key}:${it.value}" }
    val appearance = if (colors.isDark) "dark" else "light"
    val themeStyle = "<style id=\"fabrik-theme\">:root{color-scheme:$appearance;$declarations}</style>"
    val style = "<style id=\"fabrik-base\">$HTML_FRAME_BASE_CSS</style>"
    val bootstrap = buildBootstrap(variables, appearance)
    return "<meta http-equiv=\"Content-Security-Policy\" content=\"$HTML_FRAME_CSP\">" +
        themeStyle + style + "<script>$bootstrap</script>"
}

private fun buildBootstrap(variables: Map<String, String>, appearance: String): String {
    val themeJson = buildJsonObject {
        for ((key, value) in variables) put(key, value)
    }.toString()
    return """
(function () {
  'use strict';
  var lastHeight = -1;
  var themeVariables = $themeJson;
  var appearance = "$appearance";
  function send(payload) {
    try {
      if (window.FabrikBridge && typeof window.FabrikBridge.postMessage === 'function') {
        window.FabrikBridge.postMessage(JSON.stringify(payload));
      }
    } catch (err) {}
  }
  function post(method, params) {
    send({ jsonrpc: '2.0', method: method, params: params || {} });
  }
  function respond(id, result) {
    try { window.postMessage({ jsonrpc: '2.0', id: id, result: result }, '*'); } catch (err) {}
  }
  function boxHeight(node) {
    if (!node) { return 0; }
    var rect = node.getBoundingClientRect();
    var painted = rect && typeof rect.height === 'number' ? Math.ceil(rect.height) : 0;
    // The root scrollHeight includes the WebView viewport and prevents short cards from shrinking.
    return node === document.documentElement ? painted : Math.max(node.scrollHeight || 0, painted);
  }
  function publishSize() {
    var scaled = Math.ceil(Math.max(boxHeight(document.documentElement), boxHeight(document.body)));
    if (!scaled || scaled === lastHeight) { return; }
    lastHeight = scaled;
    post('ui/notifications/size-changed', { height: scaled });
  }
  function observe() {
    if (typeof ResizeObserver === 'function') {
      var observer = new ResizeObserver(publishSize);
      if (document.documentElement) { observer.observe(document.documentElement); }
      if (document.body) { observer.observe(document.body); }
    }
    publishSize();
  }
  function onHostMessage(event) {
    var data = event.data;
    if (!data || typeof data !== 'object') { return; }
    var method = data.method;
    if (typeof method !== 'string') { return; }
    if (method === 'ui/initialize') {
      if (data.id !== undefined && data.id !== null) {
        respond(data.id, {
          protocolVersion: '2026-01-26',
          hostInfo: { name: 'Fabrik', version: '3.0.0' },
          hostCapabilities: { openLinks: {}, serverTools: {}, logging: {} },
          hostContext: { theme: appearance, styles: { variables: themeVariables } }
        });
      }
      return;
    }
    if (method === 'ping') {
      if (data.id !== undefined && data.id !== null) { respond(data.id, {}); }
      return;
    }
    if (method === 'ui/notifications/size-changed' || method === 'ui/open-link' || method === 'ui/message') {
      send(data);
    }
  }
  function onDocumentClick(event) {
    var node = event.target;
    if (!node || typeof node.closest !== 'function') { return; }
    var link = node.closest('a[href]');
    if (!link) { return; }
    var href = link.getAttribute('href') || '';
    if (!/^https?:/i.test(href)) { return; }
    event.preventDefault();
    post('ui/open-link', { url: href });
  }
  window.fabrikHostPost = post;
  window.fabrikHostMessage = function (text, mode) {
    var value = typeof text === 'string' ? text : JSON.stringify(text || {});
    post('ui/message', { text: value, mode: mode === 'draft' ? 'draft' : 'send' });
  };
  window.addEventListener('message', onHostMessage);
  document.addEventListener('click', onDocumentClick, true);
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', observe);
  } else {
    observe();
  }
})();
    """.trimIndent()
}

private fun buildMermaidThemeConfig(colors: FabrikColors): String {
    val theme = buildJsonObject {
        put("startOnLoad", false)
        put("securityLevel", "strict")
        put("theme", "base")
        put(
            "themeVariables",
            buildJsonObject {
                put("background", cssColor(colors.bgBase))
                put("mainBkg", cssColor(colors.bgSurface))
                put("primaryColor", cssColor(colors.accentSubtle))
                put("primaryTextColor", cssColor(colors.textFg))
                put("primaryBorderColor", cssColor(colors.accentBorder))
                put("lineColor", cssColor(colors.textMuted))
                put("secondaryColor", cssColor(colors.bgSunken))
                put("tertiaryColor", cssColor(colors.bgCard))
                put("textColor", cssColor(colors.textFg))
                put("fontFamily", "'IBM Plex Sans', system-ui, sans-serif")
            },
        )
    }
    return theme.toString()
}

@Suppress("ReturnCount", "LoopWithTooManyJumpStatements")
private fun injectableHeadEnd(html: String, start: Int): Int? {
    var index = start
    while (index < html.length) {
        val tagStart = html.indexOf('<', index)
        if (tagStart == -1) return null
        val rest = html.substring(tagStart)
        if (rest.startsWith("<!--")) {
            val commentEnd = html.indexOf("-->", tagStart + 4)
            if (commentEnd == -1) return null
            index = commentEnd + 3
            continue
        }
        if (BODY_SCRIPT_STYLE_PATTERN.containsMatchIn(rest)) return null
        if (CODE_OPEN_PATTERN.containsMatchIn(rest)) {
            val close = CODE_CLOSE_PATTERN.find(html, tagStart) ?: return null
            index = close.range.last + 1
            continue
        }
        val head = HEAD_OPEN_PATTERN.find(rest)
        if (head != null) return tagStart + head.value.length
        index = tagStart + 1
    }
    return null
}

private fun cssColor(color: Color): String {
    val red = channel(color.red)
    val green = channel(color.green)
    val blue = channel(color.blue)
    if (color.alpha >= 0.999f) {
        return "#" + hex(red) + hex(green) + hex(blue)
    }
    val alpha = (color.alpha * 1000f).roundToInt() / 1000f
    return "rgba($red,$green,$blue,$alpha)"
}

private fun channel(value: Float): Int = (value.coerceIn(0f, 1f) * 255f).roundToInt()

private fun hex(value: Int): String = value.toString(16).padStart(2, '0')

private fun sanitizeCssValue(raw: String): String =
    raw.filterNot { it in UNSAFE_CSS_CHARS }.trim()

private fun JsonObject.stringValue(key: String): String? =
    (this[key] as? JsonPrimitive)?.contentOrNull

private fun escapeHtml(raw: String): String = raw
    .replace("&", "&amp;")
    .replace("<", "&lt;")
    .replace(">", "&gt;")
    .replace("\"", "&quot;")

private fun jsStringLiteral(raw: String): String = buildString {
    append('"')
    for (char in raw) {
        when (char) {
            '\\' -> append("\\\\")
            '"' -> append("\\\"")
            '\n' -> append("\\n")
            '\r' -> append("\\r")
            '\t' -> append("\\t")
            '<' -> append("\\u003c")
            '>' -> append("\\u003e")
            '&' -> append("\\u0026")
            '\u2028' -> append("\\u2028")
            '\u2029' -> append("\\u2029")
            else -> append(char)
        }
    }
    append('"')
}
