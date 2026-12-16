package io.w4y.fabrik.core.designsystem.markdown

import java.util.Locale

/**
 * Pure-Kotlin Markdown block parser.
 *
 * Streaming-safe: an unclosed fenced code block still yields a [MarkdownBlock.CodeBlock]
 * with `isClosed = false` instead of failing or swallowing preceding blocks. Unmatched
 * inline markers degrade to plain text.
 */
@Suppress("TooManyFunctions")
object MarkdownParser {
    private const val MAX_FENCE_INDENT = 3
    private const val MAX_HEADING_LEVEL = 6
    private const val MIN_FENCE_LENGTH = 3
    private const val MAX_ORDERED_DIGITS = 9

    private val TABLE_SEPARATOR_CELL = Regex("""^:?-{3,}:?$""")
    private val TASK_MARKER = Regex("""^\[([ xX])\][ \t]*(.*)$""")
    private val ALERT_HEADER = Regex(
        """^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(.*)$""",
        RegexOption.IGNORE_CASE,
    )

    fun parse(markdown: String): List<MarkdownBlock> {
        val normalized = markdown.replace("\r\n", "\n").replace('\r', '\n')
        if (normalized.isBlank()) return emptyList()
        return parseLines(normalized.split('\n'))
    }

    private fun parseLines(lines: List<String>): List<MarkdownBlock> {
        val blocks = ArrayList<MarkdownBlock>()
        var index = 0
        while (index < lines.size) {
            val line = lines[index]
            if (line.isBlank()) {
                index++
                continue
            }
            index = parseNextBlock(lines, index, blocks)
        }
        return blocks
    }

    private fun parseNextBlock(
        lines: List<String>,
        index: Int,
        blocks: MutableList<MarkdownBlock>,
    ): Int {
        val line = lines[index]
        val fence = parseFenceStart(line)
        val heading = parseHeading(line)
        val listLine = parseListLine(line)
        val result = when {
            fence != null -> parseFencedCode(lines, index, fence)
            isHorizontalRule(line) -> ParseResult(MarkdownBlock.HorizontalRule, index + 1)
            heading != null -> ParseResult(heading, index + 1)
            stripQuotePrefix(line) != null -> parseBlockQuote(lines, index)
            listLine != null -> parseList(lines, index, listLine)
            else -> parseTable(lines, index) ?: parseParagraph(lines, index)
        }
        blocks.add(result.block)
        return result.nextIndex
    }

    private data class ParseResult(val block: MarkdownBlock, val nextIndex: Int)

    private data class FenceMarker(val char: Char, val length: Int, val language: String?)

    private fun parseFenceStart(line: String): FenceMarker? {
        val indent = line.takeWhile { it == ' ' }.length
        val trimmed = if (indent <= MAX_FENCE_INDENT) line.substring(indent) else ""
        val char = trimmed.firstOrNull() ?: ' '
        if (char != '`' && char != '~') return null
        val run = trimmed.takeWhile { it == char }.length
        val hasBacktickInInfo = char == '`' && trimmed.substring(run).contains('`')
        if (run < MIN_FENCE_LENGTH || hasBacktickInInfo) return null
        val info = trimmed.substring(run).trim()
        val language = info.takeWhile { !it.isWhitespace() }.takeIf { it.isNotEmpty() }
        return FenceMarker(char, run, language)
    }

    private fun parseFencedCode(
        lines: List<String>,
        startIndex: Int,
        marker: FenceMarker,
    ): ParseResult {
        val code = StringBuilder()
        var index = startIndex + 1
        var closed = false
        while (index < lines.size) {
            val line = lines[index]
            if (isFenceClose(line, marker)) {
                closed = true
                index++
                break
            }
            if (code.isNotEmpty()) code.append('\n')
            code.append(line)
            index++
        }
        val source = code.toString()
        val block: MarkdownBlock = if (marker.language.equals("mermaid", ignoreCase = true)) {
            MarkdownBlock.Mermaid(source = source, isClosed = closed)
        } else {
            MarkdownBlock.CodeBlock(language = marker.language, code = source, isClosed = closed)
        }
        return ParseResult(block, index)
    }

    private fun isFenceClose(line: String, marker: FenceMarker): Boolean {
        val indent = line.takeWhile { it == ' ' }.length
        if (indent > MAX_FENCE_INDENT) return false
        val trimmed = line.substring(indent)
        val run = trimmed.takeWhile { it == marker.char }.length
        if (run < marker.length) return false
        return trimmed.substring(run).isBlank()
    }

    private fun parseHeading(line: String): MarkdownBlock.Heading? {
        val indent = line.takeWhile { it == ' ' }.length
        if (indent > MAX_FENCE_INDENT) return null
        val trimmed = line.substring(indent)
        val level = trimmed.takeWhile { it == '#' }.length
        if (level !in 1..MAX_HEADING_LEVEL) return null
        if (level < trimmed.length && trimmed[level] != ' ' && trimmed[level] != '\t') return null
        val content = stripClosingHashes(trimmed.substring(level).trim())
        return MarkdownBlock.Heading(level = level, content = MarkdownInlineParser.parse(content))
    }

