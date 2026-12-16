package io.w4y.fabrik.core.designsystem.components

import androidx.compose.ui.graphics.Color
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class FabrikGlassStyleTest {
    @Test
    fun lightGlassTintAndFallbackMatchSpec() {
        val tint = FabrikGlassStyle.surfaceTint(isDark = false)
        assertEquals(Color(0xFFFDFDFF).copy(alpha = 0.62f), tint)
        val fallback = FabrikGlassStyle.fallbackSurface(isDark = false)
        assertEquals(Color(0xFFFDFDFF).copy(alpha = 0.95f), fallback)
        assertTrue(FabrikGlassStyle.LIGHT_TINT_ALPHA < FabrikGlassStyle.LIGHT_FALLBACK_ALPHA)
    }

    @Test
    fun darkGlassTintUsesCoolCharcoal() {
        val tint = FabrikGlassStyle.surfaceTint(isDark = true)
        assertEquals(Color(0xFF1D1F26).copy(alpha = 0.58f), tint)
        val fallback = FabrikGlassStyle.fallbackSurface(isDark = true)
        assertEquals(Color(0xFF1D1F26).copy(alpha = 0.94f), fallback)
        assertTrue(FabrikGlassStyle.DARK_TINT_ALPHA < FabrikGlassStyle.DARK_FALLBACK_ALPHA)
    }

    @Test
    fun glassGeometryAndBlurTokensMatchSpec() {
        assertEquals(22, FabrikGlassStyle.DIALOG_CORNER_DP)
        assertEquals(24, FabrikGlassStyle.SHEET_CORNER_DP)
        assertEquals(16, FabrikGlassStyle.MENU_CORNER_DP)
        assertEquals(1, FabrikGlassStyle.HAIRLINE_DP)
        assertEquals(26, FabrikGlassStyle.BLUR_RADIUS_DP)
        assertEquals(0.04f, FabrikGlassStyle.NOISE_FACTOR)
        assertEquals(0.30f, FabrikGlassStyle.DIALOG_SCRIM_ALPHA)
        assertEquals(0.28f, FabrikGlassStyle.SHEET_SCRIM_ALPHA)
        assertEquals(12, FabrikGlassStyle.MENU_MARGIN_DP)
        assertEquals(4, FabrikGlassStyle.MENU_GAP_DP)
        assertEquals(200, FabrikGlassStyle.MENU_MIN_WIDTH_DP)
        assertEquals(280, FabrikGlassStyle.MENU_MAX_WIDTH_DP)
        assertEquals(0.82f, FabrikGlassStyle.SHEET_MAX_HEIGHT_FRACTION)
    }

    @Test
    fun edgeTreatmentKeepsRimForFloatingGlassAndSkipsItForEdgeToEdgeBars() {
        assertEquals(FabrikGlassEdge.SPECULAR_RIM, FabrikGlassStyle.edgeTreatment(drawBorder = true))
        assertEquals(FabrikGlassEdge.CONTENT_ONLY, FabrikGlassStyle.edgeTreatment(drawBorder = false))
    }

    @Test
    fun specularRimMatchesLightAndDarkTokens() {
        val border = Color.Black.copy(alpha = 0.11f)
        val light = FabrikGlassStyle.rimColors(isDark = false, borderLine = border)
        assertEquals(Color.White.copy(alpha = 0.75f), light.first())
        assertEquals(border, light.last())

        val dark = FabrikGlassStyle.rimColors(isDark = true, borderLine = border)
        assertEquals(Color.White.copy(alpha = 0.22f), dark.first())
        assertEquals(Color.White.copy(alpha = 0.07f), dark.last())
    }
}
