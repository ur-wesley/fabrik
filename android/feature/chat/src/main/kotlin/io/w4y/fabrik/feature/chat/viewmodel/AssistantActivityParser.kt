package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.CompactionNotice
import io.w4y.fabrik.core.chat.model.ToolStepState
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.SuggestedAction
import io.w4y.fabrik.core.protocol.TodoItem
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject

/** Display-ready pieces folded from a persisted assistant message's activity patches. */
data class AssistantActivityParts(
    val thinking: String = "",
    val toolSteps: List<ToolStepState> = emptyList(),
    val todos: List<TodoItem> = emptyList(),
    val htmlRenders: List<HTMLRenderRef> = emptyList(),
    val suggestedActions: List<SuggestedAction> = emptyList(),
    val compaction: CompactionNotice? = null,
    val body: String = "",
)

/**
 * Reconstructs thinking text, tool steps, todos, inline renders, suggested actions and compaction
 * markers from a persisted [ChatMessage]'s `activity_json` (or `patch_json` as a fallback),
 * falling back to the stored body.
 */
@Suppress("CyclomaticComplexMethod")
fun parseAssistantActivity(message: ChatMessage): AssistantActivityParts {
    val events = parsePatchEvents(message.activityJson).ifEmpty { parsePatchEvents(message.patchJson) }
    if (events.isEmpty()) return AssistantActivityParts(body = message.body)
    var thinking = ""
    val toolSteps = mutableListOf<ToolStepState>()
    val htmlRenders = mutableListOf<HTMLRenderRef>()
    val suggestedActions = mutableListOf<SuggestedAction>()
    var compaction: CompactionNotice? = null
    var todos: List<TodoItem> = emptyList()
    val streamedText = StringBuilder()
    for (event in events) {
        when (event.kind) {
            "text" -> streamedText.append(event.reply)
            "thinking" -> thinking += event.detail.ifEmpty { event.reply }
            "tool_start", "tool_end" -> upsertToolStep(toolSteps, event)
            "todos" -> if (event.todos.isNotEmpty()) todos = event.todos
            "html_render" -> appendHtmlRender(htmlRenders, event.htmlRender)
            "suggested_actions" -> appendSuggestedActions(suggestedActions, event.suggestedActions)
            "compaction" -> compaction = compactionNotice(event)
        }
    }
    return AssistantActivityParts(
        thinking = thinking,
        toolSteps = toolSteps.toList(),
        todos = todos,
        htmlRenders = htmlRenders.toList(),
        suggestedActions = suggestedActions.toList(),
        compaction = compaction,
        body = streamedText.toString().ifBlank { message.body },
    )
}

private fun appendHtmlRender(out: MutableList<HTMLRenderRef>, ref: HTMLRenderRef?) {
    if (ref == null || ref.id.isBlank()) return
    if (out.any { it.id == ref.id }) return
    out.add(ref)
}

private fun appendSuggestedActions(out: MutableList<SuggestedAction>, actions: List<SuggestedAction>) {
    val seen = out.mapTo(mutableSetOf()) { it.key() }
    for (action in actions) {
        if (out.size >= MAX_SUGGESTED_ACTIONS) break
        val key = action.key()
        if (key.isNotEmpty() && seen.add(key)) out.add(action)
    }
}

private fun SuggestedAction.key(): String =
    prompt.ifBlank { label }.trim().lowercase(Locale.ROOT)

private fun compactionNotice(event: PatchEvent): CompactionNotice {
    val status = event.status.trim().lowercase(Locale.ROOT)
    val running = status == "running" || status == "in_progress" || status == "compacting"
    val label = event.title.trim().ifEmpty {
        if (running) "Compacting context…" else "Context compacted"
    }
    return CompactionNotice(label = label, detail = event.detail.trim(), running = running)
}

private fun parsePatchEvents(raw: String?): List<PatchEvent> {
    val text = raw?.trim().orEmpty()
    if (text.isEmpty() || text == "null" || text == "[]") return emptyList()
    val root = try {
        FabrikJson.parseToJsonElement(text)
    } catch (_: IllegalArgumentException) {
        return emptyList()
    }
    return when (root) {
        is JsonArray -> root.mapNotNull { decodePatch(it) }
        is JsonObject -> listOfNotNull(decodePatch(root))
        else -> emptyList()
    }
}

private fun decodePatch(element: JsonElement): PatchEvent? = try {
    FabrikJson.decodeFromJsonElement(PatchEvent.serializer(), element)
} catch (_: IllegalArgumentException) {
    null
}

private fun upsertToolStep(steps: MutableList<ToolStepState>, patch: PatchEvent) {
    val fallbackKey = "tool:${patch.tool}:${patch.title}:${patch.locations.firstOrNull()?.path.orEmpty()}"
    val key = patch.taskId.ifEmpty { fallbackKey }
    val index = steps.indexOfFirst { it.id == key || (patch.taskId.isNotEmpty() && it.taskId == patch.taskId) }
    val existing = steps.getOrNull(index)
    val status = patch.status.ifEmpty { if (patch.kind == "tool_end") "done" else "running" }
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
    if (index >= 0) {
        steps[index] = merged
    } else {
        steps.add(merged)
    }
}

private const val MAX_SUGGESTED_ACTIONS = 5