    private fun stripClosingHashes(content: String): String {
        val without = content.trimEnd('#')
        if (without.length == content.length) return content
        if (without.isEmpty() || without.last().isWhitespace()) return without.trimEnd()
        return content
    }

    private fun isHorizontalRule(line: String): Boolean {
        val trimmed = line.trim()
        if (trimmed.length < 3) return false
        val marker = trimmed[0]
        if (marker != '-' && marker != '*' && marker != '_') return false
        var count = 0
        for (char in trimmed) {
            when (char) {
                marker -> count++
                ' ', '\t' -> Unit
                else -> return false
            }
        }
        return count >= 3
    }

    private fun stripQuotePrefix(line: String): String? {
        val indent = line.takeWhile { it == ' ' }.length
        if (indent > MAX_FENCE_INDENT) return null
        val rest = line.substring(indent)
        if (!rest.startsWith(">")) return null
        val afterMarker = rest.substring(1)
        return if (afterMarker.startsWith(" ")) afterMarker.substring(1) else afterMarker
    }

    private fun parseBlockQuote(lines: List<String>, startIndex: Int): ParseResult {
        val quoted = ArrayList<String>()
        var index = startIndex
        while (index < lines.size) {
            val stripped = stripQuotePrefix(lines[index]) ?: break
            quoted.add(stripped)
            index++
        }
        val alert = parseAlertHeader(quoted.firstOrNull())
        if (alert != null) {
            val contentLines = ArrayList<String>()
            if (alert.second.isNotBlank()) contentLines.add(alert.second)
            contentLines.addAll(quoted.drop(1))
            return ParseResult(
                MarkdownBlock.Alert(kind = alert.first, blocks = parseLines(contentLines)),
                index,
            )
        }
        val inner = parseLines(quoted)
        return ParseResult(MarkdownBlock.BlockQuote(inner), index)
    }

    private fun parseAlertHeader(firstLine: String?): Pair<AlertKind, String>? {
        val match = firstLine?.trim()?.let(ALERT_HEADER::matchEntire) ?: return null
        val kind = runCatching {
            AlertKind.valueOf(match.groupValues[1].uppercase(Locale.ROOT))
        }.getOrNull() ?: return null
        return kind to match.groupValues[2]
    }

    private fun splitTableRow(line: String): List<String>? {
        val trimmed = line.trim()
        if (!trimmed.contains('|')) return null
        val cells = ArrayList<String>()
        val current = StringBuilder()
        var escaped = false
        for (char in trimmed) {
            when {
                escaped -> {
                    current.append(char)
                    escaped = false
                }

                char == '\\' -> {
                    current.append(char)
                    escaped = true
                }

                char == '|' -> {
                    cells.add(current.toString().trim())
                    current.clear()
                }

                else -> current.append(char)
            }
        }
        cells.add(current.toString().trim())
        if (trimmed.startsWith("|") && cells.isNotEmpty()) cells.removeAt(0)
        if (trimmed.endsWith("|") && cells.isNotEmpty()) cells.removeAt(cells.size - 1)
        return cells.ifEmpty { null }
    }

    @Suppress("LoopWithTooManyJumpStatements")
    private fun parseTable(lines: List<String>, startIndex: Int): ParseResult? {
        val headerRow = splitTableRow(lines[startIndex]) ?: return null
        if (headerRow.isEmpty() || startIndex + 1 >= lines.size) return null
        val separatorRow = splitTableRow(lines[startIndex + 1]) ?: return null
        if (separatorRow.isEmpty()) return null
        if (!separatorRow.all { TABLE_SEPARATOR_CELL.matches(it) }) return null
        val alignments = List(headerRow.size) { column -> tableAlignment(separatorRow.getOrNull(column).orEmpty()) }
        val headers = headerRow.map { MarkdownInlineParser.parse(it) }
        val rows = ArrayList<List<List<MarkdownInline>>>()
        var index = startIndex + 2
        while (index < lines.size && lines[index].isNotBlank()) {
            val cells = splitTableRow(lines[index]) ?: break
            rows.add(
                List(headerRow.size) { column ->
                    MarkdownInlineParser.parse(cells.getOrNull(column).orEmpty())
                },
            )
            index++
        }
        return ParseResult(
            MarkdownBlock.Table(headers = headers, alignments = alignments, rows = rows),
            index,
        )
    }

    private fun tableAlignment(cell: String): TableAlignment {
        val left = cell.startsWith(":")
        val right = cell.endsWith(":")
        return when {
            left && right -> TableAlignment.CENTER
            right -> TableAlignment.RIGHT
            else -> TableAlignment.LEFT
        }
    }

    private fun isTableStart(lines: List<String>, index: Int): Boolean {
        if (index + 1 >= lines.size) return false
        val header = splitTableRow(lines[index]) ?: return false
        val separator = splitTableRow(lines[index + 1]) ?: return false
        return header.isNotEmpty() && separator.isNotEmpty() &&
            separator.all { TABLE_SEPARATOR_CELL.matches(it) }
    }

    private sealed interface ListItemMarker {
        data class Bullet(val symbol: Char) : ListItemMarker
        data class Ordered(val number: Int) : ListItemMarker
    }

