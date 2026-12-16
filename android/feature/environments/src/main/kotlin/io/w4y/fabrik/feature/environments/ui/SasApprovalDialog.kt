package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.feature.environments.viewmodel.PairingUiState

/** Six-digit short-authentication-string approval dialog for interactive pairing. */
@Composable
internal fun SasApprovalDialog(
    state: PairingUiState.AwaitingSasApproval,
    onCancel: () -> Unit,
    onEnterCode: () -> Unit = {},
    onScanQr: () -> Unit = {},
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    LaunchedEffect(state.sasCode) {
        haptics.confirm()
    }
    EnvironmentDialog(title = "Approve on your computer", onDismiss = onCancel) {
        Text(
            text = "Compare the code on ${state.serverName} (${state.host}:${state.port}).",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(16.dp))
        SasCodeBox(code = state.sasCode)
        Spacer(Modifier.height(16.dp))
        if (state.shortCodeAvailable) {
            ShortCodeFallbackContent(onEnterCode = onEnterCode, onScanQr = onScanQr)
            Spacer(Modifier.height(20.dp))
        } else {
            Text(
                text = "Check that the Fabrik window on your computer shows the same code, then " +
                    "click Allow there.",
                style = FabrikTextStyles.Body,
                color = colors.textFg,
            )
            Spacer(Modifier.height(20.dp))
        }
        ApprovalStatusRow(onCancel = onCancel)
    }
}

@Composable
private fun ShortCodeFallbackContent(
    onEnterCode: () -> Unit,
    onScanQr: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Text(
        text = "Only if both codes match, press y or run fabrik-server approve.",
        style = FabrikTextStyles.Body,
        color = colors.textFg,
    )
    Spacer(Modifier.height(16.dp))
    EnvironmentActionButton(
        text = "Enter 6-digit code",
        onClick = onEnterCode,
        primary = false,
        modifier = Modifier.fillMaxWidth(),
    )
    Spacer(Modifier.height(8.dp))
    EnvironmentActionButton(
        text = "Scan QR",
        onClick = onScanQr,
        primary = false,
        leadingIcon = Icons.Rounded.QrCodeScanner,
        modifier = Modifier.fillMaxWidth(),
    )
}

@Composable
private fun ApprovalStatusRow(onCancel: () -> Unit) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        FabrikConnectionDot(
            tone = StatusTone.INFO,
            pulsing = true,
            size = 10.dp,
            contentDescription = "Waiting for approval",
        )
        Text(
            text = "Waiting for approval…",
            style = FabrikTextStyles.Meta,
            color = colors.textMuted,
            modifier = Modifier.weight(1f),
        )
        EnvironmentActionButton(text = "Cancel", onClick = onCancel, primary = false)
    }
}

@Composable
private fun SasCodeBox(code: String) {
    val colors = LocalFabrikColors.current
    Text(
        text = formatSasCode(code),
        style = FabrikTextStyles.CodeTabular.copy(
            fontSize = 30.sp,
            letterSpacing = 2.sp,
            lineHeight = 36.sp,
            fontWeight = FontWeight.SemiBold,
        ),
        color = colors.textFg,
        textAlign = TextAlign.Center,
        modifier = Modifier.fillMaxWidth()
            .clip(RoundedCornerShape(FabrikRadius.Control))
            .background(colors.accent.copy(alpha = 0.08f))
            .padding(vertical = 16.dp),
    )
}

/** Formats a six-digit SAS as `NNN NNN` for easy comparison with the host screen. */
internal fun formatSasCode(code: String): String {
    val trimmed = code.trim()
    return if (trimmed.length == SAS_LENGTH) {
        "${trimmed.substring(0, SAS_GROUP_LENGTH)} ${trimmed.substring(SAS_GROUP_LENGTH)}"
    } else {
        trimmed
    }
}

private const val SAS_LENGTH = 6
private const val SAS_GROUP_LENGTH = 3
