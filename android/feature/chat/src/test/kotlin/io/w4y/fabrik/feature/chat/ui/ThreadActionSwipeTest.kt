package io.w4y.fabrik.feature.chat.ui

import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ThreadActionSwipeTest {
    @Test
    fun acceptsOnlyPredominantlyLeftwardMotion() {
        assertTrue(startsThreadSwipe(-32f, 10f))
        assertTrue(startsThreadSwipe(-32f, -10f))
        assertFalse(startsThreadSwipe(32f, 0f))
        assertFalse(startsThreadSwipe(-10f, 32f))
        assertFalse(startsThreadSwipe(-20f, -20f))
        assertFalse(startsThreadSwipe(0f, 0f))
    }
}
