package io.w4y.fabrik.core.protocol

import java.util.Locale

/** One agent mode offered in the composer picker (desktop `CANVAS_CHAT_AGENTS`). */
data class AgentModeOption(
    val id: String,
    val label: String,
    val description: String,
)

/** Composer agent modes in picker order. */
val AGENT_MODE_OPTIONS: List<AgentModeOption> = listOf(
    AgentModeOption(
        id = "general",
        label = "Chat",
        description = "Ask, plan or implement within your access settings",
    ),
    AgentModeOption(
        id = "discuss",
        label = "Discuss",
        description = "Idea ping-pong, trade-offs & clarifying questions (read-only on code)",
    ),
    AgentModeOption(
        id = "architect",
        label = "Plan",
        description = "Grounded codebase plan & tasks (read-only on code)",
    ),
    AgentModeOption(
        id = "build",
        label = "Build",
        description = "Direct inline implementation, tests & edits per Access Mode",
    ),
)

/** One slash command in the composer menu (desktop `SlashCommand`). */
data class ComposerSlashCommand(
    val id: String,
    val usage: String,
    val description: String,
    val category: String,
)

/** Desktop slash command catalog, ordered workflow first and utilities after. */
val SLASH_COMMANDS: List<ComposerSlashCommand> = listOf(
    command("discuss", "/discuss [topic]", "Bounce an idea, explore trade-offs", "workflow"),
    command("plan", "/plan [topic]", "Grounded codebase plan", "workflow"),
    command("build", "/build [note]", "Direct inline implementation", "workflow"),
    command("verify", "/verify [note]", "Run test, lint and build gates", "workflow"),
    command("do", "/do <edit>", "Direct edit instruction", "workflow"),
    command(
        "ask",
        "/ask <question>",
        "Answer only this turn — no edits or commands",
        "workflow",
    ),
    command("idea", "/idea [text]", "Capture an idea", "workflow"),
    command("accept", "/accept", "Approve the plan in chat", "workflow"),
    command("delegate", "/delegate <agent> <task>", "Spawn a tracked subagent", "workflow"),
    command("worktree", "/worktree [create|status|remove]", "Isolated git worktree", "git"),
    command("ship", "/ship [commit|push|pr|merge]", "Commit, push, PR or merge", "git"),
    command("pause", "/pause", "Pause the build queue", "queue"),
    command("resume", "/resume", "Resume the build queue", "queue"),
    command("retry", "/retry", "Retry the failed run", "queue"),
    command("status", "/status", "Build status", "queue"),
    command(
        "canvas",
        "/canvas",
        "Show Canvas or use /canvas publish to apply pending changes",
        "canvas",
    ),
    command("spec", "/spec [topic]", "Same as /plan", "workflow"),
    command("link-files", "/link-files @path", "Link mentioned files to the selected card", "canvas"),
    command("tangent", "/tangent <topic>", "Fork this conversation", "session"),
    command(
        "new-project",
        "/new-project [name]",
        "Create a new project and optionally move this chat into it",
        "session",
    ),
    command("rename", "/rename <title>", "Rename this thread", "session"),
    command("copy", "/copy", "Copy transcript", "session"),
    command("clear", "/clear", "Clear draft", "session"),
    command("rewind", "/rewind", "Rewind to the latest turn", "session"),
    command(
        "compact",
        "/compact [focus]",
        "Compact conversation context to free token budget",
        "session",
    ),
)

private fun command(id: String, usage: String, description: String, category: String) =
    ComposerSlashCommand(id, usage, description, category)

/**
 * Returns the slash commands matching the current composer [draft].
 *
 * Triggers only when [draft] starts with `/` and contains no whitespace. An empty query returns
 * the whole catalog in desktop order; otherwise commands are ranked by [scoreFuzzy] on their id.
 */
fun filterSlashCommands(draft: String): List<ComposerSlashCommand> {
    if (!draft.startsWith("/") || draft.any { it.isWhitespace() }) return emptyList()
    val query = draft.removePrefix("/")
    if (query.isEmpty()) return SLASH_COMMANDS
    return SLASH_COMMANDS
        .mapNotNull { cmd ->
            val score = scoreFuzzy(query, cmd.id)
            if (score > 0) cmd to score else null
        }
        .sortedByDescending { it.second }
        .map { it.first }
}

/** One active `@mention` token in the composer text, spanning `text[startIndex until endIndex]`. */
data class MentionTrigger(
    val startIndex: Int,
    val endIndex: Int,
    val query: String,
)

