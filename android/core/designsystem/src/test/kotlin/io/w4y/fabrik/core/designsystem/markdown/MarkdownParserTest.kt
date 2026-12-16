package io.w4y.fabrik.core.designsystem.markdown

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

class MarkdownParserTest {
    @Test
    fun emptyAndBlankInputProduceNoBlocks() {
        assertTrue(MarkdownParser.parse("").isEmpty())
        assertTrue(MarkdownParser.parse("   \n\n\t  \n").isEmpty())
    }

    @Test
    fun headingsParseLevelsAndContent() {
        val h1 = MarkdownParser.parse("# Title").single()
        assertIs<MarkdownBlock.Heading>(h1)
        assertEquals(1, h1.level)
        assertEquals(listOf(MarkdownInline.Text("Title")), h1.content)

        val h3 = MarkdownParser.parse("### Deep dive").single()
        assertIs<MarkdownBlock.Heading>(h3)
        assertEquals(3, h3.level)
        assertEquals("Deep dive", inlineText(h3.content))

        val h6 = MarkdownParser.parse("###### Six").single()
        assertIs<MarkdownBlock.Heading>(h6)
        assertEquals(6, h6.level)

        val closed = MarkdownParser.parse("## Closed ##").single()
        assertIs<MarkdownBlock.Heading>(closed)
        assertEquals("Closed", inlineText(closed.content))
    }

    @Test
    fun headingMarkersWithoutSpaceStayParagraphs() {
        assertIs<MarkdownBlock.Paragraph>(MarkdownParser.parse("#hashtag").single())
        assertIs<MarkdownBlock.Paragraph>(MarkdownParser.parse("####### Seven").single())
    }

    @Test
    fun paragraphsJoinLinesAndSplitOnBlankLines() {
        val single = MarkdownParser.parse("line one\nline two").single()
        assertIs<MarkdownBlock.Paragraph>(single)
        assertEquals("line one\nline two", inlineText(single.content))

        val split = MarkdownParser.parse("first\n\nsecond")
        assertEquals(2, split.size)
        assertEquals("first", inlineText(assertIs<MarkdownBlock.Paragraph>(split[0]).content))
        assertEquals("second", inlineText(assertIs<MarkdownBlock.Paragraph>(split[1]).content))
    }

    @Test
    fun fencedCodeBlockCapturesLanguageAndBody() {
        val parsed = MarkdownParser.parse("```kotlin\nval x = 1\nprintln(x)\n```").single()
        val block = assertIs<MarkdownBlock.CodeBlock>(parsed)
        assertEquals("kotlin", block.language)
        assertEquals("val x = 1\nprintln(x)", block.code)
        assertTrue(block.isClosed)
    }

    @Test
    fun fencedCodeBlockWorksWithoutLanguageAndWithTildes() {
        val plain = assertIs<MarkdownBlock.CodeBlock>(MarkdownParser.parse("```\nplain\n```").single())
        assertEquals(null, plain.language)
        assertEquals("plain", plain.code)
        assertTrue(plain.isClosed)

        val tildes = assertIs<MarkdownBlock.CodeBlock>(
            MarkdownParser.parse("~~~python\nprint(1)\n~~~").single(),
        )
        assertEquals("python", tildes.language)
        assertEquals("print(1)", tildes.code)
        assertTrue(tildes.isClosed)
    }

    @Test
    fun unclosedStreamingFenceRendersAsActiveCodeBlock() {
        val blocks = MarkdownParser.parse("Before\n```kotlin\nfun main() {")
        assertEquals(2, blocks.size)
        assertEquals("Before", inlineText(assertIs<MarkdownBlock.Paragraph>(blocks[0]).content))
        val code = assertIs<MarkdownBlock.CodeBlock>(blocks[1])
        assertEquals("kotlin", code.language)
        assertEquals("fun main() {", code.code)
        assertFalse(code.isClosed)
    }

    @Test
    fun unclosedEmptyFenceDoesNotCrash() {
        val block = assertIs<MarkdownBlock.CodeBlock>(MarkdownParser.parse("```").single())
        assertEquals("", block.code)
        assertEquals(null, block.language)
        assertFalse(block.isClosed)
    }

