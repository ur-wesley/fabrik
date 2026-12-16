package io.w4y.fabrik.core.designsystem.components

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.toSize
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.hazeSource
import dev.chrisbanes.haze.rememberHazeState
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import kotlin.math.roundToInt

/** Kind of in-window glass overlay rendered by [FabrikGlassOverlayHost]. */
enum class FabrikGlassOverlayKind {
    DIALOG,
    SHEET,
    MENU,
}

/** One live overlay entry in the [FabrikGlassOverlayState] LIFO stack. */
@Stable
class FabrikGlassOverlayEntry internal constructor(
    val id: Long,
    val kind: FabrikGlassOverlayKind,
) {
    var onDismissRequest: () -> Unit by mutableStateOf({})
    var anchorRect: Rect by mutableStateOf(Rect.Zero)
    var dismissOnBackPress: Boolean by mutableStateOf(true)
    var dismissOnClickOutside: Boolean by mutableStateOf(true)
    var content: @Composable () -> Unit by mutableStateOf<@Composable () -> Unit>({})
}

/**
 * LIFO stack of glass overlays rendered by [FabrikGlassOverlayHost] above the haze source.
 * Kept as a plain state holder so ordering, updates and dismissal are unit-testable.
 */
@Stable
class FabrikGlassOverlayState {
    private val _entries = mutableStateListOf<FabrikGlassOverlayEntry>()
    private var nextId = 1L

    /** Active overlays in draw order; the last entry is the topmost one. */
    val entries: List<FabrikGlassOverlayEntry> get() = _entries

    /** Registers a new overlay on top of the stack. */
    fun register(kind: FabrikGlassOverlayKind): FabrikGlassOverlayEntry =
        FabrikGlassOverlayEntry(nextId++, kind).also { _entries.add(it) }

    /** Refreshes the live entry data; ignored once the entry has been removed. */
    fun update(
        entry: FabrikGlassOverlayEntry,
        onDismissRequest: () -> Unit,
        content: @Composable () -> Unit,
        anchorRect: Rect = Rect.Zero,
        dismissOnBackPress: Boolean = true,
        dismissOnClickOutside: Boolean = true,
    ) {
        if (_entries.none { it === entry }) return
        entry.onDismissRequest = onDismissRequest
        entry.content = content
        entry.anchorRect = anchorRect
        entry.dismissOnBackPress = dismissOnBackPress
        entry.dismissOnClickOutside = dismissOnClickOutside
    }

    /** Removes [entry] from the stack; returns true when it was present. */
    fun remove(entry: FabrikGlassOverlayEntry): Boolean = _entries.remove(entry)

    /** Topmost entry, if any. */
    fun top(): FabrikGlassOverlayEntry? = _entries.lastOrNull()

    /** True when [entry] is the topmost overlay and owns back / scrim input. */
    fun isTop(entry: FabrikGlassOverlayEntry): Boolean = _entries.lastOrNull() === entry

    /** Invokes the topmost entry's dismiss callback; returns false when the stack is empty. */
    fun dismissTop(): Boolean {
        val entry = _entries.lastOrNull() ?: return false
        entry.onDismissRequest()
        return true
    }
}

/** Pure overlay geometry helpers (unit-testable). */
object FabrikGlassLayout {
    /**
     * Positions a dropdown menu of [menuSize] next to [anchor] inside [rootSize].
     * Aligns to the anchor's end edge, prefers below the anchor, flips above when there is no
     * room, and clamps inside root bounds leaving [marginPx] on every edge.
     */
    fun menuPosition(
        anchor: Rect,
        menuSize: Size,
        rootSize: Size,
        marginPx: Float,
        gapPx: Float,
    ): Offset {
        val maxX = (rootSize.width - menuSize.width - marginPx).coerceAtLeast(marginPx)
        val x = (anchor.right - menuSize.width).coerceIn(marginPx, maxX)
        val below = anchor.bottom + gapPx
        val above = anchor.top - gapPx - menuSize.height
        val maxY = (rootSize.height - menuSize.height - marginPx).coerceAtLeast(marginPx)
        val y = when {
            below <= maxY -> below
            above >= marginPx -> above
            else -> below.coerceIn(marginPx, maxY)
        }
        return Offset(x, y)
    }
}

