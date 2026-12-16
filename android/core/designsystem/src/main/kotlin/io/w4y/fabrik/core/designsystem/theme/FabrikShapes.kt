package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Shapes
import androidx.compose.ui.unit.dp

/** Corner radii used across the Fabrik Android design system. */
object FabrikRadius {
    val Control = 10.dp
    val Card = 16.dp
    val Floating = 20.dp
    val Dialog = 28.dp
}

/** Material 3 shape scale aligned with Fabrik radius roles. */
val FabrikShapes: Shapes = Shapes(
    extraSmall = RoundedCornerShape(FabrikRadius.Control),
    small = RoundedCornerShape(12.dp),
    medium = RoundedCornerShape(FabrikRadius.Card),
    large = RoundedCornerShape(FabrikRadius.Floating),
    extraLarge = RoundedCornerShape(FabrikRadius.Dialog),
)
