package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Crisp status dot that can softly pulse while connecting or active. */
@Composable
fun FabrikConnectionDot(
    modifier: Modifier = Modifier,
    tone: StatusTone = StatusTone.NEUTRAL,
    pulsing: Boolean = false,
    size: Dp = 8.dp,
    contentDescription: String? = null,
) {
    val colors = LocalFabrikColors.current
    val dotColor = colors.status(tone).fg
    val phase = if (pulsing) {
        val transition = rememberInfiniteTransition(label = "fabrik-dot-pulse")
        val animatedPhase by transition.animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 900, easing = FastOutSlowInEasing),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "fabrik-dot-phase",
        )
        animatedPhase
    } else {
        0f
    }
    val pulseAlpha = if (pulsing) 1f - 0.6f * phase else 1f
    val pulseScale = if (pulsing) 1f + 0.18f * phase else 1f
    val semanticsModifier = if (contentDescription != null) {
        Modifier.semantics { this.contentDescription = contentDescription }
    } else {
        Modifier
    }
    Canvas(
        modifier = modifier
            .size(size)
            .then(semanticsModifier)
            .graphicsLayer {
                alpha = pulseAlpha
                scaleX = pulseScale
                scaleY = pulseScale
            },
    ) {
        drawCircle(color = dotColor, radius = this.size.minDimension / 2f)
    }
}