/** Haze state of the root window; null outside a [FabrikGlassOverlayHost]. */
val LocalFabrikHazeState = staticCompositionLocalOf<HazeState?> { null }

/** Glass overlay stack of the root window; null outside a [FabrikGlassOverlayHost]. */
val LocalFabrikGlassOverlayState = staticCompositionLocalOf<FabrikGlassOverlayState?> { null }

/**
 * Root window host for real backdrop blur. Layer 1 is the app content captured with
 * `Modifier.hazeSource`; layer 2 renders the active glass overlay stack above it in the same
 * window, so `Modifier.hazeEffect` samples the live pixels behind every dialog, sheet and menu.
 */
@Composable
fun FabrikGlassOverlayHost(
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val hazeState = rememberHazeState()
    val overlayState = remember { FabrikGlassOverlayState() }
    val hasOverlay = overlayState.entries.isNotEmpty()
    CompositionLocalProvider(
        LocalFabrikHazeState provides hazeState,
        LocalFabrikGlassOverlayState provides overlayState,
    ) {
        Box(modifier = modifier.fillMaxSize()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .then(if (hasOverlay) Modifier.hazeSource(state = hazeState) else Modifier),
            ) {
                content()
            }
            FabrikGlassOverlayLayer(
                state = overlayState,
                modifier = Modifier.fillMaxSize(),
            )
        }
    }
}

@Composable
private fun FabrikGlassOverlayLayer(
    state: FabrikGlassOverlayState,
    modifier: Modifier = Modifier,
) {
    Box(modifier = modifier) {
        state.entries.forEach { entry ->
            key(entry.id) { entry.content() }
        }
    }
}

/** In-window frosted dialog card with scrim, back handling, IME padding and fade/scale enter. */
@Composable
internal fun FabrikGlassDialogOverlay(
    entry: FabrikGlassOverlayEntry,
    isTop: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    BackHandler(enabled = isTop && entry.dismissOnBackPress) { entry.onDismissRequest() }
    val progress = remember(entry.id) { Animatable(0f) }
    LaunchedEffect(entry.id) {
        progress.animateTo(1f, tween(durationMillis = 220, easing = FastOutSlowInEasing))
    }
    val shape = RoundedCornerShape(FabrikGlassStyle.DIALOG_CORNER_DP.dp)
    val scrim = Color.Black.copy(alpha = FabrikGlassStyle.DIALOG_SCRIM_ALPHA)
    Box(modifier = Modifier.fillMaxSize()) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer { alpha = progress.value }
                .background(scrim)
                .pointerInput(entry) {
                    detectTapGestures {
                        if (entry.dismissOnClickOutside) entry.onDismissRequest()
                    }
                },
        )
        Box(
            modifier = Modifier
                .fillMaxSize()
                .imePadding()
                .padding(horizontal = 24.dp),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .graphicsLayer {
                        val p = progress.value
                        alpha = p
                        scaleX = 0.94f + 0.06f * p
                        scaleY = 0.94f + 0.06f * p
                    }
                    .pointerInput(entry) { detectTapGestures { } }
                    .fabrikGlass(shape),
            ) {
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
}

