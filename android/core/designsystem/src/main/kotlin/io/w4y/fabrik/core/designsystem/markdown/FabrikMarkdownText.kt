package io.w4y.fabrik.core.designsystem.markdown

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckBox
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.Dangerous
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.Lightbulb
import androidx.compose.material.icons.rounded.PriorityHigh
import androidx.compose.material.icons.rounded.Warning
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.LinkInteractionListener
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status

/**
 * Streaming-safe Markdown renderer for Fabrik.
 * Links only fire [onLinkClick]; the composable never opens URLs implicitly.
 */
@Composable
fun FabrikMarkdownText(
    markdown: String,
    modifier: Modifier = Modifier,
    onLinkClick: (String) -> Unit = {},
    style: TextStyle = FabrikTextStyles.Body,
    color: Color = LocalFabrikColors.current.textFg,
    blockSpacing: Dp = 8.dp,
    mermaidRenderer: (@Composable (String) -> Unit)? = null,
) {
    val blocks = remember(markdown) { MarkdownParser.parse(markdown) }
    MarkdownBlockColumn(
        blocks = blocks,
        modifier = modifier,
        onLinkClick = onLinkClick,
        baseStyle = style,
        baseColor = color,
        blockSpacing = blockSpacing,
        mermaidRenderer = mermaidRenderer,
    )
}

@Composable
private fun MarkdownBlockColumn(
    blocks: List<MarkdownBlock>,
    modifier: Modifier,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    baseColor: Color,
    blockSpacing: Dp,
    mermaidRenderer: (@Composable (String) -> Unit)?,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(blockSpacing)) {
        for (block in blocks) {
            MarkdownBlockView(
                block = block,
                onLinkClick = onLinkClick,
                baseStyle = baseStyle,
                baseColor = baseColor,
                blockSpacing = blockSpacing,
                mermaidRenderer = mermaidRenderer,
            )
        }
    }
}

@Composable
private fun MarkdownBlockView(
    block: MarkdownBlock,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    baseColor: Color,
    blockSpacing: Dp,
    mermaidRenderer: (@Composable (String) -> Unit)?,
) {
    when (block) {
        is MarkdownBlock.Heading -> MarkdownHeading(block, onLinkClick, baseColor)
        is MarkdownBlock.Paragraph -> MarkdownInlineText(
            spans = block.content,
            onLinkClick = onLinkClick,
            style = baseStyle,
            color = baseColor,
        )
        is MarkdownBlock.CodeBlock -> FabrikCodeBlock(
            code = block.code,
            language = block.language,
        )
        is MarkdownBlock.Table -> MarkdownTable(
            block = block,
            onLinkClick = onLinkClick,
            baseStyle = baseStyle,
            baseColor = baseColor,
        )
        is MarkdownBlock.BulletList -> MarkdownBulletList(
            items = block.items,
            onLinkClick = onLinkClick,
            style = baseStyle,
            color = baseColor,
        )
        is MarkdownBlock.OrderedList -> MarkdownOrderedList(
            block = block,
            onLinkClick = onLinkClick,
            style = baseStyle,
            color = baseColor,
        )
        is MarkdownBlock.TaskList -> MarkdownTaskList(
            block = block,
            onLinkClick = onLinkClick,
            style = baseStyle,
            color = baseColor,
        )
        is MarkdownBlock.Alert -> MarkdownAlert(
            block = block,
            onLinkClick = onLinkClick,
            baseStyle = baseStyle,
            blockSpacing = blockSpacing,
            mermaidRenderer = mermaidRenderer,
        )
        is MarkdownBlock.Mermaid -> MarkdownMermaid(block, mermaidRenderer)
        is MarkdownBlock.BlockQuote -> MarkdownBlockQuote(
            blocks = block.blocks,
            onLinkClick = onLinkClick,
            baseStyle = baseStyle,
            blockSpacing = blockSpacing,
            mermaidRenderer = mermaidRenderer,
        )
        MarkdownBlock.HorizontalRule -> HorizontalRuleView()
    }
}

@Composable
private fun MarkdownMermaid(
    block: MarkdownBlock.Mermaid,
    mermaidRenderer: (@Composable (String) -> Unit)?,
) {
    if (mermaidRenderer != null && block.isClosed) {
        mermaidRenderer(block.source)
    } else {
        FabrikCodeBlock(code = block.source, language = "mermaid")
    }
}

