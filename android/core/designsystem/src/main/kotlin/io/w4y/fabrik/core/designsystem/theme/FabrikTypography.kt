package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import io.w4y.fabrik.core.designsystem.R
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp

/**
 * Semantic text styles for Fabrik Android.
 * Weights stop at SemiBold (600); the design system never uses 700 bold.
 */
object FabrikTextStyles {
    private val Sans = FontFamily(
        Font(R.font.plex_sans_400, FontWeight.Normal),
        Font(R.font.plex_sans_500, FontWeight.Medium),
        Font(R.font.plex_sans_600, FontWeight.SemiBold),
    )
    private val Mono = FontFamily.Monospace

    val Display = TextStyle(
        fontFamily = FontFamily(Font(R.font.plex_serif_500, FontWeight.Medium)),
        fontWeight = FontWeight.Medium,
        fontSize = 38.sp,
        lineHeight = 45.sp,
        letterSpacing = (-0.035).em,
    )

    val Eyebrow = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 11.sp,
        lineHeight = 16.sp,
        letterSpacing = 0.13.em,
    )

    val Body = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 16.sp,
        lineHeight = 24.sp,
    )

    val BodyStrong = Body.copy(fontWeight = FontWeight.Medium)

    val Composer = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 17.sp,
        lineHeight = 25.sp,
    )

    val Meta = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 13.sp,
        lineHeight = 19.sp,
    )

    val Label = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 13.sp,
        lineHeight = 18.sp,
        letterSpacing = 0.2.sp,
    )

    val Pill = Label.copy(
        fontSize = 12.sp,
        lineHeight = 16.sp,
        letterSpacing = 0.15.sp,
    )

    val Title = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 17.sp,
        lineHeight = 23.sp,
        letterSpacing = (-0.015).em,
    )

    val Heading = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 22.sp,
        lineHeight = 28.sp,
        letterSpacing = (-0.015).em,
    )

    val Code = TextStyle(
        fontFamily = Mono,
        fontWeight = FontWeight.Normal,
        fontSize = 14.sp,
        lineHeight = 21.sp,
    )

    /** Tabular monospace for SAS codes, counts and timestamps. */
    val CodeTabular = Code.copy(fontFeatureSettings = "tnum")

    val InlineCode = Code.copy(fontSize = 15.sp)

    val Button = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 15.sp,
        lineHeight = 21.sp,
    )
}

/** Material 3 typography wired to the Fabrik scale. */
val FabrikTypography: Typography = Typography(
    displayLarge = FabrikTextStyles.Display,
    displayMedium = FabrikTextStyles.Display.copy(fontSize = 32.sp, lineHeight = 40.sp),
    displaySmall = FabrikTextStyles.Display.copy(fontSize = 28.sp, lineHeight = 36.sp),
    headlineLarge = FabrikTextStyles.Heading.copy(fontSize = 25.sp, lineHeight = 32.sp),
    headlineMedium = FabrikTextStyles.Heading,
    headlineSmall = FabrikTextStyles.Heading.copy(
        fontSize = 20.sp,
        lineHeight = 26.sp,
        letterSpacing = (-0.1).sp,
    ),
    titleLarge = FabrikTextStyles.Title.copy(fontSize = 19.sp, lineHeight = 25.sp),
    titleMedium = FabrikTextStyles.Title,
    titleSmall = FabrikTextStyles.Title.copy(fontSize = 15.sp, lineHeight = 21.sp),
    bodyLarge = FabrikTextStyles.Composer,
    bodyMedium = FabrikTextStyles.Body,
    bodySmall = FabrikTextStyles.Meta,
    labelLarge = FabrikTextStyles.Button,
    labelMedium = FabrikTextStyles.Label,
    labelSmall = FabrikTextStyles.Pill,
)
