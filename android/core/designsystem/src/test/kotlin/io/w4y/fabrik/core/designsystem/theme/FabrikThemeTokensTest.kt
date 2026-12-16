package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.luminance
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class FabrikThemeTokensTest {
    private val accents = FabrikAccent.entries

    @Test
    fun lightAndDarkSurfacesSeparateInLuminance() {
        val light = fabrikLightColors(FabrikAccent.COBALT)
        val dark = fabrikDarkColors(FabrikAccent.COBALT)

        assertTrue(light.bgBase.luminance() > dark.bgBase.luminance() + 0.5f)
        assertTrue(light.bgSunken.luminance() > dark.bgSunken.luminance())
        assertTrue(light.bgSurface.luminance() > dark.bgSurface.luminance())
        assertTrue(light.bgCard.luminance() > dark.bgCard.luminance())
        assertTrue(light.bgElevated.luminance() > dark.bgElevated.luminance())

        assertTrue(light.textFg.luminance() < 0.2f)
        assertTrue(dark.textFg.luminance() > 0.7f)
        assertTrue(light.textMuted.luminance() < light.bgSurface.luminance())
        assertTrue(dark.textMuted.luminance() > dark.bgSurface.luminance())
        assertTrue(light.textPlaceholder.luminance() < light.bgSurface.luminance())
        assertTrue(dark.textPlaceholder.luminance() > dark.bgSurface.luminance())
        assertTrue(light.borderLine.alpha > light.borderLineSubtle.alpha)
        assertTrue(dark.borderLine.alpha > dark.borderLineSubtle.alpha)
    }

    @Test
    fun bodyTextMeetsReadableContrastInBothThemes() {
        val light = fabrikLightColors(FabrikAccent.COBALT)
        val dark = fabrikDarkColors(FabrikAccent.COBALT)

        assertTrue(contrastRatio(light.textFg, light.bgSurface) >= 7f)
        assertTrue(contrastRatio(dark.textFg, dark.bgSurface) >= 7f)
        assertTrue(contrastRatio(light.textFg, light.bgBase) >= 7f)
        assertTrue(contrastRatio(dark.textFg, dark.bgBase) >= 7f)
    }

    @Test
    fun everyAccentResolvesDistinctPaletteInLightAndDark() {
        val lightAccents = accents.map { fabrikLightColors(it).accent }
        val darkAccents = accents.map { fabrikDarkColors(it).accent }

        assertEquals(accents.size, lightAccents.distinct().size)
        assertEquals(accents.size, darkAccents.distinct().size)

        for (accent in accents) {
            val light = fabrikLightColors(accent)
            val dark = fabrikDarkColors(accent)
            assertNotEquals(light.accent, dark.accent)
            assertNotEquals(light.btnPrimary, dark.btnPrimary)
            assertNotEquals(light.accentText, light.accent)
            assertNotEquals(dark.accentText, dark.accent)
            assertNotEquals(light.accentSubtle, light.accent)
            assertNotEquals(dark.accentSubtle, dark.accent)
            assertNotEquals(light.btnPrimaryFg, light.btnPrimary)
            assertNotEquals(dark.btnPrimaryFg, dark.btnPrimary)
            assertEquals(1f, light.accent.alpha)
            assertEquals(1f, dark.accent.alpha)
            assertTrue(contrastRatio(light.accentText, light.bgSurface) >= 4.5f)
            assertTrue(contrastRatio(dark.accentText, dark.bgSurface) >= 4.5f)
        }
    }

    @Test
    fun accentPresetsStayInExpectedColorFamilies() {
        val cobaltLight = fabrikLightColors(FabrikAccent.COBALT).accent
        val cobaltDark = fabrikDarkColors(FabrikAccent.COBALT).accent
        val emerald = fabrikLightColors(FabrikAccent.EMERALD).accent
        val rose = fabrikLightColors(FabrikAccent.ROSE).accent

        assertTrue(cobaltLight.blue > cobaltLight.red)
        assertTrue(cobaltDark.blue > cobaltDark.red)
        assertTrue(emerald.green > emerald.red && emerald.green > emerald.blue)
        assertTrue(rose.red > rose.blue)

        val amberDark = fabrikDarkColors(FabrikAccent.AMBER)
        assertTrue(amberDark.btnPrimary.luminance() > 0.4f)
        assertTrue(amberDark.btnPrimaryFg.luminance() < 0.1f)
    }

    @Test
    fun graphiteAccentIsAchromatic() {
        val light = fabrikLightColors(FabrikAccent.GRAPHITE)
        val dark = fabrikDarkColors(FabrikAccent.GRAPHITE)

        assertAchromatic(light.accent)
        assertAchromatic(light.btnPrimary)
        assertAchromatic(dark.accent)
        assertAchromatic(dark.btnPrimary)
        assertTrue(light.accent.luminance() < dark.accent.luminance())
    }

    @Test
    fun everyStatusToneHasDistinctResolvedColorsInBothThemes() {
        val light = fabrikLightColors(FabrikAccent.COBALT)
        val dark = fabrikDarkColors(FabrikAccent.COBALT)
        val tones = StatusTone.entries

        assertEquals(tones.size, tones.map { light.status(it).fg }.distinct().size)
        assertEquals(tones.size, tones.map { dark.status(it).fg }.distinct().size)

        for (tone in tones) {
            val lightTone = light.status(tone)
            val darkTone = dark.status(tone)
            assertNotEquals(lightTone.fg, lightTone.bg)
            assertNotEquals(darkTone.fg, darkTone.bg)
            assertTrue(lightTone.border.alpha > 0f)
            assertTrue(darkTone.border.alpha > 0f)
            assertNotEquals(lightTone, darkTone)
        }
        assertTrue(contrastRatio(light.successStatus.fg, light.bgSurface) >= 2f)
        assertTrue(contrastRatio(dark.infoStatus.fg, dark.bgSurface) >= 4f)
    }

    @Test
    fun materialColorSchemeMirrorsFabrikTokens() {
        val light = fabrikLightColors(FabrikAccent.EMERALD)
        val lightScheme = light.toMaterialColorScheme()
        assertEquals(light.accent, lightScheme.primary)
        assertEquals(light.onAccent, lightScheme.onPrimary)
        assertEquals(light.bgBase, lightScheme.background)
        assertEquals(light.bgSurface, lightScheme.surface)
        assertEquals(light.textFg, lightScheme.onSurface)
        assertEquals(light.bgCard, lightScheme.surfaceContainer)
        assertEquals(light.borderLine, lightScheme.outline)
        assertEquals(light.dangerStatus.fg, lightScheme.error)

        val dark = fabrikDarkColors(FabrikAccent.ROSE)
        val darkScheme = dark.toMaterialColorScheme()
        assertEquals(dark.accent, darkScheme.primary)
        assertEquals(dark.bgBase, darkScheme.background)
        assertEquals(dark.bgSurface, darkScheme.surface)
        assertEquals(dark.textFg, darkScheme.onSurface)
        assertEquals(dark.borderLine, darkScheme.outline)
    }

    @Test
    fun themeModesAndAccentsExposeExpectedEntries() {
        assertEquals(
            listOf("SYSTEM", "LIGHT", "DARK"),
            FabrikThemeMode.entries.map { it.name },
        )
        assertEquals(
            listOf("COBALT", "INDIGO", "EMERALD", "AMBER", "ROSE", "GRAPHITE"),
            accents.map { it.name },
        )
    }

    @Test
    fun typographyScaleMatchesMobileLegibilityTokens() {
        assertEquals(16f, FabrikTextStyles.Body.fontSize.value, 0.001f)
        assertEquals(17f, FabrikTextStyles.Composer.fontSize.value, 0.001f)
        assertEquals(13f, FabrikTextStyles.Meta.fontSize.value, 0.001f)
        assertEquals(13f, FabrikTextStyles.Label.fontSize.value, 0.001f)
        assertEquals(14f, FabrikTextStyles.Code.fontSize.value, 0.001f)
        assertEquals(17f, FabrikTextStyles.Title.fontSize.value, 0.001f)
        assertEquals(22f, FabrikTextStyles.Heading.fontSize.value, 0.001f)

        val styles = listOf(
            FabrikTextStyles.Body,
            FabrikTextStyles.BodyStrong,
            FabrikTextStyles.Composer,
            FabrikTextStyles.Meta,
            FabrikTextStyles.Label,
            FabrikTextStyles.Title,
            FabrikTextStyles.Heading,
            FabrikTextStyles.Code,
            FabrikTypography.bodyMedium,
            FabrikTypography.titleMedium,
            FabrikTypography.headlineMedium,
        )
        for (textStyle in styles) {
            val weight = textStyle.fontWeight?.weight ?: 400
            assertTrue(weight < 700, "Fabrik typography must not use 700 bold weights")
        }
    }

    @Test
    fun controlsAndStatusLabelsMeetTextContrastAcrossPresets() {
        val palettes = accents.flatMap { listOf(fabrikLightColors(it), fabrikDarkColors(it)) }
        for (colors in palettes) {
            val surfaces = listOf(colors.bgBase, colors.bgSunken, colors.bgSurface, colors.bgCard, colors.bgElevated)
            assertReadable(colors.btnPrimaryFg, colors.btnPrimary)
            assertReadable(colors.onAccent, colors.accent)
            assertReadable(colors.accentText, colors.accentSubtle)
            for (surface in surfaces) {
                assertReadable(colors.textMuted, surface)
                assertReadable(colors.textPlaceholder, surface)
                assertReadable(colors.accent, surface)
                for (tone in StatusTone.entries) {
                    val status = colors.status(tone)
                    assertReadable(status.fg, status.bg.compositeOver(surface))
                }
            }
        }
    }

    private fun assertReadable(fg: Color, bg: Color) {
        val ratio = contrastRatio(fg, bg)
        assertTrue(ratio >= 4.5f, "$fg on $bg has contrast $ratio")
    }

    private fun assertAchromatic(color: Color) {
        assertTrue(abs(color.red - color.green) < 0.01f, "expected neutral channels, got $color")
        assertTrue(abs(color.green - color.blue) < 0.01f, "expected neutral channels, got $color")
    }

    private fun contrastRatio(foreground: Color, background: Color): Float {
        val first = foreground.luminance() + 0.05f
        val second = background.luminance() + 0.05f
        return if (first > second) first / second else second / first
    }
}
