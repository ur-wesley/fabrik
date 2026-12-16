package io.w4y.fabrik.core.designsystem.markdown

/** Column alignment for a GFM [MarkdownBlock.Table]. */
enum class TableAlignment { LEFT, CENTER, RIGHT }

/** GitHub blockquote alert kind. */
enum class AlertKind { NOTE, TIP, IMPORTANT, WARNING, CAUTION }

/** Immutable block-level Markdown AST produced by [MarkdownParser]. */
sealed interface MarkdownBlock {
    data class Heading(val level: Int, val content: List<MarkdownInline>) : MarkdownBlock
    data class Paragraph(val content: List<MarkdownInline>) : MarkdownBlock
    data class CodeBlock(
        val language: String?,
        val code: String,
        val isClosed: Boolean = true,
    ) : MarkdownBlock
    data class BulletList(val items: List<List<MarkdownInline>>) : MarkdownBlock
    data class OrderedList(val start: Int, val items: List<List<MarkdownInline>>) : MarkdownBlock

    /** One task-list item parsed from `- [x]` / `- [ ]` syntax. */
    data class TaskItem(
        val checked: Boolean,
        val content: List<MarkdownInline>,
    )

    data class TaskList(val items: List<TaskItem>) : MarkdownBlock
    data class Table(
        val headers: List<List<MarkdownInline>>,
        val alignments: List<TableAlignment>,
        val rows: List<List<List<MarkdownInline>>>,
    ) : MarkdownBlock
    data class Alert(val kind: AlertKind, val blocks: List<MarkdownBlock>) : MarkdownBlock
    data class Mermaid(val source: String, val isClosed: Boolean = true) : MarkdownBlock
    data class BlockQuote(val blocks: List<MarkdownBlock>) : MarkdownBlock
    data object HorizontalRule : MarkdownBlock
}

/** Immutable inline-level Markdown AST. */
sealed interface MarkdownInline {
    data class Text(val text: String) : MarkdownInline
    data class Bold(val children: List<MarkdownInline>) : MarkdownInline
    data class Italic(val children: List<MarkdownInline>) : MarkdownInline
    data class Strike(val children: List<MarkdownInline>) : MarkdownInline
    data class InlineCode(val code: String) : MarkdownInline
    data class Link(val text: List<MarkdownInline>, val url: String) : MarkdownInline
}
