package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.chat.model.ToolStepState
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.components.FabrikCollapsibleRow
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikPillBadge
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.ToolEditEvent
import io.w4y.fabrik.core.protocol.ToolExecEvent
import io.w4y.fabrik.core.protocol.ToolLocation
import java.util.Locale

/** Connected tool-call timeline: compact rows linked by a quiet hairline rail. */
@Composable
internal fun ToolCallsTimeline(steps: List<ToolStepState>) {
    Column(modifier = Modifier.fillMaxWidth()) {
        steps.forEach { step ->
            ToolStepRow(step)
        }
    }
}

@Composable
private fun ToolStepRow(step: ToolStepState) {
    val colors = LocalFabrikColors.current
    val renderStep = isHtmlRenderTool(step.tool)
    val title = if (renderStep) "Rendered ${renderTitle(step)}" else step.title.ifBlank { step.tool.ifBlank { "Tool" } }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .drawBehind {
                val x = RAIL_CENTER_DP.dp.toPx()
                drawLine(
                    color = colors.borderLineSubtle,
                    start = Offset(x, 0f),
                    end = Offset(x, size.height),
                    strokeWidth = 1.dp.toPx(),
                )
            }
            .padding(bottom = 4.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            modifier = Modifier.width(RAIL_WIDTH_DP.dp).padding(top = 10.dp),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                modifier = Modifier
                    .size(16.dp)
                    .clip(CircleShape)
                    .background(colors.bgBase),
                contentAlignment = Alignment.Center,
            ) {
                ToolStatusIndicator(step.status)
            }
        }
        if (renderStep) {
            RenderedHtmlNote(title = title, modifier = Modifier.weight(1f))
        } else {
            FabrikCollapsibleRow(
                title = title,
                compact = true,
                leadingIcon = toolStepIcon(step.toolKind, step.tool),
                subtitle = toolStepSubtitle(step),
                modifier = Modifier.weight(1f),
            ) {
                ToolStepDetail(step)
            }
        }
    }
}

@Composable
private fun RenderedHtmlNote(title: String, modifier: Modifier = Modifier) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = modifier.padding(horizontal = 8.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.AutoAwesome,
            contentDescription = null,
            tint = colors.accent,
            modifier = Modifier.size(15.dp),
        )
        Text(
            text = title,
            style = FabrikTextStyles.BodyStrong.copy(fontSize = 13.sp, lineHeight = 18.sp),
            color = colors.textFg,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

private fun isHtmlRenderTool(tool: String): Boolean =
    tool.trim().lowercase(Locale.ROOT).endsWith("chat_render_html")

private fun renderTitle(step: ToolStepState): String {
    val title = step.title.trim()
    if (title.isNotEmpty() && !title.startsWith("<")) return title
    return "HTML page"
}

@Composable
private fun ToolStatusIndicator(status: String) {
    val colors = LocalFabrikColors.current
    val normalized = status.lowercase()
    when (normalized) {
        "done", "completed", "complete", "success" -> Icon(
            imageVector = Icons.Rounded.CheckCircle,
            contentDescription = "Done",
            tint = colors.successStatus.fg,
            modifier = Modifier.size(14.dp),
        )

        "error", "failed", "canceled", "cancelled" -> Icon(
            imageVector = Icons.Rounded.ErrorOutline,
            contentDescription = "Failed",
            tint = colors.dangerStatus.fg,
            modifier = Modifier.size(14.dp),
        )

        "running", "in_progress" -> FabrikConnectionDot(
            tone = StatusTone.INFO,
            pulsing = true,
            size = 8.dp,
            contentDescription = "Running",
        )

        "" -> Box(
            modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(colors.status(StatusTone.NEUTRAL).fg),
        )

        else -> Box(
            modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(colors.status(toolStepTone(status)).fg),
        )
    }
}

@Composable
private fun ToolStepDetail(step: ToolStepState) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        step.detail?.takeIf { it.isNotBlank() }?.let { detail ->
            Text(text = detail, style = FabrikTextStyles.Body, color = colors.textMuted)
        }
        step.exec?.let { exec -> ToolExecDetail(exec) }
        step.edit?.let { edit -> ToolEditDetail(edit) }
        if (step.locations.isNotEmpty()) {
            ToolLocations(locations = step.locations)
        }
    }
}

