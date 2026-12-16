package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Compress
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.CompactionNotice
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Centered hairline divider marking a context compaction, breathing while it runs. */
@Composable
fun CompactionDivider(
    notice: CompactionNotice,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val alpha = if (notice.running) {
        val transition = rememberInfiniteTransition(label = "fabrik-compaction-breathe")
        val pulse by transition.animateFloat(
            initialValue = 0.5f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 850),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "fabrik-compaction-alpha",
        )
        pulse
    } else {
        1f
    }
    val label = notice.label.ifBlank {
        if (notice.running) "Compacting context…" else "Context compacted"
    }
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp)
            .graphicsLayer { this.alpha = alpha },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Box(
            modifier = Modifier
                .weight(1f)
                .height(1.dp)
                .background(colors.borderLineSubtle),
        )
        Icon(
            imageVector = Icons.Rounded.Compress,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(15.dp),
        )
        Text(
            text = label,
            style = FabrikTextStyles.Meta,
            color = colors.textMuted,
            maxLines = 1,
        )
        if (notice.detail.isNotBlank()) {
            Text(
                text = "· ${notice.detail}",
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                maxLines = 1,
            )
        }
        Box(
            modifier = Modifier
                .weight(1f)
                .height(1.dp)
                .background(colors.borderLineSubtle),
        )
    }
}
