package io.w4y.fabrik.core.designsystem

import androidx.compose.runtime.Composable
import io.w4y.fabrik.core.designsystem.theme.FabrikAccent
import io.w4y.fabrik.core.designsystem.theme.FabrikThemeMode

/**
 * Root-package entry point kept for app callers; delegates to the theme implementation.
 */
@Composable
fun FabrikTheme(
    mode: FabrikThemeMode = FabrikThemeMode.SYSTEM,
    accent: FabrikAccent = FabrikAccent.COBALT,
    content: @Composable () -> Unit,
) {
    io.w4y.fabrik.core.designsystem.theme.FabrikTheme(
        mode = mode,
        accent = accent,
        content = content,
    )
}
