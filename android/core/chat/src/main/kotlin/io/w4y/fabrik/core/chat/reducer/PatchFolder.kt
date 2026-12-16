package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.CompactionNotice
import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.ToolStepState
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.SuggestedAction
import java.util.Locale

/** Accumulated result of folding patches into a live turn plus its pending prompts. */
internal data class FoldResult(
    val liveTurn: LiveTurnState,
    val permissions: List<PermissionRequest>,
    val questions: List<QuestionRequest>,
)

/** Pure patch folding rules shared by live event handling and active-turn snapshot replay. */
internal object PatchFolder {
    fun fold(result: FoldResult, patch: PatchEvent): FoldResult = when (patch.kind) {
        "text" -> result.copy(
            liveTurn = result.liveTurn.copy(streamingText = result.liveTurn.streamingText + patch.reply),
        )

        "thinking" -> {
            val chunk = patch.detail.ifEmpty { patch.reply }
            result.copy(liveTurn = result.liveTurn.copy(thinkingText = result.liveTurn.thinkingText + chunk))
        }

        "tool_start", "tool_end" -> result.copy(
            liveTurn = result.liveTurn.copy(toolSteps = upsertToolStep(result.liveTurn.toolSteps, patch)),
        )

        "todos" -> result.copy(liveTurn = result.liveTurn.copy(todos = patch.todos))
        "html_render" -> {
            val refs = appendHtmlRender(result.liveTurn.htmlRenders, patch.htmlRender)
            result.copy(liveTurn = result.liveTurn.copy(htmlRenders = refs))
        }

        "suggested_actions" -> {
            val actions = appendSuggestedActions(result.liveTurn.suggestedActions, patch.suggestedActions)
            result.copy(liveTurn = result.liveTurn.copy(suggestedActions = actions))
        }

        "compaction" -> result.copy(
            liveTurn = result.liveTurn.copy(compaction = compactionNotice(patch)),
        )

        "permission" -> result.copy(permissions = applyPermission(result.permissions, patch))
        "question" -> result.copy(questions = applyQuestion(result.questions, patch))
        "error" -> {
            val message = patch.detail.ifEmpty { patch.title }
            val inline = message.ifEmpty { result.liveTurn.inlineError }
            result.copy(liveTurn = result.liveTurn.copy(inlineError = inline))
        }

        // activity, focus and unknown future kinds advance the index without changing the visible turn.
        else -> result
    }

    /**
     * Rebuilds a live turn from a server snapshot. The final [LiveTurnState.lastIndex] is always the
     * snapshot's `last_index`, never the event count.
     */
    fun replayTurn(turn: ActiveChatTurn): FoldResult {
        var result = FoldResult(
            liveTurn = LiveTurnState(
                turnId = turn.turnId,
                lastIndex = turn.lastIndex,
                startedAt = turn.startedAt.ifEmpty { null },
            ),
            permissions = emptyList(),
            questions = emptyList(),
        )
        for (patch in turn.events) {
            result = fold(result, patch)
        }
        return result.copy(liveTurn = result.liveTurn.copy(lastIndex = turn.lastIndex))
    }

    private fun appendHtmlRender(
        existing: List<HTMLRenderRef>,
        ref: HTMLRenderRef?,
    ): List<HTMLRenderRef> {
        if (ref == null || ref.id.isBlank()) return existing
        if (existing.any { it.id == ref.id }) return existing
        return existing + ref
    }

    @Suppress("LoopWithTooManyJumpStatements")
    private fun appendSuggestedActions(
        existing: List<SuggestedAction>,
        actions: List<SuggestedAction>,
    ): List<SuggestedAction> {
        val out = existing.toMutableList()
        val seen = existing.mapTo(mutableSetOf()) { actionDedupeKey(it) }
        for (action in actions) {
            if (out.size >= MAX_SUGGESTED_ACTIONS) break
            val key = actionDedupeKey(action)
            if (key.isNotEmpty() && seen.add(key)) out.add(action)
        }
        return out
    }

    private fun actionDedupeKey(action: SuggestedAction): String =
        (action.prompt.ifBlank { action.label }).trim().lowercase(Locale.ROOT)

    private fun compactionNotice(patch: PatchEvent): CompactionNotice {
        val status = patch.status.trim().lowercase(Locale.ROOT)
        val running = status == "running" || status == "in_progress" || status == "compacting"
        val label = patch.title.trim().ifEmpty {
            if (running) "Compacting context…" else "Context compacted"
        }
        return CompactionNotice(label = label, detail = patch.detail.trim(), running = running)
    }

    private fun applyPermission(pending: List<PermissionRequest>, patch: PatchEvent): List<PermissionRequest> {
        val request = patch.permission
        if (patch.status == "pending" && request != null) {
            return pending.filterNot { it.id == request.id } + request
        }
        val id = request?.id?.ifEmpty { patch.taskId } ?: patch.taskId
        if (id.isEmpty()) return pending
        return pending.filterNot { it.id == id || (patch.taskId.isNotEmpty() && it.id == patch.taskId) }
    }

    private fun applyQuestion(pending: List<QuestionRequest>, patch: PatchEvent): List<QuestionRequest> {
        val request = patch.question
        if (patch.status == "pending" && request != null) {
            return pending.filterNot { it.id == request.id } + request
        }
        val id = request?.id?.ifEmpty { patch.taskId } ?: patch.taskId
        if (id.isEmpty()) return pending
        return pending.filterNot { it.id == id || (patch.taskId.isNotEmpty() && it.id == patch.taskId) }
    }

    private fun upsertToolStep(steps: List<ToolStepState>, patch: PatchEvent): List<ToolStepState> {
        val fallbackKey = "tool:${patch.tool}:${patch.title}:${patch.locations.firstOrNull()?.path.orEmpty()}"
        val key = patch.taskId.ifEmpty { fallbackKey }
        val matchIndex = findToolStepIndex(steps, patch, key)
        val existing = steps.getOrNull(matchIndex)
        val status = patch.status.ifEmpty {
            when (patch.kind) {
                "tool_end" -> "done"
                "error" -> "error"
                else -> "running"
            }
        }
        val merged = ToolStepState(
            id = existing?.id ?: key,
            taskId = patch.taskId.ifEmpty { existing?.taskId.orEmpty() }.ifEmpty { null },
            tool = patch.tool.ifEmpty { existing?.tool.orEmpty() },
            toolKind = patch.toolKind.ifEmpty { existing?.toolKind.orEmpty() },
            title = patch.title.ifEmpty { existing?.title.orEmpty() },
            status = status,
            detail = patch.detail.ifEmpty { existing?.detail },
            edit = patch.edit ?: existing?.edit,
            exec = patch.exec ?: existing?.exec,
            locations = patch.locations.ifEmpty { existing?.locations.orEmpty() },
        )
        return if (matchIndex >= 0) {
            steps.toMutableList().also { it[matchIndex] = merged }
        } else {
            steps + merged
        }
    }

    private fun findToolStepIndex(steps: List<ToolStepState>, patch: PatchEvent, key: String): Int {
        if (patch.taskId.isNotEmpty()) {
            val byTask = steps.indexOfFirst { it.taskId == patch.taskId || it.id == patch.taskId }
            if (byTask >= 0) return byTask
        }
        val byKey = steps.indexOfFirst { it.id == key }
        if (byKey >= 0 || patch.kind != "tool_end") return byKey
        return steps.indexOfLast { it.taskId == null && it.tool == patch.tool && it.status == "running" }
    }

    private const val MAX_SUGGESTED_ACTIONS = 5
}