    @Test
    fun closedFenceContinuesParsingFollowingBlocks() {
        val blocks = MarkdownParser.parse("```\ncode\n```\nafter")
        assertEquals(2, blocks.size)
        assertIs<MarkdownBlock.CodeBlock>(blocks[0])
        assertEquals("after", inlineText(assertIs<MarkdownBlock.Paragraph>(blocks[1]).content))
    }

    @Test
    fun codeBlockPreservesBlankLinesAndIgnoresInlineMarkdown() {
        val block = assertIs<MarkdownBlock.CodeBlock>(
            MarkdownParser.parse("```\na\n\n**not bold**\n```").single(),
        )
        assertEquals("a\n\n**not bold**", block.code)
    }

    @Test
    fun codeFenceLanguageUsesFirstToken() {
        val block = assertIs<MarkdownBlock.CodeBlock>(
            MarkdownParser.parse("```kotlin extra info\nx\n```").single(),
        )
        assertEquals("kotlin", block.language)
    }

    @Test
    fun inlineFormattingSpansParse() {
        val paragraph = MarkdownParser.parse("**bold**").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(MarkdownInline.Bold(listOf(MarkdownInline.Text("bold")))),
            paragraph.content,
        )

        val italicStar = MarkdownParser.parse("*italic*").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(MarkdownInline.Italic(listOf(MarkdownInline.Text("italic")))),
            italicStar.content,
        )

        val italicUnderscore = MarkdownParser.parse("_italic_").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(MarkdownInline.Italic(listOf(MarkdownInline.Text("italic")))),
            italicUnderscore.content,
        )

        val strike = MarkdownParser.parse("~~gone~~").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(MarkdownInline.Strike(listOf(MarkdownInline.Text("gone")))),
            strike.content,
        )

        val code = MarkdownParser.parse("`code`").single() as MarkdownBlock.Paragraph
        assertEquals(listOf(MarkdownInline.InlineCode("code")), code.content)
    }

    @Test
    fun linksCaptureLabelAndDestination() {
        val paragraph = MarkdownParser.parse("[Fabrik](https://fabrik.dev)").single()
            as MarkdownBlock.Paragraph
        assertEquals(
            listOf(
                MarkdownInline.Link(
                    text = listOf(MarkdownInline.Text("Fabrik")),
                    url = "https://fabrik.dev",
                ),
            ),
            paragraph.content,
        )
    }

    @Test
    fun mixedInlineFormattingPreservesOrder() {
        val source = "Hello **bold** and *italic* with `code` and [link](https://x.test)"
        val paragraph = MarkdownParser.parse(source).single() as MarkdownBlock.Paragraph
        val types = paragraph.content.map { it::class }
        assertEquals(
            listOf(
                MarkdownInline.Text::class,
                MarkdownInline.Bold::class,
                MarkdownInline.Text::class,
                MarkdownInline.Italic::class,
                MarkdownInline.Text::class,
                MarkdownInline.InlineCode::class,
                MarkdownInline.Text::class,
                MarkdownInline.Link::class,
            ),
            types,
        )
        assertEquals("Hello bold and italic with code and link", inlineText(paragraph.content))
    }

    @Test
    fun nestedEmphasisAndStrikeParse() {
        val nested = MarkdownParser.parse("**bold and *italic***").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(
                MarkdownInline.Bold(
                    listOf(
                        MarkdownInline.Text("bold and "),
                        MarkdownInline.Italic(listOf(MarkdownInline.Text("italic"))),
                    ),
                ),
            ),
            nested.content,
        )

        val both = MarkdownParser.parse("***both***").single() as MarkdownBlock.Paragraph
        assertEquals(
            listOf(
                MarkdownInline.Bold(
                    listOf(MarkdownInline.Italic(listOf(MarkdownInline.Text("both")))),
                ),
            ),
            both.content,
        )

        val linkBold = MarkdownParser.parse("[**Fabrik**](https://fabrik.dev)").single()
            as MarkdownBlock.Paragraph
        assertEquals(
            listOf(
                MarkdownInline.Link(
                    text = listOf(MarkdownInline.Bold(listOf(MarkdownInline.Text("Fabrik")))),
                    url = "https://fabrik.dev",
                ),
            ),
            linkBold.content,
        )
    }

    @Test
    fun intrawordUnderscoresAndEscapesStayLiteral() {
        val snake = MarkdownParser.parse("snake_case_name").single() as MarkdownBlock.Paragraph
        assertEquals(listOf(MarkdownInline.Text("snake_case_name")), snake.content)

        val escaped = MarkdownParser.parse("\\*not italic\\*").single() as MarkdownBlock.Paragraph
        assertEquals(listOf(MarkdownInline.Text("*not italic*")), escaped.content)
    }

    @Test
    fun unmatchedInlineMarkersDegradeToPlainText() {
        val cases = listOf(
            "**open",
            "~~open",
            "`open",
            "[label](unclosed",
            "**",
            "no closing [link",
        )
        for (source in cases) {
            val blocks = MarkdownParser.parse(source)
            assertEquals(1, blocks.size, "expected one block for $source")
            val paragraph = assertIs<MarkdownBlock.Paragraph>(blocks.single())
            assertEquals(source, inlineText(paragraph.content))
        }
    }

    @Test
    fun bulletListsGroupItemsAndContinuationLines() {
        val list = assertIs<MarkdownBlock.BulletList>(
            MarkdownParser.parse("- alpha\n- beta").single(),
        )
        assertEquals(2, list.items.size)
        assertEquals("alpha", inlineText(list.items[0]))
        assertEquals("beta", inlineText(list.items[1]))

        val continued = assertIs<MarkdownBlock.BulletList>(
            MarkdownParser.parse("- first line\n  continued").single(),
        )
        assertEquals(1, continued.items.size)
        assertEquals("first line continued", inlineText(continued.items.single()))

        val otherMarkers = assertIs<MarkdownBlock.BulletList>(
            MarkdownParser.parse("* star\n+ plus").single(),
        )
        assertEquals(2, otherMarkers.items.size)
    }

    @Test
    fun orderedListsPreserveStartNumber() {
        val list = assertIs<MarkdownBlock.OrderedList>(
            MarkdownParser.parse("1. one\n2. two").single(),
        )
        assertEquals(1, list.start)
        assertEquals(listOf("one", "two"), list.items.map { inlineText(it) })

        val paren = assertIs<MarkdownBlock.OrderedList>(
            MarkdownParser.parse("3) three\n4) four").single(),
        )
        assertEquals(3, paren.start)
        assertEquals(2, paren.items.size)
    }

    @Test
    fun listsInterruptParagraphsAndSwitchKinds() {
        val blocks = MarkdownParser.parse("intro\n- item\n1. first")
        assertEquals(3, blocks.size)
        assertIs<MarkdownBlock.Paragraph>(blocks[0])
        assertIs<MarkdownBlock.BulletList>(blocks[1])
        val ordered = assertIs<MarkdownBlock.OrderedList>(blocks[2])
        assertEquals(1, ordered.start)
    }

    @Test
    fun blockQuotesParseNestedMarkdown() {
        val quote = assertIs<MarkdownBlock.BlockQuote>(
            MarkdownParser.parse("> quoted **line**").single(),
        )
        assertTrue(quote.blocks.isNotEmpty())
        val paragraph = assertIs<MarkdownBlock.Paragraph>(quote.blocks.single())
        assertEquals(
            listOf(
                MarkdownInline.Text("quoted "),
                MarkdownInline.Bold(listOf(MarkdownInline.Text("line"))),
            ),
            paragraph.content,
        )

        val multiline = assertIs<MarkdownBlock.BlockQuote>(
            MarkdownParser.parse("> first\n> second").single(),
        )
        val joined = assertIs<MarkdownBlock.Paragraph>(multiline.blocks.single())
        assertEquals("first\nsecond", inlineText(joined.content))
    }

    @Test
    fun horizontalRulesRecogniseAllMarkers() {
        for (source in listOf("---", "***", "___", "- - -")) {
            assertEquals(
                listOf(MarkdownBlock.HorizontalRule),
                MarkdownParser.parse(source),
                "expected horizontal rule for $source",
            )
        }
        assertIs<MarkdownBlock.Paragraph>(MarkdownParser.parse("--").single())
    }

    @Test
    fun mixedDocumentParsesEveryBlockType() {
        val source = buildString {
            appendLine("# Title")
            appendLine()
            appendLine("Intro with **bold**.")
            appendLine()
            appendLine("- one")
            appendLine("- two")
            appendLine()
            appendLine("```kotlin")
            appendLine("val x = 1")
            appendLine("```")
            appendLine()
            appendLine("> quote")
            appendLine()
            appendLine("---")
        }
        val blocks = MarkdownParser.parse(source)
        assertEquals(6, blocks.size)
        assertIs<MarkdownBlock.Heading>(blocks[0])
        assertIs<MarkdownBlock.Paragraph>(blocks[1])
        assertIs<MarkdownBlock.BulletList>(blocks[2])
        assertIs<MarkdownBlock.CodeBlock>(blocks[3])
        assertIs<MarkdownBlock.BlockQuote>(blocks[4])
        assertEquals(MarkdownBlock.HorizontalRule, blocks[5])
    }

    @Test
    fun crlfInputNormalisesForStreamingFromNetwork() {
        val blocks = MarkdownParser.parse("# Title\r\n\r\nBody line")
        assertEquals(2, blocks.size)
        assertEquals("Title", inlineText(assertIs<MarkdownBlock.Heading>(blocks[0]).content))
        assertEquals(
            "Body line",
            inlineText(assertIs<MarkdownBlock.Paragraph>(blocks[1]).content),
        )
    }

    @Test
    fun everyStreamingPrefixParsesWithoutCrashing() {
        val sample = buildString {
            appendLine("# Heading")
            appendLine()
            appendLine("Streaming **bold** text with `code` and [link](https://fabrik.dev).")
            appendLine()
            appendLine("```kotlin")
            appendLine("fun main() {")
            appendLine("    println(\"hi\")")
            appendLine("}")
            appendLine("```")
            appendLine()
            appendLine("- done")
        }
        for (end in 0..sample.length) {
            MarkdownParser.parse(sample.substring(0, end))
        }

        val fenceOffset = sample.indexOf("```kotlin")
        val insideFenceCut = fenceOffset + "```kotlin\nfun main() {".length
        val partial = MarkdownParser.parse(sample.substring(0, insideFenceCut))
        val last = assertIs<MarkdownBlock.CodeBlock>(partial.last())
        assertFalse(last.isClosed)
        assertEquals("fun main() {", last.code)
    }

    @Test
    fun gfmTablesParseHeadersAlignmentsAndBodyRows() {
        val source = """
            | Task | Owner | Count |
            | :--- | :---: | ---: |
            | **Wire** UI | Ada | 12 |
            | Tests | `Gradle` | 7 |
        """.trimIndent()
        val table = assertIs<MarkdownBlock.Table>(MarkdownParser.parse(source).single())
        assertEquals(listOf("Task", "Owner", "Count"), table.headers.map(::inlineText))
        assertEquals(
            listOf(TableAlignment.LEFT, TableAlignment.CENTER, TableAlignment.RIGHT),
            table.alignments,
        )
        assertEquals(2, table.rows.size)
        assertEquals("Wire UI", inlineText(table.rows[0][0]))
        assertEquals("Gradle", inlineText(table.rows[1][1]))
        assertEquals("7", inlineText(table.rows[1][2]))
    }

    @Test
    fun tableCellsKeepEscapedPipesAndPadShortRows() {
        val source = "| Name | Note |\n| --- | --- |\n| a \\| b | c |\n| short |"
        val table = assertIs<MarkdownBlock.Table>(MarkdownParser.parse(source).single())
        assertEquals("a | b", inlineText(table.rows[0][0]))
        assertEquals("c", inlineText(table.rows[0][1]))
        assertEquals("short", inlineText(table.rows[1][0]))
        assertEquals("", inlineText(table.rows[1][1]))
    }

    @Test
    fun taskListsParseCheckedAndUncheckedItems() {
        val list = assertIs<MarkdownBlock.TaskList>(
            MarkdownParser.parse("- [x] Ship parser\n- [ ] Add tests\n- [X] Deploy").single(),
        )
        assertEquals(3, list.items.size)
        assertTrue(list.items[0].checked)
        assertEquals("Ship parser", inlineText(list.items[0].content))
        assertFalse(list.items[1].checked)
        assertEquals("Add tests", inlineText(list.items[1].content))
        assertTrue(list.items[2].checked)
    }

    @Test
    fun githubBlockquoteAlertsParseAllKinds() {
        val cases = mapOf(
            "NOTE" to AlertKind.NOTE,
            "TIP" to AlertKind.TIP,
            "IMPORTANT" to AlertKind.IMPORTANT,
            "WARNING" to AlertKind.WARNING,
            "CAUTION" to AlertKind.CAUTION,
        )
        for ((marker, kind) in cases) {
            val alert = assertIs<MarkdownBlock.Alert>(
                MarkdownParser.parse("> [!$marker]\n> Body **text**").single(),
                "expected alert for $marker",
            )
            assertEquals(kind, alert.kind)
            val paragraph = assertIs<MarkdownBlock.Paragraph>(alert.blocks.single())
            assertEquals("Body text", inlineText(paragraph.content))
        }
    }

    @Test
    fun mermaidFencesBecomeMermaidBlocksAndStayStreamingSafe() {
        val closed = assertIs<MarkdownBlock.Mermaid>(
            MarkdownParser.parse("```mermaid\ngraph TD\nA --> B\n```").single(),
        )
        assertEquals("graph TD\nA --> B", closed.source)
        assertTrue(closed.isClosed)

        val open = assertIs<MarkdownBlock.Mermaid>(
            MarkdownParser.parse("```Mermaid\ngraph TD\nA -->").single(),
        )
        assertEquals("graph TD\nA -->", open.source)
        assertFalse(open.isClosed)

        val other = assertIs<MarkdownBlock.CodeBlock>(
            MarkdownParser.parse("```kotlin\nval x = 1\n```").single(),
        )
        assertEquals("kotlin", other.language)
    }

    @Test
    fun specialActionFencesAreStrippedIntoActions() {
        val source = """
            Done with the work.

            ```actions
            [{"id":"a1","label":"Ship it","prompt":"Ship this now","kind":"send"},
             {"label":"Draft a plan","prompt":"Draft a plan for this"}]
            ```

            ```suggestions
            - Review | Please review the diff
            ```

            ```handoff
            {"agent":"reviewer","reason":"Ask reviewer to verify"}
            ```
        """.trimIndent()
        val stripped = stripSuggestedActionFences(source)
        assertEquals("Done with the work.", stripped.cleanMarkdown)
        assertEquals(
            listOf("Ship it", "Draft a plan", "Review", "Ask reviewer to verify"),
            stripped.extractedActions.map { it.label },
        )
        assertEquals("send", stripped.extractedActions[0].kind)
        assertEquals("Please review the diff", stripped.extractedActions[2].prompt)
        assertEquals("handoff", stripped.extractedActions[3].action)
        assertEquals("reviewer", stripped.extractedActions[3].target)
    }

    @Test
    fun unclosedActionFenceStaysVisibleWhileStreaming() {
        val partial = "Reply\n\n```actions\n[{\"label\":\"Ship\""
        val stripped = stripSuggestedActionFences(partial)
        assertEquals(partial, stripped.cleanMarkdown)
        assertTrue(stripped.extractedActions.isEmpty())
    }

    private fun inlineText(spans: List<MarkdownInline>): String = spans.joinToString("") { span ->
        when (span) {
            is MarkdownInline.Text -> span.text
            is MarkdownInline.Bold -> inlineText(span.children)
            is MarkdownInline.Italic -> inlineText(span.children)
            is MarkdownInline.Strike -> inlineText(span.children)
            is MarkdownInline.InlineCode -> span.code
            is MarkdownInline.Link -> inlineText(span.text)
        }
    }
}
