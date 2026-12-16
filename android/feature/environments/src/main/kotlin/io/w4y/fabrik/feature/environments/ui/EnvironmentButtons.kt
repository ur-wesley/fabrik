package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

private data class ButtonPalette(
    val container: Color,
    val content: Color,
)

/** Accessible 48dp-minimum action button styled with Fabrik tokens. */
@Composable
internal fun EnvironmentActionButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    primary: Boolean = true,
    destructive: Boolean = false,
    enabled: Boolean = true,
    leadingIcon: ImageVector? = null,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val palette = buttonPalette(colors, primary, destructive, enabled)
    val shape = RoundedCornerShape(FabrikRadius.Control)
    val border = buttonBorder(colors, primary, destructive, enabled)
    val bordered = if (border != null) Modifier.border(border, shape) else Modifier
    Row(
        modifier = modifier
            .defaultMinSize(minHeight = 48.dp)
            .clip(shape)
            .background(palette.container)
            .then(bordered)
            .clickable(enabled = enabled, role = Role.Button) {
                when {
                    !enabled -> Unit
                    destructive -> haptics.reject()
                    primary -> haptics.confirm()
                    else -> haptics.tap()
                }
                onClick()
            }
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
    ) {
        if (leadingIcon != null) {
            Icon(
                imageVector = leadingIcon,
                contentDescription = null,
                tint = palette.content,
                modifier = Modifier.size(18.dp),
            )
        }
        Text(
            text = text,
            style = FabrikTextStyles.Button,
            color = palette.content,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

private fun buttonPalette(
    colors: FabrikColors,
    primary: Boolean,
    destructive: Boolean,
    enabled: Boolean,
): ButtonPalette = when {
    !enabled -> ButtonPalette(colors.bgSunken, colors.textPlaceholder)
    destructive -> ButtonPalette(
        colors.dangerStatus.fg,
        if (colors.isDark) Color.Black else Color.White,
    )
    primary -> ButtonPalette(colors.btnPrimary, colors.btnPrimaryFg)
    else -> ButtonPalette(colors.bgCard, colors.textFg)
}

private fun buttonBorder(
    colors: FabrikColors,
    primary: Boolean,
    destructive: Boolean,
    enabled: Boolean,
): BorderStroke? = if (primary || destructive || !enabled) {
    null
} else {
    BorderStroke(1.dp, colors.borderLine)
}