@Composable
private fun MarkdownHeading(
    block: MarkdownBlock.Heading,
    onLinkClick: (String) -> Unit,
    color: Color,
) {
    val style = when (block.level) {
        1 -> FabrikTextStyles.Heading
        2 -> FabrikTextStyles.Heading.copy(fontSize = 17.sp, lineHeight = 22.sp)
        3 -> FabrikTextStyles.Heading.copy(fontSize = 16.sp, lineHeight = 21.sp)
        else -> FabrikTextStyles.Heading.copy(fontSize = 15.sp, lineHeight = 20.sp)
    }
    MarkdownInlineText(
        spans = block.content,
        onLinkClick = onLinkClick,
        style = style,
        color = color,
    )
}

@Composable
private fun MarkdownInlineText(
    spans: List<MarkdownInline>,
    onLinkClick: (String) -> Unit,
    style: TextStyle,
    color: Color,
) {
    val colors = LocalFabrikColors.current
    val annotated = remember(spans, colors, onLinkClick) {
        buildInlineAnnotatedString(spans, colors, onLinkClick)
    }
    if (annotated.text.isNotEmpty()) {
        Text(text = annotated, style = style, color = color)
    }
}

private fun buildInlineAnnotatedString(
    spans: List<MarkdownInline>,
    colors: FabrikColors,
    onLinkClick: (String) -> Unit,
): AnnotatedString {
    val builder = AnnotatedString.Builder()
    appendInlineSpans(builder, spans, colors, onLinkClick)
    return builder.toAnnotatedString()
}

private fun appendInlineSpans(
    builder: AnnotatedString.Builder,
    spans: List<MarkdownInline>,
    colors: FabrikColors,
    onLinkClick: (String) -> Unit,
) {
    for (span in spans) {
        when (span) {
            is MarkdownInline.Text -> builder.append(span.text)
            is MarkdownInline.Bold -> {
                builder.pushStyle(SpanStyle(fontWeight = FontWeight.SemiBold))
                appendInlineSpans(builder, span.children, colors, onLinkClick)
                builder.pop()
            }
            is MarkdownInline.Italic -> {
                builder.pushStyle(SpanStyle(fontStyle = FontStyle.Italic))
                appendInlineSpans(builder, span.children, colors, onLinkClick)
                builder.pop()
            }
            is MarkdownInline.Strike -> {
                builder.pushStyle(SpanStyle(textDecoration = TextDecoration.LineThrough))
                appendInlineSpans(builder, span.children, colors, onLinkClick)
                builder.pop()
            }
            is MarkdownInline.InlineCode -> appendInlineCode(builder, span.code, colors)
            is MarkdownInline.Link -> appendLink(builder, span, colors, onLinkClick)
        }
    }
}

private fun appendInlineCode(
    builder: AnnotatedString.Builder,
    code: String,
    colors: FabrikColors,
) {
    builder.pushStyle(
        SpanStyle(
            fontFamily = FontFamily.Monospace,
            fontSize = 13.sp,
            background = colors.bgSunken,
            color = colors.textFg,
        ),
    )
    builder.append(code)
    builder.pop()
}

private fun appendLink(
    builder: AnnotatedString.Builder,
    link: MarkdownInline.Link,
    colors: FabrikColors,
    onLinkClick: (String) -> Unit,
) {
    val annotation = LinkAnnotation.Clickable(
        tag = link.url,
        styles = TextLinkStyles(
            style = SpanStyle(
                color = colors.accentText,
                textDecoration = TextDecoration.Underline,
            ),
        ),
        linkInteractionListener = LinkInteractionListener { onLinkClick(link.url) },
    )
    builder.pushLink(annotation)
    if (link.text.isEmpty()) {
        builder.append(link.url)
    } else {
        appendInlineSpans(builder, link.text, colors, onLinkClick)
    }
    builder.pop()
}

@Composable
private fun MarkdownTable(
    block: MarkdownBlock.Table,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    baseColor: Color,
) {
    val colors = LocalFabrikColors.current
    val scrollState = rememberScrollState()
    val widths = remember(block) { tableColumnWidths(block) }
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(BorderStroke(1.dp, colors.borderLine), shape)
            .horizontalScroll(scrollState),
    ) {
        Column {
            MarkdownTableRow(
                cells = block.headers,
                alignments = block.alignments,
                widths = widths,
                header = true,
                onLinkClick = onLinkClick,
                baseStyle = baseStyle,
                baseColor = baseColor,
            )
            block.rows.forEach { row ->
                HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
                MarkdownTableRow(
                    cells = row,
                    alignments = block.alignments,
                    widths = widths,
                    header = false,
                    onLinkClick = onLinkClick,
                    baseStyle = baseStyle,
                    baseColor = baseColor,
                )
            }
        }
    }
}

