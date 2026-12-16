package io.w4y.fabrik.core.designsystem.markdown

import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.SuggestedAction
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

/** Markdown with special action fences removed plus the actions they described. */
data class StrippedMarkdown(
    val cleanMarkdown: String,
    val extractedActions: List<SuggestedAction>,
)

private val ACTION_FENCE = Regex(
    """```(actions|suggestions|handoff)[ \t]*\r?\n([\s\S]*?)```""",
    RegexOption.IGNORE_CASE,
)
private val STRICT_JSON_ACTIONS_FENCE = Regex(
    """```(?:json|text)[ \t]*\r?\n([ \t]*\[[\s\S]*?\])\s*\r?\n```""",
    RegexOption.IGNORE_CASE,
)
private val LINE_LIST_MARKER = Regex("""^(?:[-*+]|\d+[.)])\s+""")
private val INLINE_EMPHASIS = Regex("""\*\*([^*]+)\*\*|\*([^*]+)\*""")
private val INLINE_CODE = Regex("""`([^`]+)`""")
private val INLINE_LINK = Regex("""\[([^\]]+)]\([^)]+\)""")
private val WHITESPACE = Regex("""\s+""")

private const val MAX_LABEL_CHARS = 56
private const val MAX_SUGGESTED_ACTIONS = 5

private val ALLOWED_KINDS = setOf("send", "draft", "slash", "confirm", "action")

/**
 * Removes special fenced action blocks (`actions`, `suggestions`, `handoff`) from a reply and
 * returns the actions they described. Closed fences are always removed so raw JSON never clutters
 * the transcript; unclosed fences are left in place so streaming text is not lost.
 */
@Suppress("ReturnCount")
fun stripSuggestedActionFences(markdown: String): StrippedMarkdown {
    if (markdown.isBlank()) return StrippedMarkdown(markdown, emptyList())
    val normalized = markdown.replace("\r\n", "\n").replace('\r', '\n')
    val actions = ArrayList<SuggestedAction>()
    var cleaned = ACTION_FENCE.replace(normalized) { match ->
        val fenceKind = match.groupValues[1].lowercase(Locale.ROOT)
        val body = match.groupValues[2]
        if (fenceKind == "handoff") {
            parseHandoffAction(body)?.let(actions::add)
        } else {
            actions.addAll(parseFencedActions(body, actions.size))
        }
        ""
    }
    cleaned = STRICT_JSON_ACTIONS_FENCE.replace(cleaned) { match ->
        val parsed = parseStrictJsonActions(match.groupValues[1], actions.size)
        if (parsed.isEmpty()) {
            match.value
        } else {
            actions.addAll(parsed)
            ""
        }
    }
    val tidy = cleaned.replace(Regex("""\n{3,}"""), "\n\n").trimEnd()
    return StrippedMarkdown(tidy, deduplicateActions(actions))
}

private fun parseHandoffAction(raw: String): SuggestedAction? {
    val trimmed = raw.trim()
    if (!trimmed.startsWith("{")) return null
    val obj = runCatching { FabrikJson.parseToJsonElement(trimmed) as? JsonObject }.getOrNull() ?: return null
    val agent = jsonString(obj, "agent").trim().lowercase(Locale.ROOT)
    if (agent.isEmpty()) return null
    val reason = jsonString(obj, "reason").trim()
    val label = reason.ifEmpty { "Handoff to $agent" }
    return SuggestedAction(
        id = "handoff-$agent",
        label = truncateLabel(label),
        prompt = reason.ifEmpty { "Hand off to $agent" },
        kind = "action",
        action = "handoff",
        target = agent,
    )
}

@Suppress("ReturnCount")
private fun parseFencedActions(raw: String, startIndex: Int): List<SuggestedAction> {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return emptyList()
    if (trimmed.startsWith("{")) {
        val obj = runCatching { FabrikJson.parseToJsonElement(trimmed) as? JsonObject }.getOrNull()
            ?: return emptyList()
        val nested = obj["actions"] as? JsonArray ?: return emptyList()
        return parseJsonActionArray(nested, startIndex)
    }
    if (trimmed.startsWith("[")) {
        val array = runCatching { FabrikJson.parseToJsonElement(trimmed) as? JsonArray }.getOrNull()
            ?: return emptyList()
        return parseJsonActionArray(array, startIndex)
    }
    return parseActionLines(trimmed, startIndex)
}

private fun parseJsonActionArray(array: JsonArray, startIndex: Int): List<SuggestedAction> {
    val out = ArrayList<SuggestedAction>()
    array.forEachIndexed { offset, element ->
        parseJsonActionElement(element, startIndex + offset)?.let(out::add)
    }
    return out
}

