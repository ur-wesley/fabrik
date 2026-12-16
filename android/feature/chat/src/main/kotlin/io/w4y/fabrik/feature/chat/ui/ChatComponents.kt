package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Build
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Language
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.TaskAlt
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextFieldColors
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.network.ws.ConnectionState

/** Visual style of [ChatActionButton]. */
enum class ChatButtonStyle { PRIMARY, SECONDARY, DANGER, GHOST }

/** 48dp-high action button styled with Fabrik tokens. */
@Composable
fun ChatActionButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    style: ChatButtonStyle = ChatButtonStyle.PRIMARY,
    enabled: Boolean = true,
    leadingIcon: ImageVector? = null,
) {
    val colors = LocalFabrikColors.current
    val palette = chatButtonPalette(colors, style, enabled)
    Surface(
        onClick = onClick,
        modifier = modifier.heightIn(min = 48.dp),
        enabled = enabled,
        shape = RoundedCornerShape(percent = 50),
        color = palette.container,
        contentColor = palette.content,
        border = palette.border?.let { BorderStroke(1.dp, it) },
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(Modifier.size(6.dp))
            }
            Text(
                text = label,
                style = FabrikTextStyles.Button,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** 48dp icon button with an accessible description. */
@Composable
fun ChatIconButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    tint: Color? = null,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    IconButton(
        onClick = {
            haptics.tap()
            onClick()
        },
        modifier = modifier.size(48.dp),
        enabled = enabled,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = tint ?: if (enabled) colors.textFg else colors.textPlaceholder,
            modifier = Modifier.size(22.dp),
        )
    }
}

/** Compact section heading used in drawers, tool timelines and sheets. */
@Composable
fun ChatSectionLabel(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        style = FabrikTextStyles.Label,
        color = LocalFabrikColors.current.textMuted,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        modifier = modifier.padding(start = 4.dp, top = 6.dp, bottom = 2.dp),
    )
}

/** Inline banner with an optional 48dp action button. */
@Composable
fun ChatBanner(
    message: String,
    modifier: Modifier = Modifier,
    title: String? = null,
    tone: StatusTone = StatusTone.INFO,
    icon: ImageVector? = null,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(tone)
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = shape,
        color = toneColors.bg,
        border = BorderStroke(1.dp, toneColors.border),
        tonalElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(
                verticalAlignment = Alignment.Top,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (icon != null) {
                    Icon(
                        imageVector = icon,
                        contentDescription = null,
                        tint = toneColors.fg,
                        modifier = Modifier.size(18.dp),
                    )
                }
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    if (title != null) {
                        Text(text = title, style = FabrikTextStyles.BodyStrong, color = toneColors.fg)
                    }
                    Text(text = message, style = FabrikTextStyles.Body, color = colors.textFg)
                }
            }
            if (actionLabel != null && onAction != null) {
                ChatActionButton(
                    label = actionLabel,
                    onClick = onAction,
                    style = ChatButtonStyle.SECONDARY,
                    modifier = Modifier.align(Alignment.End),
                )
            }
        }
    }
}

