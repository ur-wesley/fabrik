package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp

/**
 * Semantic text styles for Fabrik Android.
 * Weights stop at SemiBold (600); the design system never uses 700 bold.
 */
object FabrikTextStyles {
    private val Sans = FontFamily.SansSerif
    private val Mono = FontFamily.Monospace

    val Body = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 14.5.sp,
        lineHeight = 21.sp,
    )

    val BodyStrong = Body.copy(fontWeight = FontWeight.Medium)

    val Composer = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 15.sp,
        lineHeight = 23.sp,
    )

    val Meta = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.Normal,
        fontSize = 12.sp,
        lineHeight = 16.sp,
    )

    val Label = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 12.sp,
        lineHeight = 16.sp,
        letterSpacing = 0.5.sp,
    )

    val Pill = Label.copy(
        fontSize = 11.sp,
        lineHeight = 14.sp,
        letterSpacing = 0.3.sp,
    )

    val Title = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 15.sp,
        lineHeight = 20.sp,
        letterSpacing = (-0.015).em,
    )

    val Heading = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 18.sp,
        lineHeight = 23.sp,
        letterSpacing = (-0.015).em,
    )

    val Code = TextStyle(
        fontFamily = Mono,
        fontWeight = FontWeight.Normal,
        fontSize = 12.5.sp,
        lineHeight = 18.sp,
    )

    /** Tabular monospace for SAS codes, counts and timestamps. */
    val CodeTabular = Code.copy(fontFeatureSettings = "tnum")

    val InlineCode = Code.copy(fontSize = 13.sp)

    val Button = TextStyle(
        fontFamily = Sans,
        fontWeight = FontWeight.SemiBold,
        fontSize = 13.5.sp,
        lineHeight = 18.sp,
    )
}

/** Material 3 typography wired to the Fabrik scale. */
val FabrikTypography: Typography = Typography(
    displayLarge = FabrikTextStyles.Heading.copy(fontSize = 28.sp, lineHeight = 34.sp),
    displayMedium = FabrikTextStyles.Heading.copy(fontSize = 24.sp, lineHeight = 30.sp),
    displaySmall = FabrikTextStyles.Heading.copy(fontSize = 21.sp, lineHeight = 27.sp),
    headlineLarge = FabrikTextStyles.Heading.copy(fontSize = 20.sp, lineHeight = 26.sp),
    headlineMedium = FabrikTextStyles.Heading,
    headlineSmall = FabrikTextStyles.Heading.copy(
        fontSize = 16.sp,
        lineHeight = 21.sp,
        letterSpacing = (-0.1).sp,
    ),
    titleLarge = FabrikTextStyles.Title.copy(fontSize = 17.sp, lineHeight = 22.sp),
    titleMedium = FabrikTextStyles.Title,
    titleSmall = FabrikTextStyles.Title.copy(fontSize = 14.sp, lineHeight = 19.sp),
    bodyLarge = FabrikTextStyles.Composer,
    bodyMedium = FabrikTextStyles.Body,
    bodySmall = FabrikTextStyles.Meta,
    labelLarge = FabrikTextStyles.Button,
    labelMedium = FabrikTextStyles.Label,
    labelSmall = FabrikTextStyles.Label.copy(fontSize = 11.sp, lineHeight = 14.sp),
)