/** A rich-context hint surfaced when the user types `@` (desktop `HintMentionOption`). */
data class HintMentionOption(
    val id: String,
    val handle: String,
    val title: String,
    val desc: String,
)

/** A subagent handle surfaced when the user types `@` (desktop `AgentMentionOption`). */
data class AgentMentionOption(
    val id: String,
    val handle: String,
    val role: String,
    val tools: String,
)

/** Discoverable rich-context hints: type `@` to surface diff, issue, memory and symbol scopes. */
val HINT_MENTIONS: List<HintMentionOption> = listOf(
    HintMentionOption(
        id = "diff",
        handle = "@diff",
        title = "Working diff",
        desc = "Attach the current uncommitted diff as context",
    ),
    HintMentionOption(
        id = "issue",
        handle = "@issue:",
        title = "Fabrik issue",
        desc = "Reference an issue by id, e.g. @issue:abc123",
    ),
    HintMentionOption(
        id = "memory",
        handle = "@memory:",
        title = "Memory scope",
        desc = "Reference an observation, e.g. @memory:o-123",
    ),
    HintMentionOption(
        id = "symbol",
        handle = "@symbol:",
        title = "Code symbol",
        desc = "Reference a symbol, e.g. @symbol:ChatCenterPane",
    ),
)

/** Subagent handles available through `@` mentions (desktop `AGENT_MENTIONS`). */
val SUBAGENT_MENTIONS: List<AgentMentionOption> = listOf(
    AgentMentionOption(
        id = "canvas-planner",
        handle = "@canvas-planner",
        role = "Blueprint & Task Card planner",
        tools = "canvas_state · canvas_patch · graph_*",
    ),
    AgentMentionOption(
        id = "canvas-tasks",
        handle = "@canvas-tasks",
        role = "Fabrik issue promoter & decision bridge",
        tools = "canvas_promote · canvas_decide · issue_* · mem_*",
    ),
    AgentMentionOption(
        id = "canvas-writer",
        handle = "@canvas-writer",
        role = "Canvas graph & layout writer",
        tools = "canvas_state · canvas_patch · canvas_think",
    ),
    AgentMentionOption(
        id = "canvas-context",
        handle = "@canvas-context",
        role = "Project scope, file & graph scout",
        tools = "graph_* · mem_* · canvas_autolink",
    ),
    AgentMentionOption(
        id = "canvas-queue",
        handle = "@canvas-queue",
        role = "Execution packet & Build Queue dispatcher",
        tools = "canvas_handoff · canvas_queue · issue_ready",
    ),
)

private val ACTIVE_MENTION_PATTERN =
    Regex("""(?:^|\s)@([a-z0-9_.:/\\-]*)$""", RegexOption.IGNORE_CASE)

/**
 * Finds the `@mention` token being typed at [cursorIndex], mirroring desktop
 * `activeMentionQuery`: the token is at the end of the text before the cursor and starts at the
 * beginning of the text or after whitespace. [MentionTrigger.query] is lowercased.
 */
fun findActiveMention(text: String, cursorIndex: Int): MentionTrigger? {
    val caret = cursorIndex.coerceIn(0, text.length)
    val before = text.substring(0, caret)
    val match = ACTIVE_MENTION_PATTERN.find(before) ?: return null
    val query = match.groupValues[1].lowercase(Locale.ROOT)
    val startIndex = caret - query.length - 1
    return MentionTrigger(startIndex = startIndex, endIndex = caret, query = query)
}

/**
 * Replaces the active mention span with [insertion] (a handle such as `@diff`) and returns the new
 * text plus the caret position after the insertion. Adds a trailing space when the text after the
 * trigger does not already start with whitespace.
 */
fun applyMention(text: String, trigger: MentionTrigger, insertion: String): Pair<String, Int> {
    val start = trigger.startIndex.coerceIn(0, text.length)
    val end = trigger.endIndex.coerceIn(start, text.length)
    val prefix = text.substring(0, start)
    val suffix = text.substring(end)
    val needsSpace = suffix.isEmpty() || !suffix.first().isWhitespace()
    val inserted = if (needsSpace) "$insertion " else insertion
    val nextText = prefix + inserted + suffix
    val nextCaret = (prefix.length + inserted.length).coerceAtMost(nextText.length)
    return nextText to nextCaret
}

/**
 * Case-insensitive fuzzy score: 0 means no match, higher is better. Exact matches rank above
 * prefix matches, which rank above word-boundary substrings, plain substrings and finally ordered
 * subsequences. Shorter targets win ties.
 */
