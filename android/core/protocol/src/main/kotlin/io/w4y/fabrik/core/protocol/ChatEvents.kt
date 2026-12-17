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
    const val CANVAS_CHAT_PROMPT_FORWARDED = "canvas-chat-prompt-forwarded"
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

/** Announces or resolves a prompt forwarded into a chat session (job, delegate or chat action). */
@Serializable
data class CanvasChatPromptForwardedEvent(
    @SerialName("board_id") val boardId: String = "",
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("request_id") val requestId: String = "",
    @SerialName("source_kind") val sourceKind: String = "",
    @SerialName("source_id") val sourceId: String = "",
    val kind: String = "",
    val permission: PermissionRequest? = null,
    val question: QuestionRequest? = null,
    val resolved: Boolean = false,
    val decision: String = "",
)

/** One pending forwarded prompt returned by `ChatService.ListForwardedPrompts`. */
@Serializable
data class ForwardedPromptDto(
    @SerialName("board_id") val boardId: String = "",
    @SerialName("origin_session_id") val originSessionId: String = "",
    @SerialName("source_kind") val sourceKind: String = "",
    @SerialName("source_id") val sourceId: String = "",
    val kind: String = "",
    @SerialName("request_id") val requestId: String = "",
    val permission: PermissionRequest? = null,
    val question: QuestionRequest? = null,
    @SerialName("created_at") val createdAt: String = "",
)
