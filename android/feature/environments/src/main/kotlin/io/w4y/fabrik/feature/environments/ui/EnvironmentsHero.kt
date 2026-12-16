package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsUiState

/** Hero setup card: primary QR scan CTA, quiet manual address row and optional demo pill. */
@Composable
internal fun EasySetupCard(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
    onOpenDebugMock: (() -> Unit)?,
) {
    val colors = LocalFabrikColors.current
    FabrikCard(contentPadding = PaddingValues(16.dp)) {
        Text(text = "Connect to Fabrik", style = FabrikTextStyles.Title, color = colors.textFg)
        Spacer(Modifier.height(4.dp))
        Text(
            text = "Scan the QR code from Fabrik on your computer. Works over Wi-Fi and Tailscale.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(14.dp))
        EnvironmentActionButton(
            text = "Scan QR code",
            onClick = callbacks.onOpenQrScanner,
            leadingIcon = Icons.Rounded.QrCodeScanner,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(14.dp))
        AddressDivider()
        Spacer(Modifier.height(12.dp))
        ManualAddressField(state = state, callbacks = callbacks)
        if (onOpenDebugMock != null) {
            Spacer(Modifier.height(10.dp))
            Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                DemoEnvironmentPill(onClick = onOpenDebugMock)
            }
        }
    }
}

@Composable
private fun AddressDivider() {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        HorizontalDivider(
            modifier = Modifier.weight(1f),
            color = colors.borderLineSubtle,
            thickness = 1.dp,
        )
        Text(
            text = "or connect by address",
            style = FabrikTextStyles.Meta,
            color = colors.textMuted,
            maxLines = 1,
        )
        HorizontalDivider(
            modifier = Modifier.weight(1f),
            color = colors.borderLineSubtle,
            thickness = 1.dp,
        )
    }
}

@Composable
private fun ManualAddressField(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Control)
    BasicTextField(
        value = state.manualInput,
        onValueChange = callbacks.onManualInputChange,
        modifier = Modifier.fillMaxWidth(),
        singleLine = true,
        textStyle = FabrikTextStyles.Body.copy(color = colors.textFg),
        cursorBrush = SolidColor(colors.accent),
        keyboardOptions = KeyboardOptions(
            keyboardType = KeyboardType.Uri,
            imeAction = ImeAction.Go,
        ),
        keyboardActions = KeyboardActions(onGo = { callbacks.onConnectManual() }),
        decorationBox = { innerTextField ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 48.dp)
                    .clip(shape)
                    .background(colors.bgSunken)
                    .border(1.dp, colors.borderLineSubtle, shape)
                    .padding(start = 12.dp, end = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Box(modifier = Modifier.weight(1f)) {
                    if (state.manualInput.isEmpty()) {
                        Text(
                            text = "MagicDNS name, IP:port, or fabrik://pair…",
                            style = FabrikTextStyles.Body,
                            color = colors.textPlaceholder,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    innerTextField()
                }
                ConnectArrowButton(
                    enabled = state.manualInput.isNotBlank(),
                    onClick = callbacks.onConnectManual,
                )
            }
        },
    )
}

@Composable
private fun ConnectArrowButton(
    enabled: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val outerShape = CircleShape
    Box(
        modifier = Modifier
            .size(48.dp)
            .clip(outerShape)
            .clickable(enabled = enabled, role = Role.Button) {
                haptics.confirm()
                onClick()
            }
            .semantics { contentDescription = "Connect to address" },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(34.dp)
                .clip(outerShape)
                .background(if (enabled) colors.btnPrimary else colors.bgCard)
                .border(1.dp, colors.borderLineSubtle, outerShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = Icons.AutoMirrored.Rounded.ArrowForward,
                contentDescription = null,
                tint = if (enabled) colors.btnPrimaryFg else colors.textPlaceholder,
                modifier = Modifier.size(18.dp),
            )
        }
    }
}

@Composable
private fun DemoEnvironmentPill(onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Row(
        modifier = Modifier
            .heightIn(min = 44.dp)
            .clip(RoundedCornerShape(percent = 50))
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.AutoAwesome,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(14.dp),
        )
        Text(
            text = "Try Demo Environment",
            style = FabrikTextStyles.BodyStrong.copy(fontSize = 12.5.sp),
            color = colors.textMuted,
        )
    }
}
