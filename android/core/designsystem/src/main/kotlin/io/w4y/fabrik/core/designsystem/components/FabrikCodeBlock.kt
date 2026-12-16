package io.w4y.fabrik.core.designsystem.components

import android.content.ClipData
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val COPIED_FEEDBACK_MILLIS = 1600L
private const val CODE_FADE_WIDTH_DP = 24

/**
 * Monospace code viewer with an optional header bar (language tag + Copy button),
 * lightweight diff/code highlighting, a right-edge scroll fade and horizontal scrolling.
 * Pass [embedded] when placed inside collapsible rows or prompt cards to drop the outer border.
 */
@Composable
fun FabrikCodeBlock(
    code: String,
    modifier: Modifier = Modifier,
    language: String? = null,
    showHeader: Boolean = true,
    showCopyButton: Boolean = true,
    copyLabel: String = "Copy",
    copiedLabel: String = "Copied",
    embedded: Boolean = false,
) {
    val colors = LocalFabrikColors.current
    val clipboard = LocalClipboard.current
    val scope = rememberCoroutineScope()
    val scrollState = rememberScrollState()
    var copied by remember { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (copied) {
            delay(COPIED_FEEDBACK_MILLIS)
            copied = false
        }
    }
    val highlighted = remember(code, language) { CodeHighlighter.highlight(code, language) }
    val renderedLines = remember(highlighted, colors) {
        highlighted.map { line -> line to annotatedLine(line, colors) }
    }
    val shape = RoundedCornerShape(FabrikRadius.Card)
    val borderModifier = if (embedded) {
        Modifier
    } else {
        Modifier.border(BorderStroke(1.dp, colors.borderLine), shape)
    }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(colors.bgSunken)
            .then(borderModifier),
    ) {
        if (showHeader) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(if (embedded) colors.bgSunken else colors.bgCard)
                    .padding(horizontal = 10.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(
                    text = language?.takeIf { it.isNotBlank() } ?: "code",
                    style = FabrikTextStyles.CodeTabular.copy(fontSize = 11.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (showCopyButton) {
                    CopyButton(
                        copied = copied,
                        copyLabel = copyLabel,
                        copiedLabel = copiedLabel,
                        onClick = {
                            scope.launch {
                                clipboard.setClipEntry(
                                    ClipEntry(ClipData.newPlainText("fabrik-code", code)),
                                )
                            }
                            copied = true
                        },
                    )
                }
            }
            HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
        }
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .drawWithContent {
                    drawContent()
                    if (scrollState.maxValue > 0 && scrollState.value < scrollState.maxValue) {
                        drawRightEdgeFade(colors.bgSunken)
                    }
                }
                .horizontalScroll(scrollState),
        ) {
            SelectionContainer {
                Column(modifier = Modifier.padding(12.dp)) {
                    renderedLines.forEach { (line, annotated) ->
                        CodeLineView(line = line, annotated = annotated, colors = colors)
                    }
                }
            }
        }
    }
}

@Composable
private fun CodeLineView(
    line: HighlightedCodeLine,
    annotated: AnnotatedString,
    colors: FabrikColors,
) {
    val background = lineBackground(line.tone, colors)
    val display = if (line.text.isEmpty()) AnnotatedString(" ") else annotated
    val lineModifier = if (background == Color.Transparent) {
        Modifier
    } else {
        Modifier
            .background(background, RoundedCornerShape(4.dp))
            .padding(horizontal = 2.dp)
    }
    Text(
        text = display,
        style = FabrikTextStyles.Code,
        color = colors.textFg,
        softWrap = false,
        modifier = lineModifier,
    )
}

private fun lineBackground(tone: CodeLineTone, colors: FabrikColors): Color = when (tone) {
    CodeLineTone.ADDED -> colors.successStatus.fg.copy(alpha = 0.14f)
    CodeLineTone.REMOVED -> colors.dangerStatus.fg.copy(alpha = 0.14f)
    CodeLineTone.HUNK -> colors.accent.copy(alpha = 0.12f)
    CodeLineTone.META -> colors.textMuted.copy(alpha = 0.08f)
    CodeLineTone.NORMAL -> Color.Transparent
}

private fun annotatedLine(line: HighlightedCodeLine, colors: FabrikColors): AnnotatedString {
    if (line.tokens.isEmpty()) return AnnotatedString(line.text)
    return buildAnnotatedString {
        var cursor = 0
        for (token in line.tokens) {
            if (token.start > cursor) append(line.text.substring(cursor, token.start))
            pushStyle(SpanStyle(color = tokenColor(token.kind, colors)))
            append(line.text.substring(token.start, token.end))
            pop()
            cursor = token.end
        }
        if (cursor < line.text.length) append(line.text.substring(cursor))
    }
}

private fun tokenColor(kind: CodeTokenKind, colors: FabrikColors): Color = when (kind) {
    CodeTokenKind.KEYWORD -> colors.accentText
    CodeTokenKind.STRING -> colors.successStatus.fg
    CodeTokenKind.COMMENT -> colors.textMuted.copy(alpha = 0.78f)
    CodeTokenKind.NUMBER -> colors.warningStatus.fg
}

private fun DrawScope.drawRightEdgeFade(background: Color) {
    val fadeWidth = CODE_FADE_WIDTH_DP.dp.toPx().coerceAtMost(size.width)
    if (fadeWidth <= 0f) return
    drawRect(
        brush = Brush.horizontalGradient(
            colors = listOf(Color.Transparent, background),
            startX = size.width - fadeWidth,
            endX = size.width,
        ),
        topLeft = Offset(size.width - fadeWidth, 0f),
        size = Size(fadeWidth, size.height),
    )
}

@Composable
private fun CopyButton(
    copied: Boolean,
    copyLabel: String,
    copiedLabel: String,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(FabrikRadius.Control)
    Row(
        modifier = Modifier
            .clip(shape)
            .clickable(role = Role.Button) {
                haptics.confirm()
                onClick()
            }
            .heightIn(min = 36.dp)
            .padding(horizontal = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        AnimatedContent(
            targetState = copied,
            transitionSpec = {
                (fadeIn(tween(120)) + scaleIn(initialScale = 0.7f, animationSpec = tween(120))) togetherWith
                    (fadeOut(tween(90)) + scaleOut(targetScale = 0.7f, animationSpec = tween(90)))
            },
            label = "fabrik-copy-morph",
        ) { isCopied ->
            val tint = if (isCopied) colors.successStatus.fg else colors.textMuted
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Icon(
                    imageVector = if (isCopied) Icons.Rounded.Check else Icons.Rounded.ContentCopy,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.size(15.dp),
                )
                Text(
                    text = if (isCopied) copiedLabel else copyLabel,
                    style = FabrikTextStyles.Meta,
                    color = tint,
                )
            }
        }
    }
}
