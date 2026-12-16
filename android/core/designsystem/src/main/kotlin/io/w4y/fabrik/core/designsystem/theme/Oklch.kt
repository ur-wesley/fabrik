package io.w4y.fabrik.core.designsystem.theme

import androidx.compose.ui.graphics.Color
import kotlin.math.cos
import kotlin.math.pow
import kotlin.math.sin

/**
 * Converts the OKLCH tokens from the Fabrik web design system into Android sRGB colors.
 * Out-of-gamut channels are clamped to the sRGB range, matching the browser's fallback.
 */
internal object Oklch {
    private const val LINEAR_SLOPE = 12.92
    private const val GAMMA = 1.0 / 2.4
    private const val GAMMA_SCALE = 1.055
    private const val GAMMA_OFFSET = 0.055
    private const val LINEAR_THRESHOLD = 0.0031308

    fun color(lightness: Double, chroma: Double, hue: Double, alpha: Float = 1f): Color {
        val hueRadians = Math.toRadians(hue)
        val a = chroma * cos(hueRadians)
        val b = chroma * sin(hueRadians)

        val lPrime = lightness + 0.3963377774 * a + 0.2158037573 * b
        val mPrime = lightness - 0.1055613458 * a - 0.0638541728 * b
        val sPrime = lightness - 0.0894841775 * a - 1.2914855480 * b

        val l = lPrime * lPrime * lPrime
        val m = mPrime * mPrime * mPrime
        val s = sPrime * sPrime * sPrime

        val red = linearToSrgb(4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s)
        val green = linearToSrgb(-1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s)
        val blue = linearToSrgb(-0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s)
        return Color(red.toFloat(), green.toFloat(), blue.toFloat(), alpha.coerceIn(0f, 1f))
    }

    private fun linearToSrgb(value: Double): Double {
        val clamped = value.coerceIn(0.0, 1.0)
        return if (clamped <= LINEAR_THRESHOLD) {
            LINEAR_SLOPE * clamped
        } else {
            GAMMA_SCALE * clamped.pow(GAMMA) - GAMMA_OFFSET
        }
    }
}
