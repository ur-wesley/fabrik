package io.w4y.fabrik.core.chat

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** A single chat message rendered by the chat UI. */
data class ChatMessage(
    val id: String,
    val author: String,
    val text: String,
)

/** In-memory chat transcript store, the base for the streaming chat state holder. */
class ChatStore {
    private val _messages = MutableStateFlow<List<ChatMessage>>(emptyList())

    val messages: StateFlow<List<ChatMessage>> = _messages.asStateFlow()

    fun append(message: ChatMessage) {
        _messages.update { current -> current + message }
    }
}
