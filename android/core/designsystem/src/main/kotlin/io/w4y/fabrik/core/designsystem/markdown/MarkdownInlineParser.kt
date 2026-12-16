package io.w4y.fabrik.core.designsystem.markdown

/** Pure-Kotlin inline Markdown parser with streaming-safe fallbacks for incomplete input. */
internal object MarkdownInlineParser {
    private const val ESCAPABLE_CHARS = "\\`*_{}[]()#+-.!|~>"
    private const val MAX_EMPHASIS_RUN = 3

    fun parse(text: String): List<MarkdownInline> {
        if (text.isEmpty()) return emptyList()
        val result = ArrayList<MarkdownInline>()
        val literal = StringBuilder()
        var index = 0
        while (index < text.length) {
            index = parseAt(text, index, result, literal)
        }
        flushLiteral(literal, result)
        return coalesceText(result)
    }

    private fun parseAt(
        text: String,
        start: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
    ): Int {
        val ch = text[start]
        if (ch == '\\' && start + 1 < text.length && text[start + 1] in ESCAPABLE_CHARS) {
            literal.append(text[start + 1])
            return start + 2
        }
        return when {
            ch == '`' -> parseInlineCode(text, start, out, literal)
            ch == '[' -> parseLink(text, start, out, literal)
            ch == '~' && text.startsWith("~~", start) -> parseStrike(text, start, out, literal)
            ch == '*' || ch == '_' -> parseEmphasis(text, start, out, literal)
            else -> {
                literal.append(ch)
                start + 1
            }
        }
    }

    private fun parseInlineCode(
        text: String,
        start: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
    ): Int {
        val ticks = countRun(text, start, '`')
        val close = findClosingTicks(text, start + ticks, ticks)
        if (close < 0) {
            literal.append("`".repeat(ticks))
            return start + ticks
        }
        flushLiteral(literal, out)
        out.add(MarkdownInline.InlineCode(normalizeCodeSpan(text.substring(start + ticks, close))))
        return close + ticks
    }

    private fun parseLink(
        text: String,
        start: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
    ): Int {
        val labelEnd = findClosingBracket(text, start + 1)
        val hasDestination = labelEnd >= 0 && labelEnd + 1 < text.length && text[labelEnd + 1] == '('
        if (!hasDestination) {
            literal.append('[')
            return start + 1
        }
        val urlEnd = findClosingParen(text, labelEnd + 2)
        if (urlEnd < 0) {
            literal.append('[')
            return start + 1
        }
        val url = text.substring(labelEnd + 2, urlEnd).trim()
        if (url.isEmpty()) {
            literal.append('[')
            return start + 1
        }
        val labelSpans = parse(text.substring(start + 1, labelEnd))
        flushLiteral(literal, out)
        val linkText = labelSpans.ifEmpty { listOf(MarkdownInline.Text(url)) }
        out.add(MarkdownInline.Link(text = linkText, url = url))
        return urlEnd + 1
    }

    private fun parseStrike(
        text: String,
        start: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
    ): Int {
        val end = tryWrapped(text, start, '~', 2, out, literal) { inner ->
            MarkdownInline.Strike(parse(inner))
        }
        if (end != null) return end
        literal.append("~~")
        return start + 2
    }

    private fun parseEmphasis(
        text: String,
        start: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
    ): Int {
        val marker = text[start]
        if (marker == '_' && start > 0 && text[start - 1].isLetterOrDigit()) {
            literal.append(marker)
            return start + 1
        }
        val run = countRun(text, start, marker)
        val candidates = when {
            run >= MAX_EMPHASIS_RUN -> intArrayOf(3, 2, 1)
            run == 2 -> intArrayOf(2)
            else -> intArrayOf(1)
        }
        for (count in candidates) {
            val end = tryWrapped(text, start, marker, count, out, literal) { inner ->
                wrapEmphasis(count, inner)
            }
            if (end != null) return end
        }
        literal.append(marker.toString().repeat(run))
        return start + run
    }

