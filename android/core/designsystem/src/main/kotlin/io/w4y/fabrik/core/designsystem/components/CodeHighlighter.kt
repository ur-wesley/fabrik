package io.w4y.fabrik.core.designsystem.components

/** Visual tone applied to one line of a diff or code block. */
enum class CodeLineTone {
    NORMAL,
    ADDED,
    REMOVED,
    HUNK,
    META,
}

/** Lightweight syntax token kinds rendered with subtle Fabrik colours. */
enum class CodeTokenKind {
    KEYWORD,
    STRING,
    COMMENT,
    NUMBER,
}

/** Half-open character range `[start, end)` inside a single code line. */
data class CodeTokenSpan(
    val start: Int,
    val end: Int,
    val kind: CodeTokenKind,
)

/** One highlighted line: its diff tone plus syntax token spans. */
data class HighlightedCodeLine(
    val text: String,
    val tone: CodeLineTone,
    val tokens: List<CodeTokenSpan>,
)

/**
 * Pure-Kotlin lightweight diff and code highlighter.
 * Diff lines get line tones (`+`, `-`, `@@`, file metadata) while regular code gets
 * keyword, string, comment and number spans. Kept free of Compose types for unit tests.
 */
object CodeHighlighter {
    private val DIFF_LANGUAGES = setOf("diff", "patch", "udiff")
    private val HASH_COMMENT_LANGUAGES = setOf(
        "py",
        "python",
        "sh",
        "bash",
        "shell",
        "zsh",
        "yaml",
        "yml",
        "ruby",
        "rb",
        "toml",
        "dockerfile",
        "makefile",
    )
    private val KEYWORDS = setOf(
        "abstract", "and", "as", "async", "await", "break", "by", "case", "catch", "chan",
        "class", "const", "continue", "data", "default", "defer", "def", "do", "double",
        "elif", "else", "enum", "export", "extends", "false", "finally", "float", "fn",
        "for", "from", "fun", "func", "function", "go", "if", "impl", "implements", "import",
        "in", "interface", "internal", "is", "lambda", "let", "long", "map", "match", "mod",
        "new", "nil", "none", "not", "null", "object", "or", "override", "package", "private",
        "protected", "pub", "public", "range", "require", "return", "sealed", "select", "self",
        "static", "struct", "super", "suspend", "switch", "this", "throw", "true", "try",
        "type", "use", "val", "var", "void", "when", "where", "while", "with", "yield",
    )

    /** Returns highlighted lines for [code], detecting diffs from [language] or content. */
    fun highlight(code: String, language: String?): List<HighlightedCodeLine> {
        val normalized = language?.trim()?.lowercase().orEmpty()
        val diff = normalized in DIFF_LANGUAGES || looksLikeUnifiedDiff(code)
        return code.split('\n').map { line ->
            if (diff) {
                HighlightedCodeLine(
                    text = line,
                    tone = diffTone(line),
                    tokens = emptyList(),
                )
            } else {
                HighlightedCodeLine(
                    text = line,
                    tone = CodeLineTone.NORMAL,
                    tokens = tokenize(line, normalized),
                )
            }
        }
    }

    private fun looksLikeUnifiedDiff(code: String): Boolean {
        var hasHunk = false
        var hasMinusHeader = false
        var hasPlusHeader = false
        val lines = code.lineSequence().take(DIFF_DETECTION_LINES)
        for (line in lines) {
            when {
                line.startsWith("@@") || line.startsWith("diff --git") -> {
                    hasHunk = true
                    break
                }

                line.startsWith("--- ") -> hasMinusHeader = true
                line.startsWith("+++ ") -> hasPlusHeader = true
            }
        }
        return hasHunk || (hasMinusHeader && hasPlusHeader)
    }

    private fun diffTone(line: String): CodeLineTone = when {
        line.startsWith("@@") -> CodeLineTone.HUNK
        line.startsWith("+++") || line.startsWith("---") ||
            line.startsWith("diff ") || line.startsWith("index ") -> CodeLineTone.META

        line.startsWith("+") -> CodeLineTone.ADDED
        line.startsWith("-") -> CodeLineTone.REMOVED
        else -> CodeLineTone.NORMAL
    }

    private fun tokenize(line: String, language: String): List<CodeTokenSpan> {
        val spans = mutableListOf<CodeTokenSpan>()
        var index = 0
        while (index < line.length) {
            val next = nextToken(line, index, language)
            if (next == null) {
                index++
                continue
            }
            spans.add(CodeTokenSpan(index, next.end, next.kind))
            index = next.end
        }
        return spans
    }

    private data class TokenMatch(val end: Int, val kind: CodeTokenKind)

    private fun nextToken(line: String, index: Int, language: String): TokenMatch? {
        val char = line[index]
        return when {
            isLineComment(line, index, language) -> TokenMatch(line.length, CodeTokenKind.COMMENT)
            char == '/' && isBlockCommentStart(line, index) -> {
                val close = line.indexOf("*/", index + 2)
                val end = if (close >= 0) close + 2 else line.length
                TokenMatch(end, CodeTokenKind.COMMENT)
            }

            char == '"' || char == '\'' || char == '`' ->
                TokenMatch(stringEnd(line, index), CodeTokenKind.STRING)

            char.isDigit() -> TokenMatch(numberEnd(line, index), CodeTokenKind.NUMBER)
            isIdentifierStart(char) -> {
                val end = identifierEnd(line, index)
                val kind = if (line.substring(index, end) in KEYWORDS) CodeTokenKind.KEYWORD else null
                kind?.let { TokenMatch(end, it) }
            }

            else -> null
        }
    }

    private fun isLineComment(line: String, index: Int, language: String): Boolean {
        val char = line[index]
        if (char == '/' && index + 1 < line.length && line[index + 1] == '/') return true
        return char == '#' && (language in HASH_COMMENT_LANGUAGES || language.isEmpty())
    }

    private fun isBlockCommentStart(line: String, index: Int): Boolean =
        index + 1 < line.length && line[index + 1] == '*'

    private fun stringEnd(line: String, start: Int): Int {
        val quote = line[start]
        var index = start + 1
        while (index < line.length) {
            val char = line[index]
            if (char == '\\' && index + 1 < line.length) {
                index += 2
                continue
            }
            if (char == quote) return index + 1
            index++
        }
        return line.length
    }

    private fun numberEnd(line: String, start: Int): Int {
        var index = start
        while (index < line.length) {
            val char = line[index]
            val decimalPoint = char == '.' && index + 1 < line.length && line[index + 1].isDigit()
            if (char.isLetterOrDigit() || char == '_' || decimalPoint) {
                index++
            } else {
                break
            }
        }
        return index
    }

    private fun isIdentifierStart(char: Char): Boolean =
        char.isLetter() || char == '_' || char == '$' || char == '@'

    private fun identifierEnd(line: String, start: Int): Int {
        var index = start + 1
        while (index < line.length) {
            val char = line[index]
            if (char.isLetterOrDigit() || char == '_' || char == '$') index++ else break
        }
        return index
    }

    private const val DIFF_DETECTION_LINES = 60
}
