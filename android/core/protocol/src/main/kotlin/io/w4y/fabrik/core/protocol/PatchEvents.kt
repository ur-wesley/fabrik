package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

/** One selectable choice in a [QuestionField]. */
@Serializable
data class QuestionOption(
    val value: String = "",
    val label: String = "",
    val description: String = "",
)

/** Conditional visibility for a [QuestionField], based on another field's answer. */
@Serializable
data class QuestionWhen(
    val value: JsonElement? = null,
    val key: String = "",
    val op: String = "",
)

/** One input field in an interactive agent question form. */
@Serializable
data class QuestionField(
    @SerialName("default") val defaultValue: JsonElement? = null,
    val key: String = "",
    val title: String = "",
    val description: String = "",
    val type: String = "",
    val placeholder: String = "",
    val options: List<QuestionOption> = emptyList(),
    @SerialName("when") val whenCondition: List<QuestionWhen> = emptyList(),
    val required: Boolean = false,
    val hidden: Boolean = false,
    val custom: Boolean = false,
)

/** Interactive form/question posed by an agent. */
@Serializable
data class QuestionRequest(
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    val title: String = "",
    val fields: List<QuestionField> = emptyList(),
)

/** Structured file edit (unified diff plus old/new text). */
@Serializable
data class ToolEditEvent(
    val path: String = "",
    val operation: String = "",
    val diff: String = "",
    @SerialName("old_text") val oldText: String = "",
    @SerialName("new_text") val newText: String = "",
    val adds: Int = 0,
    val dels: Int = 0,
    @SerialName("start_line") val startLine: Int = 0,
    val truncated: Boolean = false,
)

/** Structured command execution. */
@Serializable
data class ToolExecEvent(
    @SerialName("exit_code") val exitCode: Int? = null,
    val command: String = "",
    val cwd: String = "",
    val output: String = "",
    @SerialName("duration_ms") val durationMs: Int = 0,
    val running: Boolean = false,
    val truncated: Boolean = false,
)

/** Interactive permission prompt posed by an agent. */
@Serializable
data class PermissionRequest(
    val edit: ToolEditEvent? = null,
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    val action: String = "",
    val command: String = "",
    val resources: List<String> = emptyList(),
    val message: String = "",
    val save: List<String> = emptyList(),
)

/** Clickable follow-up action emitted by an agent. */
@Serializable
data class SuggestedAction(
    val id: String = "",
    val label: String = "",
    val prompt: String = "",
    val kind: String = "",
    val action: String = "",
    val target: String = "",
)

/** File artifact created or updated by a tool call. */
@Serializable
data class ArtifactEvent(
    val path: String = "",
    val kind: String = "",
    val title: String = "",
    val summary: String = "",
    val operation: String = "",
    @SerialName("user_facing") val userFacing: Boolean = false,
    @SerialName("request_feedback") val requestFeedback: Boolean = false,
)

/** Metadata-only reference to a stored inline HTML page published by a turn. */
@Serializable
data class HTMLRenderRef(
    val id: String = "",
    val title: String = "",
    val height: Int = 0,
)

/** File/line range touched or read by a tool call. */
@Serializable
data class ToolLocation(
    val path: String = "",
    @SerialName("start_line") val startLine: Int = 0,
    @SerialName("end_line") val endLine: Int = 0,
)

/** One normalized todo entry. */
@Serializable
data class TodoItem(
    val id: String = "",
    val content: String = "",
    @SerialName("active_form") val activeForm: String = "",
    val status: String = "",
    val priority: String = "",
    val cancelled: Boolean = false,
)

/**
 * One streamed step of an agent reply. Every field is optional with a safe default so
 * evolving or partial server payloads never fail deserialization.
 */
@Serializable
data class PatchEvent(
    val question: QuestionRequest? = null,
    val permission: PermissionRequest? = null,
    val artifact: ArtifactEvent? = null,
    val edit: ToolEditEvent? = null,
    val exec: ToolExecEvent? = null,
    @SerialName("html_render") val htmlRender: HTMLRenderRef? = null,
    val kind: String = "",
    @SerialName("task_id") val taskId: String = "",
    val agent: String = "",
    val tool: String = "",
    @SerialName("tool_kind") val toolKind: String = "",
    @SerialName("parent_task_id") val parentTaskId: String = "",
    val title: String = "",
    val status: String = "",
    val detail: String = "",
    @SerialName("provider_session_id") val providerSessionId: String = "",
    val reply: String = "",
    val op: String = "",
    @SerialName("suggested_actions") val suggestedActions: List<SuggestedAction> = emptyList(),
    val locations: List<ToolLocation> = emptyList(),
    val todos: List<TodoItem> = emptyList(),
    val payload: JsonElement? = null,
    @SerialName("tokens_in") val tokensIn: Int = 0,
    @SerialName("tokens_out") val tokensOut: Int = 0,
    @SerialName("context_tokens") val contextTokens: Int = 0,
    @SerialName("reasoning_tokens") val reasoningTokens: Int = 0,
    @SerialName("cache_read_tokens") val cacheReadTokens: Int = 0,
    @SerialName("cache_write_tokens") val cacheWriteTokens: Int = 0,
    @SerialName("prompt_cache_ttl_ms") val promptCacheTtlMs: Int = 0,
    @SerialName("prompt_cache_expires_at") val promptCacheExpiresAt: String = "",
    @SerialName("auto_compact_threshold") val autoCompactThreshold: Int = 0,
    @SerialName("pre_compact_tokens") val preCompactTokens: Int = 0,
    @SerialName("post_compact_tokens") val postCompactTokens: Int = 0,
    @SerialName("cost_usd") val costUsd: Double = 0.0,
    @SerialName("duration_ms") val durationMs: Int = 0,
    val confirm: Boolean = false,
    @SerialName("board_dirty") val boardDirty: Boolean = false,
    val ts: Long = 0L,
)
