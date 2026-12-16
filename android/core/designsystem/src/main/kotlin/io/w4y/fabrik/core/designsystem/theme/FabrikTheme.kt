package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember

/**
 * Root Fabrik theme: resolves [mode] and [accent] into sRGB design tokens,
 * provides [LocalFabrikColors], and keeps Material 3 in sync.
 */
@Composable
fun FabrikTheme(
    mode: FabrikThemeMode = FabrikThemeMode.SYSTEM,
    accent: FabrikAccent = FabrikAccent.COBALT,
    content: @Composable () -> Unit,
) {
    val systemDark = isSystemInDarkTheme()
    val darkTheme = when (mode) {
        FabrikThemeMode.SYSTEM -> systemDark
        FabrikThemeMode.LIGHT -> false
        FabrikThemeMode.DARK -> true
    }
    val colors = remember(accent, darkTheme) {
        if (darkTheme) fabrikDarkColors(accent) else fabrikLightColors(accent)
    }
    val colorScheme = remember(colors) { colors.toMaterialColorScheme() }
    CompositionLocalProvider(LocalFabrikColors provides colors) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = FabrikTypography,
            shapes = FabrikShapes,
            content = content,
        )
    }
}