@Composable
private fun ToolExecDetail(exec: ToolExecEvent) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (exec.command.isNotBlank()) {
            Text(
                text = "$ ${exec.command}",
                style = FabrikTextStyles.Code,
                color = colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            if (exec.cwd.isNotBlank()) {
                Text(
                    text = exec.cwd,
                    style = FabrikTextStyles.Code.copy(fontSize = 11.sp, lineHeight = 15.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            } else {
                Spacer(Modifier.weight(1f))
            }
            ExecStatusPill(exec)
        }
        if (exec.output.isNotBlank()) {
            FabrikCollapsibleRow(
                title = "Output",
                compact = true,
                initiallyExpanded = exec.running,
            ) {
                FabrikCodeBlock(
                    code = exec.output,
                    language = "shell",
                    showHeader = false,
                    embedded = true,
                )
                if (exec.truncated) {
                    Text(
                        text = "Truncated",
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                    )
                }
            }
        }
    }
}

@Composable
private fun ExecStatusPill(exec: ToolExecEvent) {
    when {
        exec.running -> FabrikPillBadge(text = "Running…", tone = StatusTone.INFO)
        exec.exitCode != null -> {
            val tone = if (exec.exitCode == 0) StatusTone.SUCCESS else StatusTone.DANGER
            FabrikPillBadge(text = "exit ${exec.exitCode}", tone = tone)
        }

        else -> Unit
    }
}

@Composable
private fun ToolEditDetail(edit: ToolEditEvent) {
    val colors = LocalFabrikColors.current
    val operation = edit.operation.ifBlank { "edit" }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (edit.path.isNotBlank()) {
                Text(
                    text = edit.path,
                    style = FabrikTextStyles.Code.copy(fontSize = 11.5.sp, lineHeight = 16.sp),
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            } else {
                Spacer(Modifier.weight(1f))
            }
            FabrikPillBadge(text = operation, tone = editOperationTone(operation))
            if (edit.adds > 0) {
                Text(
                    text = "+${edit.adds}",
                    style = FabrikTextStyles.CodeTabular.copy(fontSize = 11.5.sp),
                    color = colors.successStatus.fg,
                )
            }
            if (edit.dels > 0) {
                Text(
                    text = "−${edit.dels}",
                    style = FabrikTextStyles.CodeTabular.copy(fontSize = 11.5.sp),
                    color = colors.dangerStatus.fg,
                )
            }
        }
        val code = edit.diff.ifBlank { edit.newText.ifBlank { edit.oldText } }
        if (code.isNotBlank()) {
            val language = if (edit.diff.isNotBlank()) "diff" else edit.path.ifBlank { "diff" }
            FabrikCodeBlock(code = code, language = language, embedded = true)
        }
        if (edit.truncated) {
            Text(text = "Truncated", style = FabrikTextStyles.Meta, color = colors.textMuted)
        }
    }
}

private fun editOperationTone(operation: String): StatusTone {
    val lower = operation.trim().lowercase(Locale.ROOT)
    return when {
        lower.contains("create") || lower.contains("new") || lower.contains("add") -> StatusTone.SUCCESS
        lower.contains("delete") || lower.contains("remove") -> StatusTone.DANGER
        else -> StatusTone.INFO
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ToolLocations(locations: List<ToolLocation>) {
    val colors = LocalFabrikColors.current
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        locations.forEach { location ->
            val shape = RoundedCornerShape(percent = 50)
            Box(
                modifier = Modifier
                    .clip(shape)
                    .background(colors.bgSunken)
                    .border(BorderStroke(1.dp, colors.borderLineSubtle), shape)
                    .padding(horizontal = 8.dp, vertical = 3.dp),
            ) {
                Text(
                    text = "${location.path}${locationRange(location)}",
                    style = FabrikTextStyles.Code.copy(fontSize = 11.sp, lineHeight = 15.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

private fun toolStepSubtitle(step: ToolStepState): String? =
    step.exec?.command?.takeIf { it.isNotBlank() }
        ?: step.edit?.path?.takeIf { it.isNotBlank() }
        ?: step.locations.firstOrNull()?.path?.takeIf { it.isNotBlank() }
        ?: step.tool.takeIf { it.isNotBlank() }

private fun locationRange(location: ToolLocation): String {
    if (location.startLine <= 0) return ""
    if (location.endLine > location.startLine) return ":${location.startLine}-${location.endLine}"
    return ":${location.startLine}"
}

private const val RAIL_WIDTH_DP = 20
private const val RAIL_CENTER_DP = 10
