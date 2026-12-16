package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

/** Compact pill badge with an optional leading status dot or custom icon slot. */
@Composable
fun FabrikPillBadge(
    text: String,
    modifier: Modifier = Modifier,
    tone: StatusTone = StatusTone.NEUTRAL,
    showDot: Boolean = false,
    leadingIcon: (@Composable () -> Unit)? = null,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(tone)
    val shape = RoundedCornerShape(percent = 50)
    Row(
        modifier = modifier
            .clip(shape)
            .background(toneColors.bg)
            .border(1.dp, toneColors.border, shape)
            .padding(horizontal = 8.dp, vertical = 3.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        if (showDot) {
            FabrikConnectionDot(tone = tone, size = 6.dp)
        }
        leadingIcon?.invoke()
        Text(
            text = text,
            style = FabrikTextStyles.Pill,
            color = toneColors.fg,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
