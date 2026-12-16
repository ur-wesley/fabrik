package io.w4y.fabrik.core.designsystem.components

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.HazeStyle
import dev.chrisbanes.haze.HazeTint
import dev.chrisbanes.haze.hazeEffect
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Pure style tokens for Fabrik's liquid-glass overlay surfaces. */
object FabrikGlassStyle {
    const val DIALOG_CORNER_DP = 22
    const val SHEET_CORNER_DP = 24
    const val MENU_CORNER_DP = 16
    const val HAIRLINE_DP = 1
    const val BLUR_RADIUS_DP = 26
    const val NOISE_FACTOR = 0.04f

    const val LIGHT_TINT_ALPHA = 0.62f
    const val LIGHT_FALLBACK_ALPHA = 0.95f
    const val DARK_TINT_ALPHA = 0.58f
    const val DARK_FALLBACK_ALPHA = 0.94f

    const val LIGHT_RIM_TOP_ALPHA = 0.75f
    const val DARK_RIM_TOP_ALPHA = 0.22f
    const val DARK_RIM_BOTTOM_ALPHA = 0.07f

    const val DIALOG_SCRIM_ALPHA = 0.30f
    const val SHEET_SCRIM_ALPHA = 0.28f

    const val MENU_MARGIN_DP = 12
    const val MENU_GAP_DP = 4
    const val MENU_MIN_WIDTH_DP = 200
    const val MENU_MAX_WIDTH_DP = 280

    const val SHEET_MAX_HEIGHT_FRACTION = 0.82f
    const val SHEET_DISMISS_DRAG_DP = 96

    /** Cool-white tint base for light glass. */
    val LIGHT_TINT_BASE: Color = Color(0xFFFDFDFF)

    /** Cool-charcoal tint base for dark glass. */
    val DARK_TINT_BASE: Color = Color(0xFF1D1F26)

    /** Translucent glass tint drawn over the blurred backdrop. */
    fun surfaceTint(isDark: Boolean): Color =
        if (isDark) {
            DARK_TINT_BASE.copy(alpha = DARK_TINT_ALPHA)
        } else {
            LIGHT_TINT_BASE.copy(alpha = LIGHT_TINT_ALPHA)
        }

    /** Higher-opacity tint used when no backdrop blur is available. */
    fun fallbackSurface(isDark: Boolean): Color =
        if (isDark) {
            DARK_TINT_BASE.copy(alpha = DARK_FALLBACK_ALPHA)
        } else {
            LIGHT_TINT_BASE.copy(alpha = LIGHT_FALLBACK_ALPHA)
        }

    /** Vertical specular rim: bright top highlight fading to a hairline bottom edge. */
    fun rimColors(isDark: Boolean, borderLine: Color): List<Color> =
        if (isDark) {
            listOf(
                Color.White.copy(alpha = DARK_RIM_TOP_ALPHA),
                Color.White.copy(alpha = DARK_RIM_BOTTOM_ALPHA),
            )
        } else {
            listOf(Color.White.copy(alpha = LIGHT_RIM_TOP_ALPHA), borderLine)
        }

    /**
     * Edge treatment for a glass surface. Floating dialog/sheet/menu surfaces draw the full
     * specular rim; edge-to-edge bars opt out so no rectangular border cuts across rounded
     * device corners and instead keep only their own bottom divider.
     */
    fun edgeTreatment(drawBorder: Boolean): FabrikGlassEdge =
        if (drawBorder) FabrikGlassEdge.SPECULAR_RIM else FabrikGlassEdge.CONTENT_ONLY
}

/** Which edge treatment a glass surface draws. */
enum class FabrikGlassEdge {
    SPECULAR_RIM,
    CONTENT_ONLY,
}

/**
 * Liquid-glass surface modifier: clips to [shape], applies Haze backdrop blur (when a [hazeState]
 * is available) with a translucent tint and fine noise, then draws the specular rim. Falls back to
 * an opaque wash when no haze source is present, e.g. isolated previews and tests.
 */
@Composable
fun Modifier.fabrikGlass(
    shape: Shape,
    blurRadius: Dp = FabrikGlassStyle.BLUR_RADIUS_DP.dp,
    hazeState: HazeState? = LocalFabrikHazeState.current,
    drawBorder: Boolean = true,
): Modifier {
    val colors = LocalFabrikColors.current
    val tint = remember(colors.isDark) { FabrikGlassStyle.surfaceTint(colors.isDark) }
    val fallback = remember(colors.isDark) { FabrikGlassStyle.fallbackSurface(colors.isDark) }
    val rim = remember(colors.isDark, colors.borderLine) {
        Brush.verticalGradient(FabrikGlassStyle.rimColors(colors.isDark, colors.borderLine))
    }
    val clipped = this.clip(shape)
    val glass = if (hazeState != null) {
        val style = HazeStyle(
            backgroundColor = Color.Unspecified,
            tints = listOf(HazeTint(tint)),
            blurRadius = blurRadius,
            noiseFactor = FabrikGlassStyle.NOISE_FACTOR,
            fallbackTint = HazeTint(fallback),
        )
        clipped.background(tint).hazeEffect(state = hazeState, style = style)
    } else {
        clipped.background(fallback)
    }
    return when (FabrikGlassStyle.edgeTreatment(drawBorder)) {
        FabrikGlassEdge.SPECULAR_RIM ->
            glass.border(width = FabrikGlassStyle.HAIRLINE_DP.dp, brush = rim, shape = shape)

        FabrikGlassEdge.CONTENT_ONLY -> glass
    }
}

