package io.w4y.fabrik.feature.chat.ui

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.AwaitPointerEventScope
import androidx.compose.ui.input.pointer.PointerInputChange
import androidx.compose.ui.input.pointer.changedToUp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.dp
import kotlin.math.abs

internal fun startsThreadSwipe(dx: Float, dy: Float): Boolean = -dx > abs(dy) * 1.5f

@Composable
internal fun Modifier.threadActionSwipe(enabled: Boolean, onOpen: () -> Unit): Modifier {
    var offset by remember { mutableFloatStateOf(0f) }
    val currentOpen by rememberUpdatedState(onOpen)
    val translation by animateFloatAsState(offset, label = "Thread actions")
    return pointerInput(enabled) {
        if (!enabled) return@pointerInput
        val threshold = 56.dp.toPx()
        val limit = 76.dp.toPx()
        val edge = 24.dp.toPx()
        awaitEachGesture {
            val down = awaitFirstDown(requireUnconsumed = false)
            // Leave edge swipes to the navigation drawer and system back gesture.
            if (down.position.x < edge || down.position.x > size.width - edge) return@awaitEachGesture
            try {
                val released = trackThreadSwipe(down) { offset = it.coerceIn(-limit, 0f) }
                if (released && -offset >= threshold) currentOpen()
            } finally {
                offset = 0f
            }
        }
    }.graphicsLayer { translationX = translation }
}

private suspend fun AwaitPointerEventScope.trackThreadSwipe(
    down: PointerInputChange,
    onOffset: (Float) -> Unit,
): Boolean {
    var dragging = false
    while (true) {
        val change = awaitPointerEvent().changes.singleOrNull() ?: return false
        if (change.id != down.id || change.isConsumed) return false
        val delta = change.position - down.position
        if (change.changedToUp()) {
            if (dragging) {
                onOffset(delta.x)
                change.consume()
            }
            return dragging
        }
        if (!dragging && delta.getDistance() > viewConfiguration.touchSlop) {
            if (!startsThreadSwipe(delta.x, delta.y)) return false
            dragging = true
        }
        if (dragging) {
            change.consume()
            onOffset(delta.x)
        }
    }
}
