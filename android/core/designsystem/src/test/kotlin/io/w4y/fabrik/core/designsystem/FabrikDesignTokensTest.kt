package io.w4y.fabrik.core.designsystem

import kotlin.test.Test
import kotlin.test.assertEquals

class FabrikDesignTokensTest {
    @Test
    fun touchTargetMeetsAccessibilityMinimum() {
        assertEquals(48, FabrikDesignTokens.TOUCH_TARGET_DP)
    }
}
