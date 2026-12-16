package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.feature.environments.viewmodel.PairingUiState

/** Dialog prompting for the short or console pair code printed by a remote Fabrik host. */
@Composable
internal fun ConsoleCodeDialog(
    state: PairingUiState.AwaitingConsoleCode,
    onSubmit: (String) -> Unit,
    onCancel: () -> Unit,
    onScanQr: () -> Unit = {},
) {
    val colors = LocalFabrikColors.current
    val clipboard = LocalClipboardManager.current
    var code by remember { mutableStateOf("") }
    EnvironmentDialog(title = "Enter pair code", onDismiss = onCancel) {
        Text(
            text = "Enter the 6-digit short code printed on the remote console, an fbk-… code, " +
                "or paste a pair link.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(8.dp))
        HostFingerprintChip(host = state.host, port = state.port, fingerprint = state.fingerprint)
        Spacer(Modifier.height(12.dp))
        OutlinedTextField(
            value = code,
            onValueChange = { code = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            label = { Text("Pair code") },
            placeholder = {
                Text(
                    text = "739-418 or fbk-…",
                    style = FabrikTextStyles.Body.copy(color = colors.textPlaceholder),
                )
            },
            textStyle = FabrikTextStyles.Code.copy(fontSize = 14.sp, color = colors.textFg),
            trailingIcon = {
                PasteButton(
                    onClick = {
                        val pasted = clipboard.getText()?.text?.trim().orEmpty()
                        if (pasted.isNotEmpty()) code = pasted
                    },
                )
            },
            keyboardOptions = KeyboardOptions(
                keyboardType = KeyboardType.Ascii,
                imeAction = ImeAction.Done,
            ),
            keyboardActions = KeyboardActions(
                onDone = { if (code.isNotBlank()) onSubmit(code) },
            ),
            shape = RoundedCornerShape(FabrikRadius.Control),
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = "Need a fresh code or QR? Run fabrik-server pair",
            style = FabrikTextStyles.Meta,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(12.dp))
        EnvironmentActionButton(
            text = "Scan QR instead",
            onClick = onScanQr,
            primary = false,
            leadingIcon = Icons.Rounded.QrCodeScanner,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(8.dp))
        DialogButtonRow {
            EnvironmentActionButton(text = "Cancel", onClick = onCancel, primary = false)
            EnvironmentActionButton(
                text = "Pair",
                onClick = { onSubmit(code) },
                enabled = code.isNotBlank(),
            )
        }
    }
}

@Composable
private fun PasteButton(onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    TextButton(
        onClick = onClick,
        modifier = Modifier.heightIn(min = 48.dp),
    ) {
        Text(
            text = "Paste",
            style = FabrikTextStyles.Button,
            color = colors.accent,
        )
    }
}

@Composable
private fun HostFingerprintChip(host: String, port: Int, fingerprint: String) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Control),
        color = colors.bgSunken,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(3.dp),
        ) {
            Text(
                text = "$host:$port",
                style = FabrikTextStyles.Code.copy(fontSize = 12.sp, fontWeight = FontWeight.Medium),
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = shortFingerprint(fingerprint),
                style = FabrikTextStyles.Code.copy(fontSize = 11.sp),
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** Shortens a hex certificate fingerprint for compact display without hiding both ends. */
internal fun shortFingerprint(fingerprint: String): String {
    val trimmed = fingerprint.trim()
    if (trimmed.length <= SHORT_FINGERPRINT_MAX) return trimmed
    val head = trimmed.take(SHORT_FINGERPRINT_HEAD)
    val tail = trimmed.takeLast(SHORT_FINGERPRINT_TAIL)
    return "$head…$tail"
}

private const val SHORT_FINGERPRINT_MAX = 24
private const val SHORT_FINGERPRINT_HEAD = 12
private const val SHORT_FINGERPRINT_TAIL = 8
