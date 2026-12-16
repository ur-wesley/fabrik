package io.w4y.fabrik.core.designsystem.components

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class CodeHighlighterTest {
    @Test
    fun diffLinesGetAddRemoveHunkAndMetaTones() {
        val diff = """
            @@ -1,3 +1,3 @@
            --- a/src/Main.kt
            +++ b/src/Main.kt
            -val old = 1
            +val new = 2
             context line
        """.trimIndent()

        val lines = CodeHighlighter.highlight(diff, "diff")

        assertEquals(6, lines.size)
        assertEquals(CodeLineTone.HUNK, lines[0].tone)
        assertEquals(CodeLineTone.META, lines[1].tone)
        assertEquals(CodeLineTone.META, lines[2].tone)
        assertEquals(CodeLineTone.REMOVED, lines[3].tone)
        assertEquals(CodeLineTone.ADDED, lines[4].tone)
        assertEquals(CodeLineTone.NORMAL, lines[5].tone)
        assertTrue(lines.all { it.tokens.isEmpty() })
    }

    @Test
    fun diffIsDetectedFromContentWithoutLanguageHint() {
        val diff = "@@ -1 +1 @@\n-old\n+new"
        val lines = CodeHighlighter.highlight(diff, null)

        assertEquals(CodeLineTone.HUNK, lines[0].tone)
        assertEquals(CodeLineTone.REMOVED, lines[1].tone)
        assertEquals(CodeLineTone.ADDED, lines[2].tone)
    }

    @Test
    fun codeLinesGetKeywordStringCommentAndNumberTokens() {
        val code = """val answer = "hello" // note 42"""
        val line = CodeHighlighter.highlight(code, "kotlin").single()

        assertEquals(CodeLineTone.NORMAL, line.tone)
        val tokens = line.tokens
        assertToken(line.text, tokens.first(), CodeTokenKind.KEYWORD, "val")
        assertTrue(
            tokens.any {
                it.kind == CodeTokenKind.STRING && line.text.substring(it.start, it.end) == "\"hello\""
            },
        )
        val comment = tokens.last()
        assertEquals(CodeTokenKind.COMMENT, comment.kind)
        assertEquals("// note 42", line.text.substring(comment.start, comment.end))
        assertTrue(tokens.all { it.start >= 0 && it.end <= line.text.length && it.start < it.end })
    }

    @Test
    fun codeTokenizerFindsNumbersAndKeywordsAcrossLines() {
        val lines = CodeHighlighter.highlight("fun main() {\n  println(42)\n}", "kotlin")

        assertToken(lines[0].text, lines[0].tokens.first(), CodeTokenKind.KEYWORD, "fun")
        val number = lines[1].tokens.firstOrNull { it.kind == CodeTokenKind.NUMBER }
        assertTrue(number != null, "expected a number token")
        assertEquals("42", lines[1].text.substring(number.start, number.end))
    }

    @Test
    fun hashCommentsOnlyApplyToHashLanguagesOrUnknown() {
        val shell = CodeHighlighter.highlight("# setup", "shell").single()
        assertEquals(CodeTokenKind.COMMENT, shell.tokens.single().kind)

        val kotlinLine = CodeHighlighter.highlight("color = 1", "kotlin").single()
        val hash = CodeHighlighter.highlight("x = 1 # note", "kotlin").single()
        assertTrue(hash.tokens.none { it.kind == CodeTokenKind.COMMENT })
        assertTrue(kotlinLine.tokens.any { it.kind == CodeTokenKind.NUMBER })
    }

    @Test
    fun emptyCodeProducesOneEmptyLine() {
        val lines = CodeHighlighter.highlight("", null)
        assertEquals(1, lines.size)
        assertEquals("", lines.first().text)
        assertTrue(lines.first().tokens.isEmpty())
    }

    private fun assertToken(
        text: String,
        span: CodeTokenSpan,
        expectedKind: CodeTokenKind,
        expectedText: String,
    ) {
        assertEquals(expectedKind, span.kind)
        assertEquals(expectedText, text.substring(span.start, span.end))
    }
}
