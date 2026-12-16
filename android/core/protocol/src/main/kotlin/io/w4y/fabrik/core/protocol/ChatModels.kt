package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Canvas project (Go `canvasstore.Project`). [repoPath] null means a virtual project. */
@Serializable
data class CanvasProject(
    val id: String = "",
    val title: String = "",
    @SerialName("repo_path") val repoPath: String? = null,
    @SerialName("last_opened_at") val lastOpenedAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

/** GUI recent project repository (Go `workspace.RecentRepo` from `WorkspaceService.GetRecentRepos`). */
@Serializable
data class RecentRepo(
    val path: String = "",
    val name: String = "",
    val parent: String = "",
)

/**
 * Result of shared-root repo discovery (`ServerInfoService.BrowseDirectories`). [repos] are ready
 * for the project picker; [containerRoots] are shared roots that only hold discovered child
 * projects and must not shadow them as parent repos.
 */
data class RootRepoDiscovery(
    val repos: List<RecentRepo> = emptyList(),
    val containerRoots: Set<String> = emptySet(),
)

/** Canvas board (Go `canvasstore.Board`). */
@Serializable
data class CanvasBoard(
    val id: String = "",
    @SerialName("project_id") val projectId: String = "",
    val title: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

/** Agent chat session (Go `canvasstore.ACPSession`). */
@Serializable
data class ACPSession(
    @SerialName("thinking_level") val thinkingLevel: String = "",
    val title: String = "",
    val provider: String = "",
    val model: String = "",
    @SerialName("scope_json") val scopeJson: String = "",
    @SerialName("provider_session_id") val providerSessionId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("access_mode") val accessMode: String = "",
    @SerialName("tools_config_json") val toolsConfigJson: String = "",
    @SerialName("archived_at") val archivedAt: String = "",
    val agent: String = "",
    @SerialName("thread_kind") val threadKind: String = "",
    @SerialName("parent_session_id") val parentSessionId: String = "",
    @SerialName("build_status") val buildStatus: String = "",
    @SerialName("last_message_at") val lastMessageAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_turn_at") val lastTurnAt: String = "",
    @SerialName("worktree_path") val worktreePath: String = "",
    @SerialName("worktree_branch") val worktreeBranch: String = "",
    @SerialName("base_branch") val baseBranch: String = "",
    val id: String = "",
    @SerialName("cache_read_tokens") val cacheReadTokens: Int = 0,
    @SerialName("cost_usd") val costUsd: Double = 0.0,
    @SerialName("last_context_tokens") val lastContextTokens: Int = 0,
    @SerialName("last_input_tokens") val lastInputTokens: Int = 0,
    @SerialName("last_output_tokens") val lastOutputTokens: Int = 0,
    @SerialName("last_reasoning_tokens") val lastReasoningTokens: Int = 0,
    @SerialName("last_cache_read_tokens") val lastCacheReadTokens: Int = 0,
    @SerialName("last_cache_write_tokens") val lastCacheWriteTokens: Int = 0,
    @SerialName("cache_write_tokens") val cacheWriteTokens: Int = 0,
    @SerialName("reasoning_tokens") val reasoningTokens: Int = 0,
    @SerialName("tokens_out") val tokensOut: Int = 0,
    @SerialName("tokens_in") val tokensIn: Int = 0,
    @SerialName("message_count") val messageCount: Int = 0,
    @SerialName("auto_continue_count") val autoContinueCount: Int = 0,
    @SerialName("prompt_cache_expires_at") val promptCacheExpiresAt: String = "",
    @SerialName("last_compacted_at") val lastCompactedAt: String = "",
    @SerialName("prompt_cache_ttl_ms") val promptCacheTtlMs: Int = 0,
    @SerialName("auto_compact_threshold") val autoCompactThreshold: Int = 0,
    @SerialName("queue_paused") val queuePaused: Boolean = false,
    @SerialName("replay_pending") val replayPending: Boolean = false,
    @SerialName("auto_continue") val autoContinue: Boolean = false,
    @SerialName("compaction_dismissed") val compactionDismissed: Boolean = false,
)

/** A chat with an in-flight turn, used to adopt live sessions. */
@Serializable
data class ActiveChatSession(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("board_id") val boardId: String = "",
    @SerialName("repo_path") val repoPath: String = "",
    val title: String = "",
    val provider: String = "",
    @SerialName("started_at") val startedAt: String = "",
)

/** In-flight turn with its buffered patch events. */
@Serializable
data class ActiveChatTurn(
    @SerialName("turn_id") val turnId: String = "",
    @SerialName("started_at") val startedAt: String = "",
    val events: List<PatchEvent> = emptyList(),
    @SerialName("last_index") val lastIndex: Int = 0,
    val active: Boolean = false,
)

/** One message inside an ACP session. */
@Serializable
data class ChatMessage(
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    val role: String = "",
    val body: String = "",
    @SerialName("patch_json") val patchJson: String? = null,
    @SerialName("activity_json") val activityJson: String? = null,
    @SerialName("attachments_json") val attachmentsJson: String? = null,
    @SerialName("created_at") val createdAt: String = "",
)

/** One not-yet-sent message queued for an ACP session. */
@Serializable
data class ChatQueueItem(
    val id: String = "",
    @SerialName("session_id") val sessionId: String = "",
    val body: String = "",
    @SerialName("attachments_json") val attachmentsJson: String = "",
    val source: String = "",
    @SerialName("dedupe_key") val dedupeKey: String = "",
    @SerialName("created_at") val createdAt: String = "",
    val position: Int = 0,
)

/** Static capability matrix of a provider. */
@Serializable
data class ProviderCapabilities(
    @SerialName("queued_messages") val queuedMessages: Boolean = false,
    @SerialName("active_steering") val activeSteering: Boolean = false,
    @SerialName("interrupt_turn") val interruptTurn: Boolean = false,
    @SerialName("interactive_ask") val interactiveAsk: Boolean = false,
    @SerialName("interactive_questions") val interactiveQuestions: Boolean = false,
    @SerialName("native_fork") val nativeFork: Boolean = false,
    val compact: Boolean = false,
    @SerialName("non_code_tool_boundary") val nonCodeToolBoundary: Boolean = false,
    @SerialName("strong_terminal_status") val strongTerminalStatus: Boolean = false,
    @SerialName("resume_session") val resumeSession: Boolean = false,
)

/** One provider health card (Go `canvasapi.ACPDiscovery`). */
@Serializable
data class ProviderDiscovery(
    val version: String = "",
    @SerialName("thinking_level") val thinkingLevel: String = "",
    @SerialName("configured_binary") val configuredBinary: String = "",
    val error: String = "",
    val provider: String = "",
    @SerialName("default_model") val defaultModel: String = "",
    val binary: String = "",
    @SerialName("model_access") val modelAccess: String = "",
    @SerialName("available_models") val availableModels: List<ProviderModel> = emptyList(),
    @SerialName("total_models_count") val totalModelsCount: Int = 0,
    @SerialName("models_count") val modelsCount: Int = 0,
    val capabilities: ProviderCapabilities = ProviderCapabilities(),
    @SerialName("thinking_enabled") val thinkingEnabled: Boolean = false,
    val installed: Boolean = false,
    @SerialName("is_default") val isDefault: Boolean = false,
    val fallback: Boolean = false,
    val enabled: Boolean = false,
)

/** One model offered by a provider (Go `canvasacp.ModelInfo`). */
@Serializable
data class ProviderModel(
    val id: String = "",
    val label: String = "",
    @SerialName("reasoning_mode") val reasoningMode: String = "",
    val family: String = "",
    @SerialName("family_label") val familyLabel: String = "",
    val reasoning: String = "",
    @SerialName("reasoning_levels") val reasoningLevels: List<String> = emptyList(),
    @SerialName("context_window") val contextWindow: Int = 0,
    @SerialName("max_output") val maxOutput: Int = 0,
)

/** One folder returned by `ServerInfoService.BrowseDirectories` (Go `ServerDirEntry`). */
@Serializable
data class ServerDirEntry(
    val path: String = "",
    val name: String = "",
    @SerialName("is_git_repo") val isGitRepo: Boolean = false,
    @SerialName("has_fabrik") val hasFabrik: Boolean = false,
)

/** One folder listing returned by `ServerInfoService.BrowseDirectories` (Go `ServerDirBrowseResult`). */
@Serializable
data class ServerDirBrowseResult(
    @SerialName("current_dir") val currentDir: String = "",
    @SerialName("parent_dir") val parentDir: String = "",
    val roots: List<String> = emptyList(),
    val entries: List<ServerDirEntry> = emptyList(),
)

/** Machine and configuration description returned by `ServerInfoService.Info`. */
@Serializable
data class ServerInfo(
    val hostname: String = "",
    val os: String = "",
    val arch: String = "",
    @SerialName("app_version") val appVersion: String = "",
    val roots: List<String> = emptyList(),
    val terminal: Boolean = false,
    @SerialName("port_forward") val portForward: Boolean = false,
    val sandbox: Boolean = false,
    @SerialName("sandbox_profile") val sandboxProfile: String = "",
    val tools: List<String> = emptyList(),
)
