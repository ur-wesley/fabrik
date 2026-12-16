package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDialog
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Themed frosted-glass dialog shell used by the pairing and environment dialogs. */
@Composable
internal fun EnvironmentDialog(
    title: String,
    onDismiss: () -> Unit,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassDialog(onDismissRequest = onDismiss) {
        Text(
            text = title,
            style = FabrikTextStyles.Display.copy(fontSize = 29.sp, lineHeight = 34.sp),
            color = colors.textFg,
        )
        Spacer(Modifier.height(12.dp))
        content()
    }
}

/** Right-aligned row of dialog actions with 48dp touch targets. */
@Composable
internal fun DialogButtonRow(content: @Composable () -> Unit) {
    FlowRow(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp, androidx.compose.ui.Alignment.End),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        content = { content() },
    )
}

/** Rename dialog for a saved environment. */
@Composable
internal fun RenameEnvironmentDialog(
    initialName: String,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var name by remember { mutableStateOf(initialName) }
    EnvironmentDialog(title = "Rename environment", onDismiss = onDismiss) {
        OutlinedTextField(
            value = name,
            onValueChange = { name = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            label = { Text("Display name") },
            shape = RoundedCornerShape(FabrikRadius.Control),
        )
        Spacer(Modifier.height(16.dp))
        DialogButtonRow {
            EnvironmentActionButton(text = "Cancel", onClick = onDismiss, primary = false)
            EnvironmentActionButton(
                text = "Save",
                onClick = { onConfirm(name.trim()) },
                enabled = name.isNotBlank(),
            )
        }
    }
}

/** Confirmation dialog before removing a saved environment and deleting its token. */
@Composable
internal fun RemoveEnvironmentDialog(
    environmentName: String,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    EnvironmentDialog(title = "Remove environment", onDismiss = onDismiss) {
        Text(
            text = "Remove $environmentName from this phone? Its saved pairing token will be " +
                "deleted. You can pair it again later.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(16.dp))
        DialogButtonRow {
            EnvironmentActionButton(text = "Cancel", onClick = onDismiss, primary = false)
            EnvironmentActionButton(text = "Remove", onClick = onConfirm, destructive = true)
        }
    }
}

/** Dialog for configuring or removing the optional Tailscale API key used for peer discovery. */
@Composable
internal fun TailscaleScanDialog(
    hasKey: Boolean,
    onDismiss: () -> Unit,
    onSave: (String) -> Unit,
    onRemove: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    var apiKey by remember { mutableStateOf("") }
    EnvironmentDialog(title = "Tailscale scan", onDismiss = onDismiss) {
        Text(
            text = "Paste a read-only Tailscale API key (tskey-api-…) from Tailscale Admin Console -> " +
                "Settings -> Keys to auto-discover every Fabrik host on your tailnet. The key is " +
                "stored encrypted on this device.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Spacer(Modifier.height(12.dp))
        OutlinedTextField(
            value = apiKey,
            onValueChange = { apiKey = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            label = { Text("Tailscale API key") },
            placeholder = { Text("tskey-api-…") },
            visualTransformation = PasswordVisualTransformation(),
            shape = RoundedCornerShape(FabrikRadius.Control),
        )
        if (hasKey) {
            Spacer(Modifier.height(8.dp))
            Text(
                text = "A Tailscale key is saved. Enter a new key to replace it.",
                style = FabrikTextStyles.Meta,
                color = colors.successStatus.fg,
            )
        }
        Spacer(Modifier.height(16.dp))
        DialogButtonRow {
            if (hasKey) {
                EnvironmentActionButton(text = "Remove", onClick = onRemove, primary = false, destructive = true)
            }
            EnvironmentActionButton(text = "Cancel", onClick = onDismiss, primary = false)
            EnvironmentActionButton(
                text = "Save",
                onClick = { onSave(apiKey.trim()) },
                enabled = apiKey.trim().isNotBlank(),
            )
        }
    }
}
