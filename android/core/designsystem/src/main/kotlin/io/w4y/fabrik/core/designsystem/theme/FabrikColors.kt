package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/** Semantic status tones; each resolves to a foreground, tinted background and border. */
enum class StatusTone {
    NEUTRAL,
    INFO,
    SUCCESS,
    WARNING,
    DANGER,
    PURPLE,
}

/** Immutable foreground/background/border triple for a [StatusTone]. */
@Immutable
data class StatusColors(
    val fg: Color,
    val bg: Color,
    val border: Color,
)

/**
 * Fabrik color palette resolved from the desktop OKLCH design tokens.
 * All values are crisp Android sRGB [Color]s for the active theme and accent preset.
 */
@Immutable
data class FabrikColors(
    val isDark: Boolean,
    val bgBase: Color,
    val bgSunken: Color,
    val bgSurface: Color,
    val bgCard: Color,
    val bgElevated: Color,
    val bgOverlay: Color,
    val textFg: Color,
    val textMuted: Color,
    val textPlaceholder: Color,
    val borderLine: Color,
    val borderLineSubtle: Color,
    val accent: Color,
    val accentText: Color,
    val accentSubtle: Color,
    val accentBorder: Color,
    val btnPrimary: Color,
    val btnPrimaryFg: Color,
    val onAccent: Color,
    val neutralStatus: StatusColors,
    val infoStatus: StatusColors,
    val successStatus: StatusColors,
    val warningStatus: StatusColors,
    val dangerStatus: StatusColors,
    val purpleStatus: StatusColors,
)

/** Returns the resolved status colors for [tone]. */
fun FabrikColors.status(tone: StatusTone): StatusColors = when (tone) {
    StatusTone.NEUTRAL -> neutralStatus
    StatusTone.INFO -> infoStatus
    StatusTone.SUCCESS -> successStatus
    StatusTone.WARNING -> warningStatus
    StatusTone.DANGER -> dangerStatus
    StatusTone.PURPLE -> purpleStatus
}

/** Composition local carrying the active [FabrikColors]. */
val LocalFabrikColors = staticCompositionLocalOf { fabrikLightColors() }

/** Builds the light Fabrik color palette for [accent]. */
fun fabrikLightColors(accent: FabrikAccent = FabrikAccent.COBALT): FabrikColors {
    val palette = lightAccentPalette(accent)
    val textFg = Oklch.color(0.235, 0.025, 264.0)
    val textMuted = Oklch.color(0.445, 0.025, 264.0)
    val success = Oklch.color(0.41, 0.11, 149.2)
    val warning = Oklch.color(0.43, 0.11, 70.1)
    val danger = Oklch.color(0.465, 0.175, 29.5)
    val purple = Oklch.color(0.44, 0.15, 292.7)
    val info = Oklch.color(0.405, 0.075, 205.0)

    return FabrikColors(
        isDark = false,
        bgBase = Oklch.color(0.978, 0.005, 86.0),
        bgSunken = Oklch.color(0.941, 0.007, 85.0),
        bgSurface = Oklch.color(0.991, 0.002, 86.0),
        bgCard = Oklch.color(1.0, 0.0, 0.0),
        bgElevated = Oklch.color(1.0, 0.0, 0.0),
        bgOverlay = Oklch.color(0.0, 0.0, 0.0, 0.5f),
        textFg = textFg,
        textMuted = textMuted,
        textPlaceholder = Oklch.color(0.49, 0.016, 286.2),
        borderLine = Oklch.color(0.0, 0.0, 0.0, 0.16f),
        borderLineSubtle = Oklch.color(0.0, 0.0, 0.0, 0.08f),
        accent = palette.accent,
        accentText = palette.accentText,
        accentSubtle = palette.accentSubtle,
        accentBorder = palette.accentBorder,
        btnPrimary = palette.btnPrimary,
        btnPrimaryFg = palette.btnPrimaryFg,
        onAccent = palette.onAccent,
        neutralStatus = neutralStatus(textFg, textMuted, bgAlpha = 0.06f, borderAlpha = 0.14f),
        infoStatus = statusPair(info, info.copy(alpha = 0.14f)),
        successStatus = statusPair(success, Oklch.color(0.92, 0.045, 149.2)),
        warningStatus = statusPair(warning, Oklch.color(0.96, 0.04, 70.1)),
        dangerStatus = statusPair(danger, Oklch.color(0.95, 0.04, 29.5)),
        purpleStatus = statusPair(purple, Oklch.color(0.883, 0.061, 292.7)),
    )
}

