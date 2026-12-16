package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** One project file matching a composer `@` mention (Go `canvasapi.ProjectFile`). */
@Serializable
data class CanvasProjectFile(
    val path: String = "",
    val dir: String = "",
    val name: String = "",
)

/** One discovered skill and its effective session state (Go `canvasapi.ChatSkillStatus`). */
@Serializable
data class ChatSkillStatus(
    val id: String = "",
    val title: String = "",
    val description: String = "",
    val source: String = "",
    val scope: String = "",
    @SerialName("default_enabled") val defaultEnabled: Boolean = false,
    val enabled: Boolean = false,
    val overridden: Boolean = false,
)

/** One discovered MCP server and its effective session state (Go `canvasapi.ChatMCPStatus`). */
@Serializable
data class ChatMCPStatus(
    val name: String = "",
    val transport: String = "",
    val source: String = "",
    @SerialName("config_path") val configPath: String = "",
    @SerialName("probe_state") val probeState: String = "",
    val error: String = "",
    val available: Boolean = false,
    @SerialName("repo_local") val repoLocal: Boolean = false,
    @SerialName("default_enabled") val defaultEnabled: Boolean = false,
    val enabled: Boolean = false,
    val overridden: Boolean = false,
)

/** Resolved skills and MCP state for a chat session (Go `canvasapi.ChatSessionToolsState`). */
@Serializable
data class ChatSessionToolsState(
    @SerialName("session_id") val sessionId: String = "",
    val skills: List<ChatSkillStatus> = emptyList(),
    val mcp: List<ChatMCPStatus> = emptyList(),
    @SerialName("discovery_warnings") val discoveryWarnings: List<String> = emptyList(),
    @SerialName("has_overrides") val hasOverrides: Boolean = false,
)

/** A thread's isolated git worktree (Go `canvasapi.ThreadWorktreeInfo`). */
@Serializable
data class ThreadWorktreeInfo(
    val path: String = "",
    val branch: String = "",
    @SerialName("base_branch") val baseBranch: String = "",
)
