package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.ComposerSlashCommand
import io.w4y.fabrik.core.protocol.HINT_MENTIONS
import io.w4y.fabrik.core.protocol.SUBAGENT_MENTIONS
import java.util.Locale

/** Kinds of options offered in the `@` mention popup. */
enum class MentionKind { FILE, AGENT, MCP, HINT }

/** One selectable row in the `@` mention popup. */
data class MentionOption(
    val id: String,
    val handle: String,
    val title: String,
    val detail: String,
    val kind: MentionKind,
)

/** What tapping a slash command in the popup should do. */
data class SlashPickAction(val draft: String?, val runImmediately: Boolean)

/** Maximum number of project file rows offered in the mention popup. */
const val MAX_MENTION_FILES: Int = 8

/** Maximum number of mention options rendered at once. */
const val MAX_MENTION_OPTIONS: Int = 24

/**
 * Builds the mention popup options for [query] from server-filtered [files], loaded [tools]
 * (MCP servers) and the static subagent and rich-context hint catalogs.
 */
fun buildMentionOptions(
    query: String,
    files: List<CanvasProjectFile>,
    tools: ChatSessionToolsState?,
): List<MentionOption> {
    val fileOptions = files
        .filter { it.path.isNotBlank() }
        .take(MAX_MENTION_FILES)
        .map { file ->
            MentionOption(
                id = "file:${file.path}",
                handle = "@${file.path}",
                title = file.name.ifBlank { file.path },
                detail = file.dir.ifBlank { file.path },
                kind = MentionKind.FILE,
            )
        }
    val agentOptions = SUBAGENT_MENTIONS.map { agent ->
        MentionOption(
            id = agent.id,
            handle = agent.handle,
            title = agent.role,
            detail = agent.tools,
            kind = MentionKind.AGENT,
        )
    }
    val mcpOptions = tools?.mcp.orEmpty()
        .filter { it.name.isNotBlank() }
        .map { server ->
            MentionOption(
                id = "mcp:${server.name}",
                handle = "@mcp:${server.name}",
                title = server.name,
                detail = server.transport.ifBlank { "MCP server" },
                kind = MentionKind.MCP,
            )
        }
    val hintOptions = HINT_MENTIONS.map { hint ->
        MentionOption(
            id = hint.id,
            handle = hint.handle,
            title = hint.title,
            detail = hint.desc,
            kind = MentionKind.HINT,
        )
    }
    val all = fileOptions + agentOptions + mcpOptions + hintOptions
    return filterMentionOptions(all, query).take(MAX_MENTION_OPTIONS)
}

/** Maps a picked slash command to the draft to fill or an immediate run action. */
fun resolveSlashPick(command: ComposerSlashCommand): SlashPickAction =
    if (command.id == "clear") {
        SlashPickAction(draft = null, runImmediately = true)
    } else {
        SlashPickAction(draft = "/${command.id} ", runImmediately = false)
    }

/**
 * Computes the `beforeQueueId` for moving queued item [itemId] by [delta] positions
 * (negative is up, positive is down). Returns null when the move is out of bounds and an
 * empty string when the item should move to the end of the queue.
 */
fun reorderBeforeIdForDirection(items: List<ChatQueueItem>, itemId: String, delta: Int): String? {
    val index = items.indexOfFirst { it.id == itemId }
    if (index < 0 || delta == 0) return null
    val target = index + delta
    if (target < 0 || target >= items.size) return null
    return when {
        delta < 0 -> items[target].id
        target + 1 < items.size -> items[target + 1].id
        else -> ""
    }
}

/** Prepends `/` to the draft when it does not already start with one. */
fun prependSlashDraft(draft: String): String =
    if (draft.startsWith("/")) draft else "/$draft"

/** Appends an `@` trigger to the draft, separated from earlier text by a space. */
fun appendMentionDraft(draft: String): String = when {
    draft.isEmpty() -> "@"
    draft.endsWith(" ") -> "$draft@"
    else -> "$draft @"
}

private fun filterMentionOptions(options: List<MentionOption>, query: String): List<MentionOption> {
    val needle = query.trim().lowercase(Locale.ROOT).removePrefix("@")
    if (needle.isEmpty()) return options
    return options.filter { option ->
        option.handle.lowercase(Locale.ROOT).contains(needle) ||
            option.title.lowercase(Locale.ROOT).contains(needle) ||
            option.detail.lowercase(Locale.ROOT).contains(needle)
    }
}