/** Builds the dark Fabrik color palette for [accent]. */
fun fabrikDarkColors(accent: FabrikAccent = FabrikAccent.COBALT): FabrikColors {
    val palette = darkAccentPalette(accent)
    val textFg = Oklch.color(0.971, 0.003, 286.4)
    val textMuted = Oklch.color(0.79, 0.013, 283.3)
    val success = Oklch.color(0.815, 0.135, 149.2)
    val warning = Oklch.color(0.792, 0.174, 70.1)
    val danger = Oklch.color(0.805, 0.115, 22.2)
    val purple = Oklch.color(0.825, 0.12, 312.4)
    val info = Oklch.color(0.835, 0.09, 195.0)

    return FabrikColors(
        isDark = true,
        bgBase = Oklch.color(0.179, 0.023, 264.0),
        bgSunken = Oklch.color(0.147, 0.018, 264.0),
        bgSurface = Oklch.color(0.215, 0.024, 264.0),
        bgCard = Oklch.color(0.252, 0.026, 264.0),
        bgElevated = Oklch.color(0.305, 0.021, 270.0),
        bgOverlay = Oklch.color(0.0, 0.0, 0.0, 0.65f),
        textFg = textFg,
        textMuted = textMuted,
        textPlaceholder = Oklch.color(0.705, 0.018, 280.6),
        borderLine = Oklch.color(1.0, 0.0, 0.0, 0.16f),
        borderLineSubtle = Oklch.color(1.0, 0.0, 0.0, 0.08f),
        accent = palette.accent,
        accentText = palette.accentText,
        accentSubtle = palette.accentSubtle,
        accentBorder = palette.accentBorder,
        btnPrimary = palette.btnPrimary,
        btnPrimaryFg = palette.btnPrimaryFg,
        onAccent = palette.onAccent,
        neutralStatus = neutralStatus(textFg, textMuted, bgAlpha = 0.07f, borderAlpha = 0.14f),
        infoStatus = statusPair(info, info.copy(alpha = 0.18f)),
        successStatus = statusPair(success, Oklch.color(0.35, 0.09, 149.2, 0.35f)),
        warningStatus = statusPair(warning, Oklch.color(0.38, 0.09, 70.1, 0.35f)),
        dangerStatus = statusPair(danger, Oklch.color(0.38, 0.10, 22.2, 0.35f)),
        purpleStatus = statusPair(purple, Oklch.color(0.33, 0.075, 312.4)),
    )
}

internal fun FabrikColors.toMaterialColorScheme(): ColorScheme {
    val base = if (isDark) darkColorScheme() else lightColorScheme()
    val onErrorColor = if (isDark) Color.Black else Color.White
    return base.copy(
        primary = accent,
        onPrimary = onAccent,
        primaryContainer = accentSubtle,
        onPrimaryContainer = accentText,
        inversePrimary = accentSubtle,
        secondary = accent,
        onSecondary = onAccent,
        secondaryContainer = accentSubtle,
        onSecondaryContainer = accentText,
        tertiary = infoStatus.fg,
        onTertiary = onErrorColor,
        tertiaryContainer = infoStatus.bg,
        onTertiaryContainer = infoStatus.fg,
        background = bgBase,
        onBackground = textFg,
        surface = bgSurface,
        onSurface = textFg,
        surfaceVariant = bgSunken,
        onSurfaceVariant = textMuted,
        surfaceTint = accent,
        inverseSurface = textFg,
        inverseOnSurface = bgSurface,
        error = dangerStatus.fg,
        onError = onErrorColor,
        errorContainer = dangerStatus.bg,
        onErrorContainer = dangerStatus.fg,
        outline = borderLine,
        outlineVariant = borderLineSubtle,
        scrim = bgOverlay,
        surfaceBright = bgElevated,
        surfaceDim = bgSunken,
        surfaceContainer = bgCard,
        surfaceContainerHigh = bgElevated,
        surfaceContainerHighest = bgElevated,
        surfaceContainerLow = bgSurface,
        surfaceContainerLowest = bgSunken,
    )
}

private data class AccentPalette(
    val accent: Color,
    val accentText: Color,
    val accentSubtle: Color,
    val accentBorder: Color,
    val btnPrimary: Color,
    val btnPrimaryFg: Color,
    val onAccent: Color,
)

private fun statusPair(fg: Color, bg: Color, borderAlpha: Float = 0.35f): StatusColors =
    StatusColors(fg = fg, bg = bg, border = fg.copy(alpha = borderAlpha))

private fun neutralStatus(
    textFg: Color,
    textMuted: Color,
    bgAlpha: Float,
    borderAlpha: Float,
): StatusColors = StatusColors(
    fg = textMuted,
    bg = textFg.copy(alpha = bgAlpha),
    border = textFg.copy(alpha = borderAlpha),
)

private fun lightAccentPalette(accent: FabrikAccent): AccentPalette {
    val hue = accent.lightHue
    val graphite = accent == FabrikAccent.GRAPHITE
    val chroma = if (graphite) 0.0 else 0.145
    val primary = Oklch.color(if (graphite) 0.34 else 0.485, chroma, hue)
    return AccentPalette(
        accent = primary,
        accentText = Oklch.color(0.37, chroma * 0.75, hue),
        accentSubtle = Oklch.color(0.935, chroma * 0.24, hue),
        accentBorder = Oklch.color(0.65, chroma * 0.75, hue),
        btnPrimary = primary,
        btnPrimaryFg = Color.White,
        onAccent = Color.White,
    )
}

private fun darkAccentPalette(accent: FabrikAccent): AccentPalette {
    val hue = accent.darkHue
    val chroma = if (accent == FabrikAccent.GRAPHITE) 0.0 else 0.108
    val primary = Oklch.color(0.805, chroma, hue)
    val ink = Oklch.color(0.185, chroma * 0.3, hue)
    return AccentPalette(
        accent = primary,
        accentText = Oklch.color(0.91, chroma * 0.45, hue),
        accentSubtle = Oklch.color(0.355, chroma * 0.55, hue),
        accentBorder = Oklch.color(0.635, chroma, hue),
        btnPrimary = primary,
        btnPrimaryFg = ink,
        onAccent = ink,
    )
}
