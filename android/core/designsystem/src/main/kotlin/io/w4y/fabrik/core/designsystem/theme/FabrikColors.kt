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
    val textFg = Oklch.color(0.232, 0.004, 286.1)
    val textMuted = Oklch.color(0.515, 0.009, 286.1)
    val success = Oklch.color(0.627, 0.194, 149.2)
    val warning = Oklch.color(0.769, 0.188, 70.1)
    val danger = Oklch.color(0.627, 0.258, 29.5)
    val purple = Oklch.color(0.625, 0.219, 292.7)
    val info = Oklch.color(0.48, 0.12, 205.0)

    return FabrikColors(
        isDark = false,
        bgBase = Oklch.color(0.922, 0.007, 270.0),
        bgSunken = Oklch.color(0.948, 0.005, 270.0),
        bgSurface = Oklch.color(0.988, 0.002, 270.0),
        bgCard = Oklch.color(0.996, 0.0, 0.0),
        bgElevated = Oklch.color(0.99, 0.0, 0.0),
        bgOverlay = Oklch.color(0.0, 0.0, 0.0, 0.5f),
        textFg = textFg,
        textMuted = textMuted,
        textPlaceholder = Oklch.color(0.661, 0.006, 286.2),
        borderLine = Oklch.color(0.0, 0.0, 0.0, 0.11f),
        borderLineSubtle = Oklch.color(0.0, 0.0, 0.0, 0.055f),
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
    val textMuted = Oklch.color(0.759, 0.013, 283.3)
    val success = Oklch.color(0.765, 0.177, 149.2)
    val warning = Oklch.color(0.792, 0.174, 70.1)
    val danger = Oklch.color(0.704, 0.191, 22.2)
    val purple = Oklch.color(0.787, 0.152, 312.4)
    val info = Oklch.color(0.78, 0.11, 195.0)

    return FabrikColors(
        isDark = true,
        bgBase = Oklch.color(0.188, 0.006, 275.0),
        bgSunken = Oklch.color(0.212, 0.006, 275.0),
        bgSurface = Oklch.color(0.244, 0.006, 275.0),
        bgCard = Oklch.color(0.285, 0.008, 272.0, 0.88f),
        bgElevated = Oklch.color(0.28, 0.01, 270.0),
        bgOverlay = Oklch.color(0.0, 0.0, 0.0, 0.65f),
        textFg = textFg,
        textMuted = textMuted,
        textPlaceholder = Oklch.color(0.607, 0.013, 280.6),
        borderLine = Oklch.color(1.0, 0.0, 0.0, 0.11f),
        borderLineSubtle = Oklch.color(1.0, 0.0, 0.0, 0.06f),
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
        purpleStatus = statusPair(purple, Oklch.color(0.47, 0.125, 312.4)),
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
        inversePrimary = accentText,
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
        surfaceBright = bgSurface,
        surfaceDim = bgBase,
        surfaceContainer = bgCard,
        surfaceContainerHigh = bgElevated,
        surfaceContainerHighest = bgElevated,
        surfaceContainerLow = bgSurface,
        surfaceContainerLowest = bgBase,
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
    if (accent == FabrikAccent.GRAPHITE) {
        return AccentPalette(
            accent = Oklch.color(0.32, 0.0, 0.0),
            accentText = Oklch.color(0.25, 0.0, 0.0),
            accentSubtle = Oklch.color(0.90, 0.0, 0.0),
            accentBorder = Oklch.color(0.62, 0.0, 0.0),
            btnPrimary = Oklch.color(0.30, 0.0, 0.0),
            btnPrimaryFg = Color.White,
            onAccent = Color.White,
        )
    }
    val hue = accent.lightHue
    val btnPrimary = if (accent == FabrikAccent.AMBER) {
        Oklch.color(0.54, 0.16, hue)
    } else {
        Oklch.color(0.55, 0.19, hue)
    }
    return AccentPalette(
        accent = Oklch.color(0.606, 0.185, hue),
        accentText = Oklch.color(0.349, 0.127, hue),
        accentSubtle = Oklch.color(0.879, 0.058, hue),
        accentBorder = Oklch.color(0.749, 0.129, hue),
        btnPrimary = btnPrimary,
        btnPrimaryFg = Color.White,
        onAccent = Color.White,
    )
}

private fun darkAccentPalette(accent: FabrikAccent): AccentPalette {
    if (accent == FabrikAccent.GRAPHITE) {
        return AccentPalette(
            accent = Oklch.color(0.82, 0.0, 0.0),
            accentText = Oklch.color(0.95, 0.0, 0.0),
            accentSubtle = Oklch.color(0.40, 0.0, 0.0),
            accentBorder = Oklch.color(0.66, 0.0, 0.0),
            btnPrimary = Oklch.color(0.86, 0.0, 0.0),
            btnPrimaryFg = Color.Black,
            onAccent = Color.Black,
        )
    }
    val accentHue = accent.darkHue
    val buttonHue = if (accent == FabrikAccent.COBALT) 257.7 else accentHue
    val btnPrimary = when (accent) {
        FabrikAccent.AMBER -> Oklch.color(0.76, 0.15, 68.0)
        else -> Oklch.color(0.57, 0.185, buttonHue)
    }
    val btnPrimaryFg = if (accent == FabrikAccent.AMBER) Color.Black else Color.White
    return AccentPalette(
        accent = Oklch.color(0.772, 0.117, accentHue),
        accentText = Oklch.color(0.927, 0.034, accentHue),
        accentSubtle = Oklch.color(0.457, 0.113, accentHue),
        accentBorder = Oklch.color(0.636, 0.155, accentHue),
        btnPrimary = btnPrimary,
        btnPrimaryFg = btnPrimaryFg,
        onAccent = Color.Black,
    )
}