private fun parseJsonActionElement(element: JsonElement, index: Int): SuggestedAction? {
    if (element is JsonPrimitive) {
        val text = element.contentOrNull.orEmpty()
        return normalizeAction(
            id = "",
            label = text,
            prompt = text,
            kind = "",
            action = "",
            target = "",
            fallbackIndex = index,
        )
    }
    if (element !is JsonObject) return null
    return normalizeAction(
        id = jsonString(element, "id"),
        label = jsonString(element, "label"),
        prompt = jsonString(element, "prompt"),
        kind = jsonString(element, "kind"),
        action = jsonString(element, "action"),
        target = jsonString(element, "target"),
        fallbackIndex = index,
    )
}

@Suppress("ReturnCount")
private fun parseStrictJsonActions(raw: String, startIndex: Int): List<SuggestedAction> {
    val array = runCatching { FabrikJson.parseToJsonElement(raw.trim()) as? JsonArray }.getOrNull()
        ?: return emptyList()
    if (array.isEmpty()) return emptyList()
    val out = ArrayList<SuggestedAction>()
    array.forEachIndexed { offset, element ->
        if (element !is JsonObject) return emptyList()
        val label = element["label"] as? JsonPrimitive ?: return emptyList()
        val prompt = element["prompt"] as? JsonPrimitive ?: return emptyList()
        val labelText = label.contentOrNull ?: return emptyList()
        val promptText = prompt.contentOrNull ?: return emptyList()
        val action = normalizeAction(
            id = jsonString(element, "id"),
            label = labelText,
            prompt = promptText,
            kind = jsonString(element, "kind"),
            action = jsonString(element, "action"),
            target = jsonString(element, "target"),
            fallbackIndex = startIndex + offset,
        ) ?: return emptyList()
        out.add(action)
    }
    return out
}

private fun parseActionLines(raw: String, startIndex: Int): List<SuggestedAction> {
    val out = ArrayList<SuggestedAction>()
    for (line in raw.split('\n')) {
        val cleanedLine = LINE_LIST_MARKER.replace(line.trim(), "").trim()
        if (cleanedLine.isEmpty()) continue
        val pipeIndex = cleanedLine.indexOf('|')
        val action = if (pipeIndex > 0) {
            val label = cleanInlineMarkdown(cleanedLine.substring(0, pipeIndex))
            val prompt = cleanInlineMarkdown(cleanedLine.substring(pipeIndex + 1))
            normalizeAction("", label, prompt, "", "", "", startIndex + out.size)
        } else {
            val text = cleanInlineMarkdown(cleanedLine)
            normalizeAction("", text, text, "", "", "", startIndex + out.size)
        }
        action?.let(out::add)
    }
    return out
}

@Suppress("LongParameterList")
private fun normalizeAction(
    id: String,
    label: String,
    prompt: String,
    kind: String,
    action: String,
    target: String,
    fallbackIndex: Int,
): SuggestedAction? {
    val rawPrompt = prompt.trim()
    val rawLabel = label.trim()
    val finalPrompt = rawPrompt.ifEmpty { rawLabel }
    if (finalPrompt.isEmpty()) return null
    val finalLabel = rawLabel.ifEmpty { truncateLabel(finalPrompt) }
    val normalizedKind = when {
        kind.trim().lowercase(Locale.ROOT) in ALLOWED_KINDS -> kind.trim().lowercase(Locale.ROOT)
        finalPrompt.startsWith("/") -> "slash"
        action.isNotBlank() -> "action"
        else -> "send"
    }
    return SuggestedAction(
        id = id.trim().ifEmpty { "md-$fallbackIndex" },
        label = truncateLabel(finalLabel),
        prompt = finalPrompt,
        kind = normalizedKind,
        action = action.trim(),
        target = target.trim(),
    )
}

private fun cleanInlineMarkdown(raw: String): String {
    val withoutEmphasis = INLINE_EMPHASIS.replace(raw) { match ->
        match.groupValues[1].ifEmpty { match.groupValues[2] }
    }
    val withoutCode = INLINE_CODE.replace(withoutEmphasis, "$1")
    val withoutLinks = INLINE_LINK.replace(withoutCode, "$1")
    return WHITESPACE.replace(withoutLinks.trim(), " ")
}

private fun truncateLabel(text: String): String {
    if (text.length <= MAX_LABEL_CHARS) return text
    return text.take(MAX_LABEL_CHARS - 1).trimEnd() + "…"
}

private fun deduplicateActions(actions: List<SuggestedAction>): List<SuggestedAction> {
    val seen = HashSet<String>()
    return actions.asSequence()
        .filter { action ->
            val key = action.prompt.trim().lowercase(Locale.ROOT)
            key.isNotEmpty() && seen.add(key)
        }
        .take(MAX_SUGGESTED_ACTIONS)
        .toList()
}

private fun jsonString(obj: JsonObject, key: String): String =
    (obj[key] as? JsonPrimitive)?.contentOrNull.orEmpty()
