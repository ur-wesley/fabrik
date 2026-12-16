package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.AGENT_MODE_OPTIONS
import io.w4y.fabrik.core.protocol.AgentModeOption
import io.w4y.fabrik.core.protocol.ProviderModel
import java.util.Locale
import kotlin.math.roundToLong

/** Default context window assumed when a model does not advertise one. */
const val DEFAULT_CONTEXT_WINDOW: Int = 200_000

/** Draft length above which the composer shows a token estimate. */
const val DRAFT_TOKEN_ESTIMATE_THRESHOLD: Int = 4_000

private const val CHARS_PER_TOKEN = 4
private const val WARNING_CONTEXT_PERCENT = 70
private const val ERROR_CONTEXT_PERCENT = 85
private const val MILLION = 1_000_000
private const val THOUSAND = 1_000

/** Returns the agent option matching [agent] by id, or null when unknown. */
fun agentModeOption(agent: String): AgentModeOption? {
    val normalized = agent.trim().lowercase(Locale.ROOT)
    return AGENT_MODE_OPTIONS.firstOrNull { it.id == normalized }
}

/** Display label for a session's agent mode (e.g. Chat, Discuss, Plan, Build). */
fun agentModeLabel(agent: String): String {
    agentModeOption(agent)?.let { return it.label }
    val trimmed = agent.trim()
    if (trimmed.isEmpty()) return AGENT_MODE_OPTIONS.first().label
    return trimmed.replaceFirstChar { it.uppercase(Locale.ROOT) }
}

/** Resolves the context window for [model], falling back to the 200k default. */
fun contextWindowFor(model: ProviderModel?): Int =
    model?.contextWindow?.takeIf { it > 0 } ?: DEFAULT_CONTEXT_WINDOW

/** Percentage of the context window in use, clamped to 0..100. */
fun contextUsagePercent(lastContextTokens: Int, contextWindow: Int): Int {
    if (lastContextTokens <= 0 || contextWindow <= 0) return 0
    val percent = (lastContextTokens.toLong() * 100L) / contextWindow.toLong()
    return percent.coerceIn(0L, 100L).toInt()
}

/** Tone for the context badge: warning from 70%, error from 85%. */
fun contextUsageTone(percent: Int): StatusTone = when {
    percent >= ERROR_CONTEXT_PERCENT -> StatusTone.DANGER
    percent >= WARNING_CONTEXT_PERCENT -> StatusTone.WARNING
    else -> StatusTone.NEUTRAL
}

/** Compact token count such as `950`, `12.4k` or `1.2M`. */
fun formatTokenCount(tokens: Int): String {
    val safe = tokens.coerceAtLeast(0)
    return when {
        safe >= MILLION -> trimDecimal(safe / MILLION.toDouble()) + "M"
        safe >= THOUSAND -> trimDecimal(safe / THOUSAND.toDouble()) + "k"
        else -> safe.toString()
    }
}

/** Formats a USD cost with two decimals, e.g. `$0.00`. */
fun formatCostUsd(costUsd: Double): String {
    val safe = if (costUsd.isFinite()) costUsd.coerceAtLeast(0.0) else 0.0
    return "\$" + String.format(Locale.US, "%.2f", safe)
}

/** Rough token estimate for a draft (about four characters per token). */
fun estimateDraftTokens(draft: String): Int {
    if (draft.isEmpty()) return 0
    return ((draft.length + CHARS_PER_TOKEN - 1) / CHARS_PER_TOKEN).coerceAtLeast(1)
}

/** Subtle `~N tok` estimate shown next to the actions for very long drafts. */
fun draftTokenEstimateLabel(draft: String): String? =
    if (draft.length > DRAFT_TOKEN_ESTIMATE_THRESHOLD) "~${estimateDraftTokens(draft)} tok" else null

/** True when the draft has the leading `/ask ` answer-only prefix. */
fun isAnswerOnlyDraft(draft: String): Boolean = draft.startsWith("/ask ")

/** Adds or removes the leading `/ask ` prefix on [draft]. */
fun toggleAnswerOnlyPrefix(draft: String, enabled: Boolean): String {
    val prefix = "/ask "
    return when {
        enabled && draft.startsWith(prefix) -> draft
        enabled -> prefix + draft.trimStart()
        else -> draft.removePrefix(prefix)
    }
}

/** Human-readable byte size such as `12 B`, `3.4 KB` or `1.2 MB`. */
fun formatAttachmentSize(bytes: Long): String {
    val safe = bytes.coerceAtLeast(0L)
    return when {
        safe >= 1024L * 1024L -> String.format(Locale.US, "%.1f MB", safe / (1024.0 * 1024.0))
        safe >= 1024L -> String.format(Locale.US, "%.1f KB", safe / 1024.0)
        else -> "$safe B"
    }
}

/** True when the composer can submit (Send or Save), considering attachments and queued edits. */
fun composerCanSend(
    canChat: Boolean,
    draft: String,
    attachmentsCount: Int,
    editingQueued: Boolean,
    thread: ThreadState,
): Boolean {
    if (!canChat) return false
    if (editingQueued) return thread.sendState == SendState.Idle && draft.isNotBlank()
    val hasContent = draft.isNotBlank() || attachmentsCount > 0
    return hasContent && thread.sendState == SendState.Idle && thread.liveTurn?.isDone != false
}

/** True when the draft (or attachments) can be queued behind the running turn. */
fun composerCanQueue(
    canChat: Boolean,
    draft: String,
    attachmentsCount: Int,
    editingQueued: Boolean,
    thread: ThreadState,
): Boolean {
    if (!canChat || editingQueued) return false
    val hasContent = draft.isNotBlank() || attachmentsCount > 0
    val sendReady = thread.sendState == SendState.Idle || thread.sendState is SendState.Sending
    return hasContent && thread.liveTurn?.isDone == false && sendReady
}

/** True when a direct Steer button should be offered for the current draft. */
fun composerCanSteerDirect(
    canChat: Boolean,
    draft: String,
    attachmentsCount: Int,
    editingQueued: Boolean,
    thread: ThreadState,
): Boolean = canChat &&
    !editingQueued &&
    draft.isNotBlank() &&
    attachmentsCount == 0 &&
    thread.canSteer &&
    thread.liveTurn?.isDone == false

private fun trimDecimal(value: Double): String {
    val tenths = (value * 10.0).roundToLong()
    val whole = tenths / 10L
    val fraction = tenths % 10L
    return if (fraction == 0L) whole.toString() else "$whole.$fraction"
}
