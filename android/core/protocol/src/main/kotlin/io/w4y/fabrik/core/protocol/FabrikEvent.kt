package io.w4y.fabrik.core.protocol

import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject

/** Typed broadcast event decoded from an [EventFrame]. */
sealed interface FabrikEvent {
    val seq: Long
    val name: String

    data class ChatPatch(
        override val seq: Long,
        val payload: CanvasChatPatchEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_PATCH
    }

    data class ChatDone(
        override val seq: Long,
        val payload: CanvasChatDoneEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_DONE
    }

    data class ChatError(
        override val seq: Long,
        val payload: CanvasChatErrorEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_ERROR
    }

    data class ChatQueue(
        override val seq: Long,
        val payload: CanvasChatQueueEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_QUEUE
    }

    data class ChatSessionCreated(
        override val seq: Long,
        val payload: CanvasChatSessionCreatedEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_SESSION_CREATED
    }

    data class ChatHistoryChanged(
        override val seq: Long,
        val payload: CanvasChatHistoryChangedEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_HISTORY_CHANGED
    }

    data class ChatArtifactsChanged(
        override val seq: Long,
        val payload: CanvasChatArtifactsChangedEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_ARTIFACTS_CHANGED
    }

    data class ChatPromptForwarded(
        override val seq: Long,
        val payload: CanvasChatPromptForwardedEvent,
    ) : FabrikEvent {
        override val name: String get() = EventNames.CANVAS_CHAT_PROMPT_FORWARDED
    }

    /** Unfamiliar or non-chat event; never thrown away. */
    data class Unknown(
        override val seq: Long,
        override val name: String,
        val data: JsonElement?,
        val error: String? = null,
    ) : FabrikEvent
}

/** Decodes [EventFrame] payloads into typed [FabrikEvent] values without throwing on unknown names. */
object FabrikEventParser {
    fun parse(frame: EventFrame): FabrikEvent = when (frame.name) {
        EventNames.CANVAS_CHAT_PATCH -> decodeKnown(
            frame,
            CanvasChatPatchEvent.serializer(),
        ) { FabrikEvent.ChatPatch(frame.seq, it) }

        EventNames.CANVAS_CHAT_DONE -> decodeKnown(
            frame,
            CanvasChatDoneEvent.serializer(),
        ) { FabrikEvent.ChatDone(frame.seq, it) }

        EventNames.CANVAS_CHAT_ERROR -> decodeKnown(
            frame,
            CanvasChatErrorEvent.serializer(),
        ) { FabrikEvent.ChatError(frame.seq, it) }

        EventNames.CANVAS_CHAT_QUEUE -> decodeKnown(
            frame,
            CanvasChatQueueEvent.serializer(),
        ) { FabrikEvent.ChatQueue(frame.seq, it) }

        EventNames.CANVAS_CHAT_SESSION_CREATED -> decodeKnown(
            frame,
            CanvasChatSessionCreatedEvent.serializer(),
        ) { FabrikEvent.ChatSessionCreated(frame.seq, it) }

        EventNames.CANVAS_CHAT_HISTORY_CHANGED -> decodeKnown(
            frame,
            CanvasChatHistoryChangedEvent.serializer(),
        ) { FabrikEvent.ChatHistoryChanged(frame.seq, it) }

        EventNames.CANVAS_CHAT_ARTIFACTS_CHANGED -> decodeKnown(
            frame,
            CanvasChatArtifactsChangedEvent.serializer(),
        ) { FabrikEvent.ChatArtifactsChanged(frame.seq, it) }

        EventNames.CANVAS_CHAT_PROMPT_FORWARDED -> decodeKnown(
            frame,
            CanvasChatPromptForwardedEvent.serializer(),
        ) { FabrikEvent.ChatPromptForwarded(frame.seq, it) }

        else -> FabrikEvent.Unknown(frame.seq, frame.name, frame.data)
    }

    private fun <T> decodeKnown(
        frame: EventFrame,
        serializer: KSerializer<T>,
        wrap: (T) -> FabrikEvent,
    ): FabrikEvent {
        val payload = frame.data as? JsonObject
            ?: return FabrikEvent.Unknown(frame.seq, frame.name, frame.data)
        return try {
            wrap(FabrikJson.decodeFromJsonElement(serializer, payload))
        } catch (e: IllegalArgumentException) {
            FabrikEvent.Unknown(frame.seq, frame.name, frame.data, e.message)
        }
    }
}
