package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Event names broadcast by the server. */
object EventNames {
    const val CANVAS_CHAT_PATCH = "canvas-chat-patch"
    const val CANVAS_CHAT_DONE = "canvas-chat-done"
    const val CANVAS_CHAT_ERROR = "canvas-chat-error"
    const val CANVAS_CHAT_QUEUE = "canvas-chat-queue"
    const val CANVAS_CHAT_SESSION_CREATED = "canvas-chat-session-created"
    const val CANVAS_CHAT_HISTORY_CHANGED = "canvas-chat-history-changed"
    const val CANVAS_CHAT_ARTIFACTS_CHANGED = "canvas-chat-artifacts-changed"
}

/** One streamed step of an in-flight chat send. */
@Serializable
data class CanvasChatPatchEvent(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("turn_id") val turnId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("repo_path") val repoPath: String = "",
    val title: String = "",
    val event: PatchEvent = PatchEvent(),
    val index: Int = 0,
)

/** Marks a completed streamed send. */
@Serializable
data class CanvasChatDoneEvent(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("turn_id") val turnId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("repo_path") val repoPath: String = "",
    val title: String = "",
    val replies: List<String> = emptyList(),
)

/** Marks a failed streamed send. */
@Serializable
data class CanvasChatErrorEvent(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("turn_id") val turnId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("repo_path") val repoPath: String = "",
    val title: String = "",
    val error: String = "",
    val rejected: Boolean = false,
)

/** Carries a session's queued messages and queue controls. */
@Serializable
data class CanvasChatQueueEvent(
    @SerialName("session_id") val sessionId: String = "",
    val items: List<ChatQueueItem> = emptyList(),
    val paused: Boolean = false,
    @SerialName("started_id") val startedId: String = "",
    @SerialName("can_steer") val canSteer: Boolean = false,
)

/** Announces a newly created chat session. */
@Serializable
data class CanvasChatSessionCreatedEvent(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("repo_path") val repoPath: String = "",
    val title: String = "",
    val provider: String = "",
)

/** Announces a history rewrite (rewind, file restore, provider switch). */
@Serializable
data class CanvasChatHistoryChangedEvent(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("board_id") val boardId: String = "",
    val reason: String = "",
)

/** Announces new or revised chat artifacts. */
@Serializable
data class CanvasChatArtifactsChangedEvent(
    @SerialName("session_id") val sessionId: String = "",
)