/** Frosted glass dialog rendered in-window through [FabrikGlassOverlayHost]. */
@Composable
fun FabrikGlassDialog(
    onDismissRequest: () -> Unit,
    properties: DialogProperties = DialogProperties(),
    content: @Composable ColumnScope.() -> Unit,
) {
    val overlayState = LocalFabrikGlassOverlayState.current
    if (overlayState == null) {
        FabrikGlassDialogFallback(onDismissRequest, properties, content)
    } else {
        val entry = remember(overlayState) { overlayState.register(FabrikGlassOverlayKind.DIALOG) }
        DisposableEffect(entry) {
            onDispose { overlayState.remove(entry) }
        }
        val overlayContent: @Composable () -> Unit = {
            FabrikGlassDialogOverlay(
                entry = entry,
                isTop = overlayState.isTop(entry),
                content = content,
            )
        }
        SideEffect {
            overlayState.update(
                entry = entry,
                onDismissRequest = onDismissRequest,
                content = overlayContent,
                dismissOnBackPress = properties.dismissOnBackPress,
                dismissOnClickOutside = properties.dismissOnClickOutside,
            )
        }
    }
}

/** Frosted glass bottom sheet rendered in-window through [FabrikGlassOverlayHost]. */
@Composable
fun FabrikGlassBottomSheet(
    onDismissRequest: () -> Unit,
    content: @Composable ColumnScope.() -> Unit,
) {
    val overlayState = LocalFabrikGlassOverlayState.current
    if (overlayState == null) {
        FabrikGlassBottomSheetFallback(onDismissRequest, content)
    } else {
        val entry = remember(overlayState) { overlayState.register(FabrikGlassOverlayKind.SHEET) }
        DisposableEffect(entry) {
            onDispose { overlayState.remove(entry) }
        }
        val overlayContent: @Composable () -> Unit = {
            FabrikGlassSheetOverlay(
                entry = entry,
                isTop = overlayState.isTop(entry),
                content = content,
            )
        }
        SideEffect {
            overlayState.update(
                entry = entry,
                onDismissRequest = onDismissRequest,
                content = overlayContent,
            )
        }
    }
}

/**
 * Frosted glass dropdown menu anchored to the enclosing `Box` (the anchor button's Box).
 * The menu renders inside [FabrikGlassOverlayHost] next to the anchor, clamped to screen bounds.
 */
@Composable
fun BoxScope.FabrikGlassDropdownMenu(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    val overlayState = LocalFabrikGlassOverlayState.current
    if (overlayState == null) {
        FabrikGlassMenuFallback(expanded, onDismissRequest, modifier, content)
        return
    }
    if (!expanded) return
    var anchorRect by remember { mutableStateOf(Rect.Zero) }
    Box(
        modifier = modifier
            .matchParentSize()
            .onGloballyPositioned { anchorRect = it.boundsInRoot() },
    )
    val entry = remember(overlayState) { overlayState.register(FabrikGlassOverlayKind.MENU) }
    DisposableEffect(entry) {
        onDispose { overlayState.remove(entry) }
    }
    val anchor = anchorRect
    val overlayContent: @Composable () -> Unit = {
        FabrikGlassMenuOverlay(
            entry = entry,
            isTop = overlayState.isTop(entry),
            content = content,
        )
    }
    SideEffect {
        overlayState.update(
            entry = entry,
            onDismissRequest = onDismissRequest,
            content = overlayContent,
            anchorRect = anchor,
        )
    }
}

@Composable
private fun FabrikGlassDialogFallback(
    onDismissRequest: () -> Unit,
    properties: DialogProperties,
    content: @Composable ColumnScope.() -> Unit,
) {
    val shape = RoundedCornerShape(FabrikGlassStyle.DIALOG_CORNER_DP.dp)
    Dialog(onDismissRequest = onDismissRequest, properties = properties) {
        Box(modifier = Modifier.fillMaxWidth().fabrikGlass(shape)) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState())
                    .padding(20.dp),
                content = content,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun FabrikGlassBottomSheetFallback(
    onDismissRequest: () -> Unit,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(
        topStart = FabrikGlassStyle.SHEET_CORNER_DP.dp,
        topEnd = FabrikGlassStyle.SHEET_CORNER_DP.dp,
    )
    ModalBottomSheet(
        onDismissRequest = onDismissRequest,
        shape = shape,
        containerColor = FabrikGlassStyle.fallbackSurface(colors.isDark),
        contentColor = colors.textFg,
        tonalElevation = 0.dp,
        scrimColor = Color.Black.copy(alpha = FabrikGlassStyle.SHEET_SCRIM_ALPHA),
        dragHandle = { FabrikGlassSheetHandle(colors) },
    ) {
        content()
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun FabrikGlassMenuFallback(
    expanded: Boolean,
    onDismissRequest: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    DropdownMenu(
        expanded = expanded,
        onDismissRequest = onDismissRequest,
        modifier = modifier,
        shape = RoundedCornerShape(FabrikGlassStyle.MENU_CORNER_DP.dp),
        containerColor = FabrikGlassStyle.fallbackSurface(colors.isDark),
        tonalElevation = 0.dp,
        shadowElevation = 6.dp,
        border = BorderStroke(FabrikGlassStyle.HAIRLINE_DP.dp, colors.borderLine),
    ) {
        content()
    }
}

@Composable
internal fun FabrikGlassSheetHandle(
    colors: FabrikColors,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = 10.dp, bottom = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(width = 36.dp, height = 4.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(colors.textMuted.copy(alpha = 0.45f)),
        )
    }
}
