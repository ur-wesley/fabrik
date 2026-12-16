package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.protocol.QuestionField
import io.w4y.fabrik.core.protocol.QuestionRequest
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * Serializes a [QuestionRequest] answer into the JSON object the server expects:
 * single-choice and free-text fields become strings, multi-choice fields become string arrays.
 * Hidden fields and fields whose `when` conditions are not met are omitted.
 */
fun buildQuestionAnswerJson(
    question: QuestionRequest,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): String {
    val payload = buildJsonObject {
        for (field in question.fields) {
            if (!isQuestionFieldVisible(field, selections, textInputs)) continue
            val value = resolveQuestionValue(field, selections, textInputs)
            if (field.required || isQuestionValueProvided(value)) {
                put(field.key, value)
            }
        }
    }
    return payload.toString()
}

/** True when [field] has multiple-choice semantics. */
fun isQuestionFieldMultiSelect(field: QuestionField): Boolean = hasQuestionChoices(field) &&
    (field.type.lowercase().contains("multi") || field.type.equals("checkbox", ignoreCase = true))

/** True when [field] presents a fixed set of options instead of free text. */
fun hasQuestionChoices(field: QuestionField): Boolean = field.options.isNotEmpty()

/** True when [field] should be shown and serialized for the current partial answers. */
fun isQuestionFieldVisible(
    field: QuestionField,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): Boolean {
    if (field.hidden) return false
    return field.whenCondition.all { rule -> conditionMatches(rule.op, rule.key, rule.value, selections, textInputs) }
}

/** True when every visible required field has an answer. */
fun isQuestionReady(
    question: QuestionRequest,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): Boolean = question.fields
    .filter { isQuestionFieldVisible(it, selections, textInputs) && it.required }
    .all { field -> isQuestionValueProvided(resolveQuestionValue(field, selections, textInputs)) }

private fun conditionMatches(
    op: String,
    key: String,
    expected: JsonElement?,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): Boolean {
    val actual = resolvedScalar(key, selections, textInputs)
    val expectedText = when (expected) {
        null -> ""
        is JsonPrimitive -> expected.content
        else -> expected.toString()
    }
    return when (op.lowercase()) {
        "eq" -> actual == expectedText
        "neq" -> actual != expectedText
        else -> true
    }
}

private fun resolvedScalar(
    key: String,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): String {
    val chosen = selections[key]?.firstOrNull().orEmpty()
    if (chosen.isNotBlank()) return chosen
    return textInputs[key]?.trim().orEmpty()
}

private fun resolveQuestionValue(
    field: QuestionField,
    selections: Map<String, Set<String>>,
    textInputs: Map<String, String>,
): JsonElement {
    if (isQuestionFieldMultiSelect(field)) {
        return JsonArray(selectedValues(field, selections).map { JsonPrimitive(it) })
    }
    if (hasQuestionChoices(field)) {
        val chosen = selectedValues(field, selections).firstOrNull()
            ?: textInputs[field.key]?.trim()?.takeIf { it.isNotEmpty() }
            ?: ""
        return JsonPrimitive(chosen)
    }
    return JsonPrimitive(textInputs[field.key]?.trim().orEmpty())
}

private fun selectedValues(field: QuestionField, selections: Map<String, Set<String>>): List<String> {
    val chosen = selections[field.key].orEmpty()
    if (chosen.isEmpty()) return emptyList()
    val ordered = field.options.map { it.value }.filter { it in chosen }
    val extras = chosen.filter { value -> field.options.none { it.value == value } }.sorted()
    return ordered + extras
}

private fun isQuestionValueProvided(value: JsonElement): Boolean = when (value) {
    is JsonArray -> value.isNotEmpty()
    is JsonPrimitive -> value.content.isNotBlank()
    else -> true
}
