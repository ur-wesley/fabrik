@file:OptIn(kotlinx.serialization.ExperimentalSerializationApi::class)

package io.w4y.fabrik.core.protocol

import kotlinx.serialization.EncodeDefault
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/** Wire protocol constants. */
object ProtocolConstants {
    const val PROTOCOL_VERSION = 1
    const val CLIENT_KIND_MOBILE = "mobile"
    const val CLIENT_KIND_DESKTOP = "desktop"
}

/** Frame `type` discriminators. */
object FrameTypes {
    const val HELLO = "hello"
    const val CALL = "call"
    const val RESULT = "result"
    const val CANCEL = "cancel"
    const val EVENT = "event"
    const val RESYNC = "resync"
    const val BYE = "bye"
}

/** `bye` frame reasons. */
object ByeReasons {
    const val REVOKED = "revoked"
    const val VERSION_MISMATCH = "version-mismatch"
    const val SHUTDOWN = "shutdown"
    const val PROTOCOL_ERROR = "protocol-error"
}

/** One frame of the Fabrik wire protocol. */
sealed interface WireFrame {
    val type: String
}

/** First frame exchanged on a connection. Server replies leave [sinceSeq] and [clientKind] unset. */
@Serializable
data class HelloFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val protocol: Int = ProtocolConstants.PROTOCOL_VERSION,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    @SerialName("app_version")
    val appVersion: String = "",
    @SerialName("client_kind")
    val clientKind: String? = null,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    @SerialName("server_id")
    val serverId: String = "",
    @SerialName("boot_id")
    val bootId: String = "",
    @SerialName("since_seq")
    val sinceSeq: Long = 0L,
) : WireFrame {
    override val type: String get() = FrameTypes.HELLO
}

/** Invokes a dispatchable method; [id] correlates the matching [ResultFrame]. */
@Serializable
data class CallFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val id: String = "",
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val method: String = "",
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val args: JsonArray = JsonArray(emptyList()),
) : WireFrame {
    override val type: String get() = FrameTypes.CALL
}

/** Asks the server to cancel the in-flight call with [id]. */
@Serializable
data class CancelFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val id: String = "",
) : WireFrame {
    override val type: String get() = FrameTypes.CANCEL
}

/** Answers a [CallFrame]. [value] is set when [ok], [error] when not. */
@Serializable
data class ResultFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val id: String = "",
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val ok: Boolean = false,
    val value: JsonElement? = null,
    val error: String? = null,
) : WireFrame {
    override val type: String get() = FrameTypes.RESULT
}

/** Carries one broadcast event. */
@Serializable
data class EventFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val seq: Long = 0L,
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val name: String = "",
    val data: JsonElement? = null,
) : WireFrame {
    override val type: String get() = FrameTypes.EVENT
}

/** Tells the client that events after its sequence were discarded; reload state. */
@Serializable
data class ResyncFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    @SerialName("last_seq")
    val lastSeq: Long = 0L,
) : WireFrame {
    override val type: String get() = FrameTypes.RESYNC
}

/** Last frame the server sends before closing for [reason]. */
@Serializable
data class ByeFrame(
    @EncodeDefault(EncodeDefault.Mode.ALWAYS)
    val reason: String = "",
    @SerialName("app_version")
    val appVersion: String? = null,
) : WireFrame {
    override val type: String get() = FrameTypes.BYE
}

/** Fallback for an unfamiliar frame type; preserves the raw JSON object. */
@Serializable
data class UnknownFrame(
    val rawType: String,
    val raw: JsonObject = JsonObject(emptyMap()),
) : WireFrame {
    override val type: String get() = rawType
}

/** Encodes and decodes [WireFrame] values as JSON objects with a `type` discriminator. */
object WireFrameCodec {
    fun encode(frame: WireFrame): String {
        if (frame is UnknownFrame) return encodeUnknown(frame)
        val payload = encodeKnown(frame)
        val out = LinkedHashMap<String, JsonElement>()
        out["type"] = JsonPrimitive(frame.type)
        out.putAll(payload)
        return FabrikJson.encodeToString(JsonObject.serializer(), JsonObject(out))
    }

    fun decode(text: String): WireFrame {
        val obj = parseFrameObject(text)
        val type = readFrameType(obj)
        return when (type) {
            FrameTypes.HELLO -> FabrikJson.decodeFromJsonElement(HelloFrame.serializer(), obj)
            FrameTypes.CALL -> FabrikJson.decodeFromJsonElement(CallFrame.serializer(), obj)
            FrameTypes.CANCEL -> FabrikJson.decodeFromJsonElement(CancelFrame.serializer(), obj)
            FrameTypes.RESULT -> FabrikJson.decodeFromJsonElement(ResultFrame.serializer(), obj)
            FrameTypes.EVENT -> FabrikJson.decodeFromJsonElement(EventFrame.serializer(), obj)
            FrameTypes.RESYNC -> FabrikJson.decodeFromJsonElement(ResyncFrame.serializer(), obj)
            FrameTypes.BYE -> FabrikJson.decodeFromJsonElement(ByeFrame.serializer(), obj)
            else -> UnknownFrame(type, obj)
        }
    }

    private fun parseFrameObject(text: String): JsonObject {
        val element = try {
            FabrikJson.parseToJsonElement(text)
        } catch (e: SerializationException) {
            throw IllegalArgumentException("frame is not valid JSON: ${e.message}", e)
        }
        return element as? JsonObject
            ?: throw IllegalArgumentException("frame must be a JSON object")
    }

    private fun readFrameType(obj: JsonObject): String =
        (obj["type"] as? JsonPrimitive)?.takeIf { it.isString }?.contentOrNull
            ?: throw IllegalArgumentException("frame is missing string type")

    private fun encodeKnown(frame: WireFrame): JsonObject = when (frame) {
        is HelloFrame -> FabrikJson.encodeToJsonElement(HelloFrame.serializer(), frame) as JsonObject
        is CallFrame -> FabrikJson.encodeToJsonElement(CallFrame.serializer(), frame) as JsonObject
        is CancelFrame -> FabrikJson.encodeToJsonElement(CancelFrame.serializer(), frame) as JsonObject
        is ResultFrame -> FabrikJson.encodeToJsonElement(ResultFrame.serializer(), frame) as JsonObject
        is EventFrame -> FabrikJson.encodeToJsonElement(EventFrame.serializer(), frame) as JsonObject
        is ResyncFrame -> FabrikJson.encodeToJsonElement(ResyncFrame.serializer(), frame) as JsonObject
        is ByeFrame -> FabrikJson.encodeToJsonElement(ByeFrame.serializer(), frame) as JsonObject
        is UnknownFrame -> frame.raw
    }

    private fun encodeUnknown(frame: UnknownFrame): String {
        val out = LinkedHashMap<String, JsonElement>()
        out["type"] = JsonPrimitive(frame.rawType)
        frame.raw.forEach { (key, value) -> if (key != "type") out[key] = value }
        return FabrikJson.encodeToString(JsonObject.serializer(), JsonObject(out))
    }
}
