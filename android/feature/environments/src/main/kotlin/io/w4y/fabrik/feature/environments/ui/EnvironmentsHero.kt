package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.material.icons.rounded.PlayCircleOutline
import androidx.compose.material.icons.rounded.QrCodeScanner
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
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsUiState

@Composable
internal fun PairingActions(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
    onOpenDebugMock: (() -> Unit)?,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp)) {
        if (state.saved.isEmpty()) {
            Text(
                text = "On your computer, open Pair a device in Fabrik or run fabrik-server pair.",
                style = FabrikTextStyles.Body,
                color = colors.textMuted,
            )
        } else {
            Text("ADD ANOTHER HOST", style = FabrikTextStyles.Eyebrow, color = colors.textMuted)
        }
        Spacer(Modifier.height(18.dp))
        Row(
            modifier = Modifier.fillMaxWidth()
                .clip(RoundedCornerShape(FabrikRadius.Control))
                .background(colors.btnPrimary)
                .clickable(role = Role.Button) {
                    haptics.confirm()
                    callbacks.onOpenQrScanner()
                }
                .padding(horizontal = 18.dp, vertical = 17.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Icon(Icons.Rounded.QrCodeScanner, null, Modifier.size(26.dp), tint = colors.btnPrimaryFg)
            Text(
                text = "Scan QR code",
                style = FabrikTextStyles.BodyStrong,
                color = colors.btnPrimaryFg,
                modifier = Modifier.weight(1f),
            )
            Icon(Icons.AutoMirrored.Rounded.ArrowForward, null, Modifier.size(20.dp), tint = colors.btnPrimaryFg)
        }
        Spacer(Modifier.height(26.dp))
        Text("HOST ADDRESS OR PAIR LINK", style = FabrikTextStyles.Eyebrow, color = colors.textMuted)
        Spacer(Modifier.height(10.dp))
        ManualAddressField(state = state, callbacks = callbacks)
        if (onOpenDebugMock != null) {
            Spacer(Modifier.height(14.dp))
            Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                DemoAction(onClick = onOpenDebugMock)
            }
        }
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
        modifier = Modifier.fillMaxWidth().semantics { contentDescription = "Host address or pair link" },
        singleLine = true,
        textStyle = FabrikTextStyles.Body.copy(color = colors.textFg),
        cursorBrush = SolidColor(colors.accent),
        keyboardOptions = KeyboardOptions(
            keyboardType = KeyboardType.Uri,
            imeAction = ImeAction.Go,
        ),
        keyboardActions = KeyboardActions(onGo = { if (state.manualInput.isNotBlank()) callbacks.onConnectManual() }),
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
                            text = "my-host or 192.168.1.5:7420",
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
private fun DemoAction(onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Row(
        modifier = Modifier
            .heightIn(min = 48.dp)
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
            imageVector = Icons.Rounded.PlayCircleOutline,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(14.dp),
        )
        Text(
            text = "Try the demo",
            style = FabrikTextStyles.BodyStrong.copy(fontSize = 12.5.sp),
            color = colors.textMuted,
        )
    }
}
