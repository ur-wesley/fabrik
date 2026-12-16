package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * One inline HTML page published by `chat_render_html` (Go `canvasstore.ChatHTMLRender`).
 * [height] is already clamped by the server to the frame bounds.
 */
@Serializable
data class CanvasChatHTMLRender(
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("turn_id") val turnId: String = "",
    val title: String = "",
    val html: String = "",
    @SerialName("created_at") val createdAt: String = "",
    val height: Int = DEFAULT_HTML_RENDER_HEIGHT,
)

/** One file produced or edited by a chat turn (Go `canvasstore.ChatArtifact`). */
@Serializable
data class CanvasChatArtifact(
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("message_id") val messageId: String = "",
    val kind: String = "",
    val title: String = "",
    val summary: String = "",
    val path: String = "",
    @SerialName("abs_path") val absPath: String = "",
    val scope: String = "",
    @SerialName("mime_type") val mimeType: String = "",
    val revision: Int = 1,
    @SerialName("request_feedback") val requestFeedback: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

/** Full bounded text content of a repository or artifact file (Go `desktop.RepoFileContent`). */
@Serializable
data class RepoFileContent(
    @SerialName("mime_type") val mimeType: String = "",
    @SerialName("abs_path") val absPath: String = "",
    val content: String = "",
    val path: String = "",
    @SerialName("preview_kind") val previewKind: String = "",
    val language: String = "",
    @SerialName("focus_col") val focusCol: Int = 0,
    @SerialName("size_bytes") val sizeBytes: Long = 0L,
    @SerialName("focus_line") val focusLine: Int = 0,
    @SerialName("line_count") val lineCount: Int = 0,
    @SerialName("is_dir") val isDir: Boolean = false,
    val exists: Boolean = false,
    val binary: Boolean = false,
    val truncated: Boolean = false,
)

/** Bounded Base64 content of a binary file (Go `desktop.RepoBinaryContent`). */
@Serializable
data class RepoBinaryContent(
    val path: String = "",
    @SerialName("abs_path") val absPath: String = "",
    @SerialName("mime_type") val mimeType: String = "",
    @SerialName("preview_kind") val previewKind: String = "",
    @SerialName("data_base64") val dataBase64: String = "",
    @SerialName("size_bytes") val sizeBytes: Long = 0L,
    val exists: Boolean = false,
    @SerialName("is_dir") val isDir: Boolean = false,
    @SerialName("too_large") val tooLarge: Boolean = false,
)

private const val DEFAULT_HTML_RENDER_HEIGHT = 220