/** Selectable chip used for question options and new-chat choices (48dp minimum height). */
@Composable
fun ChatChoiceChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    showCheckWhenSelected: Boolean = false,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(percent = 50)
    Surface(
        onClick = onClick,
        modifier = modifier.heightIn(min = 48.dp).semantics { this.selected = selected },
        shape = shape,
        color = if (selected) colors.accentSubtle else colors.bgCard,
        contentColor = if (selected) colors.accentText else colors.textFg,
        border = BorderStroke(1.dp, if (selected) colors.accentBorder else colors.borderLine),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (selected && showCheckWhenSelected) {
                Icon(
                    imageVector = Icons.Rounded.Check,
                    contentDescription = null,
                    tint = colors.accentText,
                    modifier = Modifier.size(16.dp),
                )
            }
            Text(
                text = label,
                style = FabrikTextStyles.BodyStrong,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** 48dp dropdown menu row shared by the top bar and sidebar thread menus. */
@Composable
fun ChatDropdownMenuItem(
    text: String,
    icon: ImageVector,
    enabled: Boolean = true,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val contentColor = when {
        danger -> colors.dangerStatus.fg
        enabled -> colors.textFg
        else -> colors.textPlaceholder
    }
    DropdownMenuItem(
        text = { Text(text = text, style = FabrikTextStyles.Body, color = contentColor) },
        onClick = {
            haptics.tap()
            onClick()
        },
        enabled = enabled,
        modifier = Modifier.heightIn(min = 48.dp),
        leadingIcon = {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = if (danger) colors.dangerStatus.fg else colors.textMuted,
                modifier = Modifier.size(18.dp),
            )
        },
    )
}

/** Shared colors for outlined text fields in the chat feature. */
@Composable
fun chatOutlinedTextFieldColors(): TextFieldColors {
    val colors = LocalFabrikColors.current
    return OutlinedTextFieldDefaults.colors(
        focusedTextColor = colors.textFg,
        unfocusedTextColor = colors.textFg,
        disabledTextColor = colors.textPlaceholder,
        focusedContainerColor = colors.bgCard,
        unfocusedContainerColor = colors.bgCard,
        disabledContainerColor = colors.bgSunken,
        cursorColor = colors.accent,
        focusedBorderColor = colors.accentBorder,
        unfocusedBorderColor = colors.borderLine,
        disabledBorderColor = colors.borderLineSubtle,
        focusedPlaceholderColor = colors.textPlaceholder,
        unfocusedPlaceholderColor = colors.textPlaceholder,
        disabledPlaceholderColor = colors.textPlaceholder,
    )
}

/** Dot pulses while the transport is connecting or retrying. */
fun connectionPulse(connectionState: ConnectionState): Boolean =
    connectionState is ConnectionState.Connecting || connectionState is ConnectionState.Reconnecting

/** Maps a tool step kind to a concise leading icon. */
fun toolStepIcon(toolKind: String, tool: String = ""): ImageVector {
    val key = "${toolKind.lowercase()} ${tool.lowercase()}"
    return TOOL_ICON_RULES
        .firstOrNull { (keywords, _) -> keywords.any { keyword -> key.contains(keyword) } }
        ?.second
        ?: Icons.Rounded.Build
}

/** Maps a tool step status string to its pill tone. */
fun toolStepTone(status: String): StatusTone = when (status.lowercase()) {
    "done", "completed", "complete", "success" -> StatusTone.SUCCESS
    "error", "failed", "canceled", "cancelled" -> StatusTone.DANGER
    "running", "in_progress", "pending", "queued" -> StatusTone.INFO
    else -> StatusTone.NEUTRAL
}

/** Maps a tool step status string to its pill label. */
fun toolStepStatusLabel(status: String): String = when (status.lowercase()) {
    "done", "completed", "complete", "success" -> "Done"
    "error", "failed" -> "Failed"
    "running", "in_progress" -> "Running"
    "pending", "queued" -> "Pending"
    "canceled", "cancelled" -> "Canceled"
    "" -> "Tool"
    else -> status.replaceFirstChar { it.uppercase() }
}

private data class ChatButtonPalette(
    val container: Color,
    val content: Color,
    val border: Color?,
)

private fun chatButtonPalette(
    colors: FabrikColors,
    style: ChatButtonStyle,
    enabled: Boolean,
): ChatButtonPalette {
    val container = when {
        !enabled -> colors.bgSunken
        style == ChatButtonStyle.PRIMARY -> colors.btnPrimary
        style == ChatButtonStyle.DANGER -> colors.dangerStatus.bg
        style == ChatButtonStyle.GHOST -> Color.Transparent
        else -> colors.bgCard
    }
    val content = when {
        !enabled -> colors.textPlaceholder
        style == ChatButtonStyle.PRIMARY -> colors.btnPrimaryFg
        style == ChatButtonStyle.DANGER -> colors.dangerStatus.fg
        else -> colors.textFg
    }
    val border = when (style) {
        ChatButtonStyle.SECONDARY -> colors.borderLine
        ChatButtonStyle.DANGER -> colors.dangerStatus.border
        else -> null
    }
    return ChatButtonPalette(container = container, content = content, border = border)
}

private val TOOL_ICON_RULES: List<Pair<List<String>, ImageVector>> = listOf(
    listOf("edit", "write", "patch") to Icons.Rounded.Edit,
    listOf("exec", "shell", "bash", "terminal") to Icons.Rounded.Terminal,
    listOf("search", "grep", "glob", "find") to Icons.Rounded.Search,
    listOf("read", "file", "view") to Icons.Rounded.Description,
    listOf("web", "fetch", "http") to Icons.Rounded.Language,
    listOf("todo", "task") to Icons.Rounded.TaskAlt,
    listOf("code") to Icons.Rounded.Code,
)
