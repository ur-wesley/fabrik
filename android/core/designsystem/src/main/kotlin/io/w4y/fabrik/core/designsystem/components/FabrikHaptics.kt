package io.w4y.fabrik.core.designsystem.components

import android.os.Build
import android.view.HapticFeedbackConstants
import android.view.View
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.remember
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalView

/** Semantic haptic vocabulary used across Fabrik surfaces. */
@Stable
class FabrikHaptics internal constructor(
    private val view: View?,
    private val fallback: (() -> Unit)?,
) {
    /** Light tap for selection, navigation and chips. */
    fun tap() {
        feedback(HapticFeedbackConstants.KEYBOARD_TAP)
    }

    /** Positive confirmation for copy, send, allow and pairing moments. */
    fun confirm() {
        val constant = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            HapticFeedbackConstants.CONFIRM
        } else {
            HapticFeedbackConstants.VIRTUAL_KEY
        }
        feedback(constant)
    }

    /** Soft toggle tick for switches and multi-select chips. */
    fun toggle() {
        feedback(HapticFeedbackConstants.CLOCK_TICK)
    }

    /** Negative confirmation for reject, stop and destructive actions. */
    fun reject() {
        val constant = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            HapticFeedbackConstants.REJECT
        } else {
            HapticFeedbackConstants.LONG_PRESS
        }
        feedback(constant)
    }

    /** Long-press acknowledgement. */
    fun longPress() {
        fallback?.invoke()
        view?.performHapticFeedback(HapticFeedbackConstants.LONG_PRESS)
    }

    private fun feedback(constant: Int) {
        val performed = view?.performHapticFeedback(constant) ?: false
        if (!performed) fallback?.invoke()
    }
}

/** Remembers the semantic haptic helper for the current composition. */
@Composable
fun rememberFabrikHaptics(): FabrikHaptics {
    val view = LocalView.current
    val hapticFeedback = LocalHapticFeedback.current
    return remember(view, hapticFeedback) {
        FabrikHaptics(
            view = view,
            fallback = { hapticFeedback.performHapticFeedback(HapticFeedbackType.LongPress) },
        )
    }
}
