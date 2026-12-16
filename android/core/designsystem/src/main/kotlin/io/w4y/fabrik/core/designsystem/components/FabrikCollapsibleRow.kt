package io.w4y.fabrik.core.designsystem.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone

/**
 * Expandable row for Thinking blocks and Tool Call steps: leading icon, concise title,
 * optional subtitle and status pill, animated chevron, and an animated body.
 * Set [compact] for the quiet timeline variant used inside connected tool call rails.
 */
@Composable
fun FabrikCollapsibleRow(
    title: String,
    modifier: Modifier = Modifier,
    leadingIcon: ImageVector? = null,
    subtitle: String? = null,
    statusLabel: String? = null,
    statusTone: StatusTone = StatusTone.NEUTRAL,
    initiallyExpanded: Boolean = false,
    compact: Boolean = false,
    onExpandedChange: (Boolean) -> Unit = {},
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(FabrikRadius.Card)
    var expanded by rememberSaveable { mutableStateOf(initiallyExpanded) }
    val chevronRotation by animateFloatAsState(
        targetValue = if (expanded) 180f else 0f,
        animationSpec = tween(durationMillis = 160),
        label = "fabrik-collapsible-chevron",
    )
    val containerColor by animateColorAsState(
        targetValue = when {
            !compact -> colors.bgCard
            expanded -> colors.bgSunken.copy(alpha = 0.55f)
            else -> Color.Transparent
        },
        animationSpec = tween(durationMillis = 160),
        label = "fabrik-collapsible-bg",
    )
    val borderColor = if (compact) colors.borderLineSubtle else colors.borderLine
    val onToggle = {
        val next = !expanded
        haptics.tap()
        expanded = next
        onExpandedChange(next)
    }
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(shape)
            .background(containerColor)
            .border(BorderStroke(1.dp, borderColor), shape),
    ) {
        CollapsibleHeader(
            title = title,
            expanded = expanded,
            chevronRotation = chevronRotation,
            onToggle = onToggle,
            leadingIcon = leadingIcon,
            subtitle = subtitle,
            statusLabel = statusLabel,
            statusTone = statusTone,
            compact = compact,
        )
        AnimatedVisibility(
            visible = expanded,
            enter = expandVertically(animationSpec = tween(160)) + fadeIn(animationSpec = tween(160)),
            exit = shrinkVertically(animationSpec = tween(160)) + fadeOut(animationSpec = tween(100)),
        ) {
            CollapsibleBody(compact = compact, content = content)
        }
    }
}

@Composable
private fun CollapsibleHeader(
    title: String,
    expanded: Boolean,
    chevronRotation: Float,
    onToggle: () -> Unit,
    leadingIcon: ImageVector? = null,
    subtitle: String? = null,
    statusLabel: String? = null,
    statusTone: StatusTone = StatusTone.NEUTRAL,
    compact: Boolean = false,
) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button, onClick = onToggle)
            .semantics { stateDescription = if (expanded) "Expanded" else "Collapsed" }
            .heightIn(min = TouchTarget)
            .padding(
                horizontal = if (compact) 10.dp else 12.dp,
                vertical = if (compact) 8.dp else 10.dp,
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (leadingIcon != null) {
            Icon(
                imageVector = leadingIcon,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(if (compact) 16.dp else 18.dp),
            )
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                style = if (compact) {
                    FabrikTextStyles.BodyStrong.copy(fontSize = 13.5.sp, lineHeight = 19.sp)
                } else {
                    FabrikTextStyles.Title
                },
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (subtitle != null) {
                Text(
                    text = subtitle,
                    style = if (compact) {
                        FabrikTextStyles.Code.copy(fontSize = 11.5.sp, lineHeight = 15.sp)
                    } else {
                        FabrikTextStyles.Meta
                    },
                    color = colors.textMuted,
                    maxLines = if (compact) 1 else 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (statusLabel != null) {
            FabrikPillBadge(text = statusLabel, tone = statusTone)
        }
        Icon(
            imageVector = Icons.Rounded.ExpandMore,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier
                .size(if (compact) 18.dp else 20.dp)
                .rotate(chevronRotation),
        )
    }
}

@Composable
private fun CollapsibleBody(
    compact: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(
                start = if (compact) 10.dp else 12.dp,
                end = if (compact) 10.dp else 12.dp,
                bottom = if (compact) 10.dp else 12.dp,
            ),
    ) {
        HorizontalDivider(
            color = colors.borderLineSubtle,
            thickness = 1.dp,
            modifier = Modifier.padding(bottom = if (compact) 8.dp else 10.dp),
        )
        content()
    }
}
