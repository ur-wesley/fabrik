package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowForward
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.SuggestedAction
import java.util.Locale

/** Merges backend suggested-action events with actions extracted from reply fences. */
fun mergeSuggestedActions(
    structured: List<SuggestedAction>,
    extracted: List<SuggestedAction>,
): List<SuggestedAction> {
    val seen = HashSet<String>()
    val merged = ArrayList<SuggestedAction>()
    for (action in structured + extracted) {
        if (merged.size >= MAX_ACTIONS) break
        val label = action.label.trim()
        val prompt = action.prompt.trim().ifEmpty { label }
        val key = prompt.lowercase(Locale.ROOT)
        if (prompt.isNotEmpty() && seen.add(key)) {
            merged.add(
                if (action.label.isNotBlank() && action.prompt.isNotBlank()) {
                    action
                } else {
                    action.copy(label = label.ifEmpty { prompt.take(MAX_LABEL_CHARS) }, prompt = prompt)
                },
            )
        }
    }
    return merged
}

/** Sleek split pills for agent-suggested follow-up actions under the latest assistant reply. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SuggestedActionChips(
    actions: List<SuggestedAction>,
    onSend: (SuggestedAction) -> Unit,
    onDraft: (SuggestedAction) -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    val visible = actions.filter { it.label.isNotBlank() || it.prompt.isNotBlank() }
    if (visible.isEmpty()) return
    val colors = LocalFabrikColors.current
    FlowRow(
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        visible.forEach { action ->
            SuggestedActionPill(
                action = action,
                enabled = enabled,
                accent = action.kind.trim().lowercase(Locale.ROOT) == "confirm",
                onSend = { onSend(action) },
                onDraft = { onDraft(action) },
            )
        }
    }
}

@Composable
private fun SuggestedActionPill(
    action: SuggestedAction,
    enabled: Boolean,
    accent: Boolean,
    onSend: () -> Unit,
    onDraft: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(percent = 50)
    val label = action.label.trim().ifEmpty { action.prompt.trim().take(MAX_LABEL_CHARS) }
    val backgroundColor = if (accent) colors.accentSubtle else colors.bgCard
    val borderColor = if (accent) colors.accentBorder else colors.borderLine
    val alpha = if (enabled) 1f else 0.5f
    Row(
        modifier = Modifier
            .heightIn(min = 40.dp)
            .widthIn(max = 320.dp)
            .clip(shape)
            .background(backgroundColor.copy(alpha = backgroundColor.alpha * alpha))
            .border(1.dp, borderColor.copy(alpha = borderColor.alpha * alpha), shape),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            modifier = Modifier
                .heightIn(min = 40.dp)
                .clickable(enabled = enabled, role = Role.Button) {
                    haptics.confirm()
                    onSend()
                }
                .padding(start = 10.dp, end = 8.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Icon(
                imageVector = actionIcon(action),
                contentDescription = null,
                tint = colors.accentText.copy(alpha = alpha),
                modifier = Modifier.size(16.dp),
            )
            Text(
                text = label,
                style = FabrikTextStyles.BodyStrong.copy(fontSize = 12.5.sp),
                color = colors.textFg.copy(alpha = alpha),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = 220.dp),
            )
        }
        if (action.kind.trim().lowercase(Locale.ROOT) != "action") {
            Box(
                modifier = Modifier
                    .width(1.dp)
                    .height(20.dp)
                    .background(colors.borderLineSubtle),
            )
            Box(
                modifier = Modifier
                    .heightIn(min = 40.dp)
                    .clickable(enabled = enabled, role = Role.Button) {
                        haptics.tap()
                        onDraft()
                    }
                    .semantics { contentDescription = "Edit $label in composer" }
                    .padding(horizontal = 9.dp),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = Icons.Rounded.Edit,
                    contentDescription = null,
                    tint = colors.textMuted.copy(alpha = alpha),
                    modifier = Modifier.size(14.dp),
                )
            }
        }
    }
}

private fun actionIcon(action: SuggestedAction): ImageVector {
    val kind = action.kind.trim().lowercase(Locale.ROOT)
    if (kind == "action") return Icons.Rounded.Bolt
    if (kind == "slash" || action.prompt.trim().startsWith("/")) return Icons.Rounded.Code
    if (kind == "confirm") return Icons.Rounded.CheckCircle
    return Icons.Rounded.ArrowForward
}

private const val MAX_ACTIONS = 5
private const val MAX_LABEL_CHARS = 56