@Composable
private fun MarkdownTableRow(
    cells: List<List<MarkdownInline>>,
    alignments: List<TableAlignment>,
    widths: List<Dp>,
    header: Boolean,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    baseColor: Color,
) {
    val colors = LocalFabrikColors.current
    Row(modifier = Modifier.background(if (header) colors.bgSunken else Color.Transparent)) {
        cells.forEachIndexed { index, cell ->
            val alignment = alignments.getOrNull(index) ?: TableAlignment.LEFT
            val boxAlignment = when (alignment) {
                TableAlignment.LEFT -> Alignment.CenterStart
                TableAlignment.CENTER -> Alignment.Center
                TableAlignment.RIGHT -> Alignment.CenterEnd
            }
            val width = widths.getOrNull(index) ?: 120.dp
            Box(
                modifier = Modifier
                    .width(width)
                    .drawBehind {
                        if (index < cells.lastIndex) {
                            drawLine(
                                color = colors.borderLineSubtle,
                                start = androidx.compose.ui.geometry.Offset(size.width, 0f),
                                end = androidx.compose.ui.geometry.Offset(size.width, size.height),
                                strokeWidth = 1.dp.toPx(),
                            )
                        }
                    }
                    .padding(horizontal = 10.dp, vertical = 8.dp),
                contentAlignment = boxAlignment,
            ) {
                MarkdownInlineText(
                    spans = cell,
                    onLinkClick = onLinkClick,
                    style = if (header) baseStyle.copy(fontWeight = FontWeight.SemiBold) else baseStyle,
                    color = if (header) colors.textFg else baseColor,
                )
            }
        }
    }
}

private fun tableColumnWidths(table: MarkdownBlock.Table): List<Dp> {
    val columns = table.headers.size
    return List(columns) { column ->
        val headerLength = inlineTextLength(table.headers.getOrNull(column).orEmpty())
        val bodyLength = table.rows.maxOfOrNull { row ->
            inlineTextLength(row.getOrNull(column).orEmpty())
        } ?: 0
        val chars = maxOf(headerLength, bodyLength).coerceIn(8, 36)
        ((chars * 7 + 28).coerceIn(88, 240)).dp
    }
}

private fun inlineTextLength(spans: List<MarkdownInline>): Int = spans.sumOf { span ->
    when (span) {
        is MarkdownInline.Text -> span.text.length
        is MarkdownInline.Bold -> inlineTextLength(span.children)
        is MarkdownInline.Italic -> inlineTextLength(span.children)
        is MarkdownInline.Strike -> inlineTextLength(span.children)
        is MarkdownInline.InlineCode -> span.code.length
        is MarkdownInline.Link -> inlineTextLength(span.text)
    }
}

@Composable
private fun MarkdownTaskList(
    block: MarkdownBlock.TaskList,
    onLinkClick: (String) -> Unit,
    style: TextStyle,
    color: Color,
) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
        for (item in block.items) {
            val itemStyle = if (item.checked) {
                style.copy(textDecoration = TextDecoration.LineThrough)
            } else {
                style
            }
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(
                    imageVector = if (item.checked) Icons.Rounded.CheckBox else Icons.Rounded.CheckBoxOutlineBlank,
                    contentDescription = if (item.checked) "Completed" else "Not completed",
                    tint = if (item.checked) colors.accent else colors.textMuted,
                    modifier = Modifier.size(18.dp),
                )
                Box(modifier = Modifier.weight(1f)) {
                    MarkdownInlineText(
                        spans = item.content,
                        onLinkClick = onLinkClick,
                        style = itemStyle,
                        color = if (item.checked) colors.textMuted else color,
                    )
                }
            }
        }
    }
}

