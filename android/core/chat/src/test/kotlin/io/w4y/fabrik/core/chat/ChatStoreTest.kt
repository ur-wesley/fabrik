package io.w4y.fabrik.core.chat

import app.cash.turbine.test
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals

class ChatStoreTest {
    @Test
    fun emitsAppendedMessages() = runTest {
        val store = ChatStore()

        store.messages.test {
            assertEquals(emptyList(), awaitItem())

            val message = ChatMessage(id = "1", author = "fabrik", text = "Hello")
            store.append(message)

            assertEquals(listOf(message), awaitItem())
            cancelAndIgnoreRemainingEvents()
        }
    }
}
