package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp

/** Inline info, warning or danger banner with an optional icon and action button. */
@Composable
fun FabrikBanner(
    message: String,
    modifier: Modifier = Modifier,
    tone: StatusTone = StatusTone.INFO,
    title: String? = null,
    icon: ImageVector? = null,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
    showLeadingStripe: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(tone)
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(IntrinsicSize.Min)
            .clip(shape)
            .background(toneColors.bg)
            .border(1.dp, toneColors.border, shape),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (showLeadingStripe) {
            Box(
                modifier = Modifier
                    .width(3.dp)
                    .fillMaxHeight()
                    .background(toneColors.fg),
            )
        }
        Row(
            modifier = Modifier
                .weight(1f)
                .padding(horizontal = 12.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (icon != null) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = toneColors.fg,
                    modifier = Modifier.size(18.dp),
                )
            }
            Column(modifier = Modifier.weight(1f)) {
                if (title != null) {
                    Text(
                        text = title,
                        style = FabrikTextStyles.BodyStrong,
                        color = toneColors.fg,
                    )
                    Spacer(Modifier.height(2.dp))
                }
                Text(
                    text = message,
                    style = FabrikTextStyles.Body,
                    color = colors.textFg,
                )
                if (actionLabel != null && onAction != null) {
                    Spacer(Modifier.height(8.dp))
                    FabrikActionButton(
                        label = actionLabel,
                        onClick = onAction,
                        variant = FabrikActionVariant.SECONDARY,
                    )
                }
            }
        }
    }
}
