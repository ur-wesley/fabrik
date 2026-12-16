package io.w4y.fabrik.core.network.rpc

import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.PatchEvent
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Typed result of `ChatService.SendStream` (Go `canvasapi.ChatSendOut`). */
@Serializable
data class ChatSendResult(
    val events: List<PatchEvent> = emptyList(),
    val replies: List<String> = emptyList(),
    val session: ACPSession = ACPSession(),
    @SerialName("artifacts_changed") val artifactsChanged: Boolean = false,
)

/** Typed result of `ChatService.SteerDirect` (Go `canvasapi.SteerOutcome`). */
@Serializable
data class SteerOutcome(
    val mode: String = "",
    @SerialName("start_now") val startNow: Boolean = false,
)
