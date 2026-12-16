package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

internal enum class FabrikActionVariant { PRIMARY, SECONDARY }

@Composable
internal fun FabrikActionButton(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    variant: FabrikActionVariant = FabrikActionVariant.PRIMARY,
) {
    val colors = LocalFabrikColors.current
    val container = when (variant) {
        FabrikActionVariant.PRIMARY -> colors.btnPrimary
        FabrikActionVariant.SECONDARY -> colors.bgCard
    }
    val contentColor = when (variant) {
        FabrikActionVariant.PRIMARY -> colors.btnPrimaryFg
        FabrikActionVariant.SECONDARY -> colors.textFg
    }
    val border = when (variant) {
        FabrikActionVariant.PRIMARY -> null
        FabrikActionVariant.SECONDARY -> BorderStroke(1.dp, colors.borderLine)
    }
    Surface(
        onClick = onClick,
        modifier = modifier.defaultMinSize(minHeight = 36.dp),
        shape = RoundedCornerShape(FabrikRadius.Control),
        color = container,
        contentColor = contentColor,
        border = border,
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Text(
            text = label,
            style = FabrikTextStyles.Button,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
            maxLines = 1,
        )
    }
}