@Composable
private fun MarkdownAlert(
    block: MarkdownBlock.Alert,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    blockSpacing: Dp,
    mermaidRenderer: (@Composable (String) -> Unit)?,
) {
    val colors = LocalFabrikColors.current
    val tone = alertTone(block.kind)
    val toneColors = colors.status(tone)
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(IntrinsicSize.Min)
            .clip(shape)
            .background(toneColors.bg)
            .border(BorderStroke(1.dp, toneColors.border), shape),
    ) {
        Box(
            modifier = Modifier
                .width(3.dp)
                .fillMaxHeight()
                .background(toneColors.fg),
        )
        Column(
            modifier = Modifier.weight(1f).padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(
                    imageVector = alertIcon(block.kind),
                    contentDescription = null,
                    tint = toneColors.fg,
                    modifier = Modifier.size(18.dp),
                )
                Text(
                    text = alertLabel(block.kind),
                    style = FabrikTextStyles.Label,
                    color = toneColors.fg,
                )
            }
            if (block.blocks.isNotEmpty()) {
                MarkdownBlockColumn(
                    blocks = block.blocks,
                    modifier = Modifier.fillMaxWidth(),
                    onLinkClick = onLinkClick,
                    baseStyle = baseStyle,
                    baseColor = colors.textFg,
                    blockSpacing = blockSpacing,
                    mermaidRenderer = mermaidRenderer,
                )
            }
        }
    }
}

private fun alertTone(kind: AlertKind): StatusTone = when (kind) {
    AlertKind.NOTE -> StatusTone.INFO
    AlertKind.TIP -> StatusTone.SUCCESS
    AlertKind.IMPORTANT -> StatusTone.PURPLE
    AlertKind.WARNING -> StatusTone.WARNING
    AlertKind.CAUTION -> StatusTone.DANGER
}

private fun alertIcon(kind: AlertKind): ImageVector = when (kind) {
    AlertKind.NOTE -> Icons.Rounded.Info
    AlertKind.TIP -> Icons.Rounded.Lightbulb
    AlertKind.IMPORTANT -> Icons.Rounded.PriorityHigh
    AlertKind.WARNING -> Icons.Rounded.Warning
    AlertKind.CAUTION -> Icons.Rounded.Dangerous
}

private fun alertLabel(kind: AlertKind): String = when (kind) {
    AlertKind.NOTE -> "Note"
    AlertKind.TIP -> "Tip"
    AlertKind.IMPORTANT -> "Important"
    AlertKind.WARNING -> "Warning"
    AlertKind.CAUTION -> "Caution"
}

@Composable
private fun MarkdownBulletList(
    items: List<List<MarkdownInline>>,
    onLinkClick: (String) -> Unit,
    style: TextStyle,
    color: Color,
) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        for (item in items) {
            Row(verticalAlignment = Alignment.Top) {
                Text(
                    text = "•",
                    style = style,
                    color = colors.textMuted,
                    modifier = Modifier.width(18.dp),
                )
                MarkdownInlineText(
                    spans = item,
                    onLinkClick = onLinkClick,
                    style = style,
                    color = color,
                )
            }
        }
    }
}

@Composable
private fun MarkdownOrderedList(
    block: MarkdownBlock.OrderedList,
    onLinkClick: (String) -> Unit,
    style: TextStyle,
    color: Color,
) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        block.items.forEachIndexed { index, item ->
            Row(verticalAlignment = Alignment.Top) {
                Text(
                    text = "${block.start + index}.",
                    style = style,
                    color = colors.textMuted,
                    modifier = Modifier.widthIn(min = 20.dp),
                )
                Spacer(Modifier.width(6.dp))
                MarkdownInlineText(
                    spans = item,
                    onLinkClick = onLinkClick,
                    style = style,
                    color = color,
                )
            }
        }
    }
}

@Composable
private fun MarkdownBlockQuote(
    blocks: List<MarkdownBlock>,
    onLinkClick: (String) -> Unit,
    baseStyle: TextStyle,
    blockSpacing: Dp,
    mermaidRenderer: (@Composable (String) -> Unit)?,
) {
    if (blocks.isNotEmpty()) {
        val colors = LocalFabrikColors.current
        Row(modifier = Modifier.height(IntrinsicSize.Min)) {
            Box(
                modifier = Modifier
                    .width(3.dp)
                    .fillMaxHeight()
                    .clip(RoundedCornerShape(percent = 50))
                    .background(colors.borderLine),
            )
            Spacer(Modifier.width(10.dp))
            MarkdownBlockColumn(
                blocks = blocks,
                modifier = Modifier.weight(1f),
                onLinkClick = onLinkClick,
                baseStyle = baseStyle,
                baseColor = colors.textMuted,
                blockSpacing = blockSpacing,
                mermaidRenderer = mermaidRenderer,
            )
        }
    }
}

@Composable
private fun HorizontalRuleView() {
    val colors = LocalFabrikColors.current
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp)
            .height(1.dp)
            .background(colors.borderLineSubtle),
    )
}
