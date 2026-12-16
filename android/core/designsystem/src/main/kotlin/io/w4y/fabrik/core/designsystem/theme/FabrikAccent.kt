package io.w4y.fabrik.core.designsystem.theme

/**
 * Accent presets from the Fabrik appearance settings.
 * Hues follow the desktop CSS; light and dark fallbacks differ slightly for cobalt.
 */
enum class FabrikAccent(
    internal val lightHue: Double,
    internal val darkHue: Double,
) {
    COBALT(257.7, 255.5),
    INDIGO(282.0, 282.0),
    EMERALD(156.0, 156.0),
    AMBER(68.0, 68.0),
    ROSE(12.0, 12.0),
    GRAPHITE(0.0, 0.0),
}