fun scoreFuzzy(query: String, target: String): Int {
    val q = query.trim().lowercase(Locale.ROOT)
    val t = target.lowercase(Locale.ROOT)
    return when {
        q.isEmpty() || t.isEmpty() || q.length > t.length -> 0
        t == q -> EXACT_SCORE
        else -> {
            val index = t.indexOf(q)
            if (index >= 0) substringScore(target, t.length, index) else subsequenceScore(t, q)
        }
    }
}

private const val EXACT_SCORE = 3000
private const val PREFIX_SCORE = 2500
private const val BOUNDARY_SCORE = 2000
private const val SUBSTRING_SCORE = 1500
private const val SUBSEQUENCE_SCORE = 500
private const val MAX_LENGTH_PENALTY = 200
private const val WORD_BOUNDARY_CHARS = "/\\_-.: ("
private const val WORD_BOUNDARY_BONUS = 10
private const val CONSECUTIVE_BONUS = 20
private const val GAP_PENALTY = 4
private const val SUBSEQUENCE_LENGTH_PENALTY = 100

private fun substringScore(rawTarget: String, targetLength: Int, index: Int): Int {
    val penalty = minOf(targetLength, MAX_LENGTH_PENALTY)
    return when {
        index == 0 -> PREFIX_SCORE - penalty
        isWordBoundary(rawTarget, index) -> BOUNDARY_SCORE - penalty
        else -> SUBSTRING_SCORE - penalty
    }
}

private fun isWordBoundary(target: String, index: Int): Boolean {
    if (index <= 0) return true
    val prev = target[index - 1]
    if (prev in WORD_BOUNDARY_CHARS) return true
    val current = target[index]
    return prev.isLowerCase() && current.isUpperCase()
}

private fun subsequenceScore(targetLower: String, queryLower: String): Int {
    var queryIndex = 0
    var lastMatch = -1
    var score = SUBSEQUENCE_SCORE
    for (index in targetLower.indices) {
        val matched = queryIndex < queryLower.length && targetLower[index] == queryLower[queryIndex]
        if (matched) {
            if (lastMatch == index - 1) score += CONSECUTIVE_BONUS
            if (lastMatch >= 0 && index - lastMatch > 1) {
                score -= (index - lastMatch - 1) * GAP_PENALTY
            }
            if (index == 0 || isWordBoundary(targetLower, index)) score += WORD_BOUNDARY_BONUS
            lastMatch = index
            queryIndex += 1
        }
    }
    if (queryIndex < queryLower.length) return 0
    val lengthPenalty = minOf(targetLower.length, SUBSEQUENCE_LENGTH_PENALTY)
    return (score - lengthPenalty).coerceIn(1, 999)
}

/**
 * Filters and ranks models for a picker query. Searches name (label), id, family, familyLabel and
 * the provider prefix of the id; an empty query keeps the original order.
 */
fun filterAndRankModels(models: List<ProviderModel>, query: String): List<ProviderModel> {
    val q = query.trim()
    if (q.isEmpty()) return models
    return models
        .mapNotNull { model ->
            val score = bestModelScore(model, q)
            if (score > 0) model to score else null
        }
        .sortedByDescending { it.second }
        .map { it.first }
}

private fun bestModelScore(model: ProviderModel, query: String): Int {
    val scores = listOf(
        scoreFuzzy(query, model.label) * 2,
        scoreFuzzy(query, model.id) * 2,
        scoreFuzzy(query, model.family),
        scoreFuzzy(query, model.familyLabel),
        scoreFuzzy(query, modelProviderKey(model)),
    )
    return scores.maxOrNull() ?: 0
}

private fun modelProviderKey(model: ProviderModel): String {
    val id = model.id.trim()
    val slash = id.indexOf('/')
    return if (slash > 0) id.substring(0, slash) else ""
}

private val DEFAULT_THINKING_LEVELS = listOf("auto", "off", "low", "medium", "high", "max")

/**
 * Thinking levels offered for [model]: its own [ProviderModel.reasoningLevels] when non-empty,
 * empty when the model's `reasoning_mode` is `none`, otherwise the default level list.
 */
fun effectiveThinkingLevels(model: ProviderModel?): List<String> {
    val levels = model?.reasoningLevels.orEmpty()
    if (levels.isNotEmpty()) return levels
    if (model?.reasoningMode == "none") return emptyList()
    return DEFAULT_THINKING_LEVELS
}
