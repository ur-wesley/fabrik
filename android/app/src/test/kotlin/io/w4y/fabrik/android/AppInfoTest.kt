package io.w4y.fabrik.android

import kotlin.test.Test
import kotlin.test.assertEquals

class AppInfoTest {
    @Test
    fun usesExpectedApplicationId() {
        assertEquals("io.w4y.fabrik.android", AppInfo.APPLICATION_ID)
    }
}
