package io.w4y.fabrik.android.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.BrightnessAuto
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.DarkMode
import androidx.compose.material.icons.rounded.LightMode
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikAccent
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.FabrikThemeMode
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.fabrikDarkColors
import io.w4y.fabrik.core.designsystem.theme.fabrikLightColors

@Composable
internal fun AppearanceMenu(
    themeMode: FabrikThemeMode,
    accent: FabrikAccent,
    onSelectTheme: (FabrikThemeMode) -> Unit,
    onSelectAccent: (FabrikAccent) -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    var open by remember { mutableStateOf(false) }
    IconButton(
        onClick = {
            haptics.tap()
            open = true
        },
        modifier = Modifier.size(TouchTarget),
    ) {
        Box(
            Modifier.size(36.dp).background(colors.accentSubtle, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                themeMode.icon(),
                "Appearance, ${themeMode.label()} theme, ${accentLabel(accent)} accent",
                Modifier.size(21.dp),
                tint = colors.accentText,
            )
        }
    }
    if (open) {
        FabrikGlassBottomSheet(onDismissRequest = { open = false }) {
            Column(
                Modifier.fillMaxWidth().verticalScroll(rememberScrollState())
                    .padding(start = 22.dp, end = 22.dp, bottom = 22.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        "Appearance", Modifier.weight(1f).semantics { heading() },
                        style = FabrikTextStyles.Display.copy(fontSize = 30.sp, lineHeight = 38.sp),
                        color = colors.textFg,
                    )
                    TextButton(onClick = { open = false }) { Text("Done", style = FabrikTextStyles.Button) }
                }
                Text("THEME", style = FabrikTextStyles.Eyebrow, color = colors.textMuted)
                Row(Modifier.fillMaxWidth().selectableGroup(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FabrikThemeMode.entries.forEach { mode ->
                        ThemeTile(mode, mode == themeMode, Modifier.weight(1f)) {
                            haptics.confirm()
                            onSelectTheme(mode)
                        }
                    }
                }
                Text("ACCENT", style = FabrikTextStyles.Eyebrow, color = colors.textMuted)
                Column(Modifier.fillMaxWidth().selectableGroup()) {
                    FabrikAccent.entries.chunked(2).forEach { pair ->
                        Row(Modifier.fillMaxWidth()) {
                            pair.forEach { option ->
                                AccentOption(option, option == accent, Modifier.weight(1f)) {
                                    haptics.confirm()
                                    onSelectAccent(option)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ThemeTile(mode: FabrikThemeMode, selected: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(18.dp)
    val color = if (selected) colors.accentText else colors.textMuted
    Column(
        modifier.clip(shape).background(if (selected) colors.accentSubtle else colors.bgCard)
            .border(1.dp, if (selected) colors.accent else colors.borderLineSubtle, shape)
            .selectable(selected, role = Role.RadioButton, onClick = onClick)
            .padding(vertical = 16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(mode.icon(), contentDescription = null, modifier = Modifier.size(23.dp), tint = color)
        Text(mode.label(), style = FabrikTextStyles.Label, color = color)
    }
}

@Composable
private fun AccentOption(option: FabrikAccent, selected: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val palette = remember(option, colors.isDark) {
        if (colors.isDark) fabrikDarkColors(option) else fabrikLightColors(option)
    }
    Row(
        modifier.heightIn(min = 54.dp).clip(RoundedCornerShape(16.dp))
            .selectable(selected, role = Role.RadioButton, onClick = onClick)
            .padding(4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            Modifier.size(34.dp).background(palette.accent, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (selected) Icon(Icons.Rounded.Check, null, Modifier.size(20.dp), tint = palette.onAccent)
        }
        Text(accentLabel(option), style = FabrikTextStyles.BodyStrong, color = colors.textFg)
    }
}

private fun FabrikThemeMode.label(): String = when (this) {
    FabrikThemeMode.SYSTEM -> "System"
    FabrikThemeMode.LIGHT -> "Light"
    FabrikThemeMode.DARK -> "Dark"
}

private fun FabrikThemeMode.icon(): ImageVector = when (this) {
    FabrikThemeMode.SYSTEM -> Icons.Rounded.BrightnessAuto
    FabrikThemeMode.LIGHT -> Icons.Rounded.LightMode
    FabrikThemeMode.DARK -> Icons.Rounded.DarkMode
}

private fun accentLabel(accent: FabrikAccent): String =
    accent.name.lowercase().replaceFirstChar { char -> char.uppercase() }
