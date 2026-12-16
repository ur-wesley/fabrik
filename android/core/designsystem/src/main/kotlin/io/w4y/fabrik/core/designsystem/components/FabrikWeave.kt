package io.w4y.fabrik.core.designsystem.components

import androidx.compose.foundation.layout.Spacer
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** A folded ribbon of threads. The left edge stays clear for the title at any width. */
@Composable
fun FabrikWeave(modifier: Modifier = Modifier) {
    val colors = LocalFabrikColors.current
    Spacer(
        modifier.drawWithCache {
            val w = size.width
            val h = size.height
            val ink = colors.accent
            val glow = Brush.radialGradient(
                colors = listOf(ink.copy(alpha = 0.14f), Color.Transparent),
                center = Offset(0.91f * w, 0.49f * h),
                radius = (0.54f * h).coerceAtLeast(1f),
            )
            val silk = Brush.horizontalGradient(
                0.25f to Color.Transparent,
                0.56f to ink.copy(alpha = 0.06f),
                0.84f to ink.copy(alpha = 0.52f),
                1f to ink.copy(alpha = 0.18f),
            )
            val ribbon = Path().apply {
                for (line in 0..34) {
                    val t = line / 34f
                    moveTo(0.23f * w, (0.62f + t * 0.26f) * h)
                    cubicTo(
                        0.64f * w, (0.05f + t * 1.36f) * h,
                        0.72f * w, (1.48f - t * 1.67f) * h,
                        1.08f * w, (0.10f + t * 0.53f) * h,
                    )
                }
            }
            val stroke = Stroke(width = 0.68.dp.toPx())
            onDrawBehind {
                drawRect(glow)
                drawPath(ribbon, silk, style = stroke)
            }
        },
    )
}
