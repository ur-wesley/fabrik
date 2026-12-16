package io.w4y.fabrik.feature.chat

import kotlin.test.Test
import kotlin.test.assertEquals

class ChatScreenTest {
    @Test
    fun exposesExpectedTitle() {
        assertEquals("Chat", CHAT_PLACEHOLDER_TITLE)
    }
}
