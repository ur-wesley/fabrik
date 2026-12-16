package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

/** Compact picker chip for model, thinking and mode selectors (48dp minimum tap height). */
@Composable
fun FabrikSelectorChip(
    label: String,
    modifier: Modifier = Modifier,
    leadingIcon: ImageVector? = null,
    trailingIcon: ImageVector? = Icons.Rounded.ExpandMore,
    selected: Boolean = false,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Card)
    val container = when {
        !enabled -> colors.bgSunken
        selected -> colors.accentSubtle
        else -> colors.bgCard
    }
    val contentColor = when {
        !enabled -> colors.textPlaceholder
        selected -> colors.accentText
        else -> colors.textFg
    }
    val highlighted = selected && enabled
    val borderColor = if (highlighted) colors.accentBorder else colors.borderLine
    val leadingTint = if (highlighted) colors.accentText else colors.textMuted
    val trailingTint = if (enabled) colors.textMuted else colors.textPlaceholder
    Surface(
        onClick = onClick,
        modifier = modifier.sizeIn(minWidth = TouchTarget, minHeight = TouchTarget)
            .semantics { this.selected = selected },
        enabled = enabled,
        shape = shape,
        color = container,
        contentColor = contentColor,
        border = BorderStroke(if (highlighted) 2.dp else 1.dp, borderColor),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    tint = leadingTint,
                    modifier = Modifier.size(18.dp),
                )
            }
            Text(
                text = label,
                style = FabrikTextStyles.Button,
                modifier = Modifier.weight(1f, fill = false),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (trailingIcon != null) {
                Icon(
                    imageVector = trailingIcon,
                    contentDescription = null,
                    tint = trailingTint,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}