    private fun wrapEmphasis(count: Int, inner: String): MarkdownInline = when (count) {
        3 -> MarkdownInline.Bold(listOf(MarkdownInline.Italic(parse(inner))))
        2 -> MarkdownInline.Bold(parse(inner))
        else -> MarkdownInline.Italic(parse(inner))
    }

    private fun tryWrapped(
        text: String,
        start: Int,
        marker: Char,
        count: Int,
        out: MutableList<MarkdownInline>,
        literal: StringBuilder,
        build: (String) -> MarkdownInline,
    ): Int? {
        val contentStart = start + count
        if (contentStart >= text.length || text[contentStart].isWhitespace()) return null
        val close = findClosingMarker(text, contentStart, marker, count) ?: return null
        val closingStart = close.index + (close.length - count)
        val inner = text.substring(contentStart, closingStart)
        if (inner.isBlank()) return null
        flushLiteral(literal, out)
        out.add(build(inner))
        return close.index + close.length
    }

    private data class MarkerRun(val index: Int, val length: Int)

    private fun findClosingMarker(
        text: String,
        from: Int,
        marker: Char,
        minLength: Int,
    ): MarkerRun? {
        var index = from
        while (index < text.length) {
            if (text[index] != marker) {
                index++
                continue
            }
            val run = countRun(text, index, marker)
            val precededByContent = index > from && !text[index - 1].isWhitespace()
            if (run >= minLength && precededByContent) {
                return MarkerRun(index, run)
            }
            index += run
        }
        return null
    }

    private fun findClosingTicks(text: String, from: Int, ticks: Int): Int {
        var index = from
        while (index < text.length) {
            if (text[index] != '`') {
                index++
                continue
            }
            val run = countRun(text, index, '`')
            if (run == ticks) return index
            index += run
        }
        return -1
    }

    private fun findClosingBracket(text: String, from: Int): Int {
        var depth = 0
        var index = from
        while (index < text.length) {
            val ch = text[index]
            if (ch == '\\' && index + 1 < text.length) {
                index += 2
                continue
            }
            if (ch == '[') depth++
            if (ch == ']') {
                if (depth == 0) return index
                depth--
            }
            index++
        }
        return -1
    }

    private fun findClosingParen(text: String, from: Int): Int {
        var depth = 0
        var index = from
        while (index < text.length) {
            val ch = text[index]
            if (ch == '\\' && index + 1 < text.length) {
                index += 2
                continue
            }
            if (ch == '(') depth++
            if (ch == ')') {
                if (depth == 0) return index
                depth--
            }
            index++
        }
        return -1
    }

    private fun countRun(text: String, start: Int, marker: Char): Int {
        var index = start
        while (index < text.length && text[index] == marker) index++
        return index - start
    }

    private fun normalizeCodeSpan(raw: String): String {
        val hasPadding = raw.length >= 2 && raw.startsWith(" ") && raw.endsWith(" ")
        return if (hasPadding && raw.isNotBlank()) raw.substring(1, raw.length - 1) else raw
    }

    private fun flushLiteral(literal: StringBuilder, out: MutableList<MarkdownInline>) {
        if (literal.isEmpty()) return
        out.add(MarkdownInline.Text(literal.toString()))
        literal.clear()
    }

    private fun coalesceText(spans: List<MarkdownInline>): List<MarkdownInline> {
        if (spans.size <= 1) return spans
        val merged = ArrayList<MarkdownInline>(spans.size)
        val text = StringBuilder()
        for (span in spans) {
            if (span is MarkdownInline.Text) {
                text.append(span.text)
            } else {
                if (text.isNotEmpty()) {
                    merged.add(MarkdownInline.Text(text.toString()))
                    text.clear()
                }
                merged.add(span)
            }
        }
        if (text.isNotEmpty()) merged.add(MarkdownInline.Text(text.toString()))
        return merged
    }
}
