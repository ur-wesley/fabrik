package io.w4y.fabrik.core.chat.controller

import java.util.Locale

/** What the composer should do when a slash command is submitted. */
internal enum class SlashCommandKind {
    CLEAR,
    AGENT_THEN_SEND,
    SEND,
    RENAME,
    COMPACT,
    TANGENT,
    WORKTREE,
}

/** Parsed slash command from the composer draft; [message] is the turn text to send, if any. */
internal data class ParsedSlashCommand(
    val kind: SlashCommandKind,
    val argument: String = "",
    val agent: String = "",
    val message: String = "",
)

private const val DEFAULT_BUILD_PROMPT = "Proceed with implementing the approved plan."
private const val DEFAULT_VERIFY_PROMPT =
    "Run the project's test, lint, and build verification gates and report the results."
private const val ACCEPT_PROMPT = "Approved. Proceed with implementing the plan."

/**
 * Parses [draft] when it starts with a known `/command`. Returns null for non-slash text, `/ask`
 * and unknown commands so they are sent verbatim.
 */
internal fun parseSlashCommand(draft: String): ParsedSlashCommand? {
    val trimmed = draft.trim()
    if (!trimmed.startsWith("/")) return null
    val body = trimmed.removePrefix("/")
    val name = body.substringBefore(' ').lowercase(Locale.ROOT)
    val rest = body.substringAfter(' ', "").trim()
    return when (name) {
        "clear" -> ParsedSlashCommand(SlashCommandKind.CLEAR)
        "discuss" -> agentThenSend("discuss", rest)
        "plan", "spec", "idea" -> agentThenSend("architect", rest)
        "build", "do" -> agentThenSend("build", rest.ifBlank { DEFAULT_BUILD_PROMPT })
        "verify" -> ParsedSlashCommand(SlashCommandKind.SEND, message = rest.ifBlank { DEFAULT_VERIFY_PROMPT })
        "accept" -> ParsedSlashCommand(SlashCommandKind.SEND, message = ACCEPT_PROMPT)
        "rename" -> ParsedSlashCommand(SlashCommandKind.RENAME, argument = rest)
        "compact" -> ParsedSlashCommand(SlashCommandKind.COMPACT, argument = rest)
        "tangent" -> ParsedSlashCommand(SlashCommandKind.TANGENT, argument = rest)
        "worktree" -> ParsedSlashCommand(SlashCommandKind.WORKTREE, argument = rest)
        else -> null
    }
}

private fun agentThenSend(agent: String, message: String): ParsedSlashCommand = ParsedSlashCommand(
    kind = SlashCommandKind.AGENT_THEN_SEND,
    agent = agent,
    message = message,
)