    private data class ListLine(val marker: ListItemMarker, val content: String)

    private fun parseListLine(line: String): ListLine? {
        val indent = line.takeWhile { it == ' ' }.length
        if (indent > MAX_FENCE_INDENT) return null
        val rest = line.substring(indent)
        if (rest.isEmpty()) return null
        return parseBulletMarker(rest) ?: parseOrderedMarker(rest)
    }

    private fun parseBulletMarker(rest: String): ListLine? {
        val first = rest.firstOrNull() ?: return null
        if (first != '-' && first != '*' && first != '+') return null
        val after = rest.substring(1)
        if (after.isNotEmpty() && !after.first().isWhitespace()) return null
        return ListLine(ListItemMarker.Bullet(first), after.trimStart())
    }

    private fun parseOrderedMarker(rest: String): ListLine? {
        val digits = rest.takeWhile { it.isDigit() }
        val afterDigits = rest.substring(digits.length)
        val delimiter = afterDigits.firstOrNull()
        val after = if (afterDigits.isEmpty()) "" else afterDigits.substring(1)
        val validDigits = digits.isNotEmpty() && digits.length <= MAX_ORDERED_DIGITS
        val validDelimiter = delimiter == '.' || delimiter == ')'
        val validSpacing = after.isEmpty() || after.first().isWhitespace()
        if (!validDigits || !validDelimiter || !validSpacing) return null
        val number = digits.toIntOrNull() ?: return null
        return ListLine(ListItemMarker.Ordered(number), after.trimStart())
    }

    private data class ListBody(val items: List<StringBuilder>, val nextIndex: Int)

    private fun parseList(lines: List<String>, startIndex: Int, first: ListLine): ParseResult {
        val ordered = first.marker is ListItemMarker.Ordered
        val startNumber = (first.marker as? ListItemMarker.Ordered)?.number ?: 1
        val body = parseListBody(lines, startIndex, ordered)
        val rawItems = body.items.map { it.toString() }
        if (!ordered && parseTaskMarker(rawItems.firstOrNull().orEmpty()) != null) {
            val taskItems = rawItems.map { raw ->
                val parsed = parseTaskMarker(raw)
                MarkdownBlock.TaskItem(
                    checked = parsed?.first == true,
                    content = MarkdownInlineParser.parse(parsed?.second ?: raw),
                )
            }
            return ParseResult(MarkdownBlock.TaskList(taskItems), body.nextIndex)
        }
        val items = rawItems.map { MarkdownInlineParser.parse(it) }
        val block = if (ordered) {
            MarkdownBlock.OrderedList(start = startNumber, items = items)
        } else {
            MarkdownBlock.BulletList(items = items)
        }
        return ParseResult(block, body.nextIndex)
    }

    private fun parseTaskMarker(raw: String): Pair<Boolean, String>? {
        val match = TASK_MARKER.matchEntire(raw) ?: return null
        val checked = match.groupValues[1] != " "
        return checked to match.groupValues[2]
    }

    private fun parseListBody(
        lines: List<String>,
        startIndex: Int,
        ordered: Boolean,
    ): ListBody {
        val items = ArrayList<StringBuilder>()
        var index = startIndex
        var current: StringBuilder? = null
        while (index < lines.size) {
            val line = lines[index]
            val listLine = parseListLine(line)
            val newItem = if (listLine != null && matchesListKind(listLine.marker, ordered)) {
                StringBuilder(listLine.content)
            } else {
                null
            }
            val isContinuation = listLine == null && current != null && !isBlockStart(line)
            if (line.isBlank() || (newItem == null && !isContinuation)) {
                return ListBody(items, index)
            }
            if (newItem != null) {
                current = newItem
                items.add(newItem)
            } else {
                val item = current ?: return ListBody(items, index)
                if (item.isNotEmpty()) item.append(' ')
                item.append(line.trim())
            }
            index++
        }
        return ListBody(items, index)
    }

    private fun matchesListKind(marker: ListItemMarker, ordered: Boolean): Boolean = when (marker) {
        is ListItemMarker.Ordered -> ordered
        is ListItemMarker.Bullet -> !ordered
    }

    private fun parseParagraph(lines: List<String>, startIndex: Int): ParseResult {
        val paragraphLines = ArrayList<String>()
        var index = startIndex
        while (index < lines.size) {
            val line = lines[index]
            if (isBlockStart(line) || isTableStart(lines, index)) break
            paragraphLines.add(line.trim())
            index++
        }
        val text = paragraphLines.joinToString("\n")
        val block = MarkdownBlock.Paragraph(MarkdownInlineParser.parse(text))
        return ParseResult(block, index)
    }

    private fun isBlockStart(line: String): Boolean {
        if (line.isBlank()) return true
        return isStructuralBlockStart(line) || parseListLine(line) != null
    }

    private fun isStructuralBlockStart(line: String): Boolean {
        val fence = parseFenceStart(line) != null
        val rule = isHorizontalRule(line)
        val heading = parseHeading(line) != null
        val quote = stripQuotePrefix(line) != null
        return fence || rule || heading || quote
    }
}