/** In-window frosted bottom sheet with slide-up enter, swipe-down handle and IME/nav insets. */
@Composable
internal fun FabrikGlassSheetOverlay(
    entry: FabrikGlassOverlayEntry,
    isTop: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    BackHandler(enabled = isTop) { entry.onDismissRequest() }
    val colors = LocalFabrikColors.current
    val density = LocalDensity.current
    val dismissThresholdPx = with(density) { FabrikGlassStyle.SHEET_DISMISS_DRAG_DP.dp.toPx() }
    var dragOffsetPx by remember(entry.id) { mutableFloatStateOf(0f) }
    val progress = remember(entry.id) { Animatable(0f) }
    LaunchedEffect(entry.id) {
        progress.animateTo(1f, tween(durationMillis = 260, easing = FastOutSlowInEasing))
    }
    val shape = RoundedCornerShape(
        topStart = FabrikGlassStyle.SHEET_CORNER_DP.dp,
        topEnd = FabrikGlassStyle.SHEET_CORNER_DP.dp,
    )
    val scrim = Color.Black.copy(alpha = FabrikGlassStyle.SHEET_SCRIM_ALPHA)
    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val maxSheetHeight = maxHeight * FabrikGlassStyle.SHEET_MAX_HEIGHT_FRACTION
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer { alpha = progress.value }
                .background(scrim)
                .pointerInput(entry) { detectTapGestures { entry.onDismissRequest() } },
        )
        Box(
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.ime.union(WindowInsets.navigationBars)),
            contentAlignment = Alignment.BottomCenter,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = maxSheetHeight)
                    .graphicsLayer {
                        translationY = (1f - progress.value) * size.height + dragOffsetPx
                        alpha = progress.value
                    }
                    .pointerInput(entry) { detectTapGestures { } }
                    .fabrikGlass(shape),
            ) {
                FabrikGlassSheetHandle(
                    colors = colors,
                    modifier = Modifier.pointerInput(entry) {
                        detectVerticalDragGestures(
                            onDragStart = { dragOffsetPx = 0f },
                            onVerticalDrag = { change, dragAmount ->
                                change.consume()
                                dragOffsetPx = (dragOffsetPx + dragAmount).coerceAtLeast(0f)
                            },
                            onDragEnd = {
                                if (dragOffsetPx >= dismissThresholdPx) {
                                    entry.onDismissRequest()
                                } else {
                                    dragOffsetPx = 0f
                                }
                            },
                            onDragCancel = { dragOffsetPx = 0f },
                        )
                    },
                )
                content()
            }
        }
    }
}

/** Anchored frosted dropdown menu rendered above the live app inside the root window. */
@Composable
internal fun FabrikGlassMenuOverlay(
    entry: FabrikGlassOverlayEntry,
    isTop: Boolean,
    content: @Composable ColumnScope.() -> Unit,
) {
    BackHandler(enabled = isTop) { entry.onDismissRequest() }
    val density = LocalDensity.current
    val marginPx = with(density) { FabrikGlassStyle.MENU_MARGIN_DP.dp.toPx() }
    val gapPx = with(density) { FabrikGlassStyle.MENU_GAP_DP.dp.toPx() }
    val progress = remember(entry.id) { Animatable(0f) }
    LaunchedEffect(entry.id) {
        progress.animateTo(1f, tween(durationMillis = 140, easing = FastOutSlowInEasing))
    }
    val shape = RoundedCornerShape(FabrikGlassStyle.MENU_CORNER_DP.dp)
    BoxWithConstraints(modifier = Modifier.fillMaxSize()) {
        val rootSize = Size(constraints.maxWidth.toFloat(), constraints.maxHeight.toFloat())
        var menuSize by remember(entry.id) { mutableStateOf(Size.Zero) }
        Box(
            modifier = Modifier
                .fillMaxSize()
                .pointerInput(entry) { detectTapGestures { entry.onDismissRequest() } },
        )
        val anchor = entry.anchorRect
        val position = FabrikGlassLayout.menuPosition(anchor, menuSize, rootSize, marginPx, gapPx)
        Box(
            modifier = Modifier
                .offset { IntOffset(position.x.roundToInt(), position.y.roundToInt()) }
                .widthIn(
                    min = FabrikGlassStyle.MENU_MIN_WIDTH_DP.dp,
                    max = FabrikGlassStyle.MENU_MAX_WIDTH_DP.dp,
                )
                .onGloballyPositioned { menuSize = it.size.toSize() }
                .graphicsLayer {
                    val p = progress.value
                    alpha = if (menuSize == Size.Zero) 0f else p
                    scaleX = 0.92f + 0.08f * p
                    scaleY = 0.92f + 0.08f * p
                    transformOrigin = TransformOrigin(1f, 0f)
                }
                .pointerInput(entry) { detectTapGestures { } }
                .fabrikGlass(shape),
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(vertical = 6.dp),
                content = content,
            )
        }
    }
}
