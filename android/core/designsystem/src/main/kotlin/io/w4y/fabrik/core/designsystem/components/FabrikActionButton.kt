package io.w4y.fabrik.core.designsystem.components

import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.style.TextAlign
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
        modifier = modifier.sizeIn(minWidth = TouchTarget, minHeight = TouchTarget),
        shape = RoundedCornerShape(FabrikRadius.Control),
        color = container,
        contentColor = contentColor,
        border = border,
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Box(
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(text = label, style = FabrikTextStyles.Button, textAlign = TextAlign.Center)
        }
    }
}
