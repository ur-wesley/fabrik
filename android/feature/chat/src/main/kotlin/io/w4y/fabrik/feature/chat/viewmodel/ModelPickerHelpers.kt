package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.filterAndRankModels
import kotlin.math.roundToInt

private const val MILLION = 1_000_000
private const val THOUSAND = 1_000
private const val THOUSAND_ROUNDING = 500

/** Stable key identifying one provider model in the favorites store (`<provider>:<modelId>`). */
fun modelFavoriteKey(provider: String, modelId: String): String = "$provider:$modelId"

/** Filter scope in the model picker: all models, favorites only, or one provider. */
sealed interface ModelPickerScope {
    /** Every loaded model across providers. */
    data object All : ModelPickerScope

    /** Only models pinned as favorites. */
    data object Favorites : ModelPickerScope

    /** Only models of one provider. */
    data class Provider(val provider: String) : ModelPickerScope
}

/** One model row together with the provider it belongs to. */
data class PickerModelEntry(val provider: String, val model: ProviderModel) {
    /** Favorites key of this row. */
    val favoriteKey: String
        get() = modelFavoriteKey(provider, model.id)
}

/** Filtered, ranked picker models plus the live shown / total counter values. */
data class ModelPickerResult(
    val entries: List<PickerModelEntry>,
    val shownCount: Int,
    val totalCount: Int,
)

/** Provider tabs offered in the model picker: enabled providers first, else every known provider. */
fun pickerProviderTabs(state: ChatWorkspaceState): List<String> {
    val enabled = state.providers.filter { it.enabled }.map { it.provider }.filter { it.isNotBlank() }
    if (enabled.isNotEmpty()) return enabled.distinct()
    return (state.providers.map { it.provider } + state.modelsByProvider.keys)
        .filter { it.isNotBlank() }
        .distinct()
}

/** Loaded models of [provider], falling back to the discovery snapshot models. */
fun pickerModelsForProvider(state: ChatWorkspaceState, provider: String): List<ProviderModel> =
    state.modelsByProvider[provider].orEmpty()
        .ifEmpty { state.providers.firstOrNull { it.provider == provider }?.availableModels.orEmpty() }
        .distinctBy { it.id }

/** Every model row across all known providers. */
fun allPickerModels(state: ChatWorkspaceState): List<PickerModelEntry> {
    val names = (state.providers.map { it.provider } + state.modelsByProvider.keys)
        .filter { it.isNotBlank() }
        .distinct()
    return names.flatMap { provider ->
        pickerModelsForProvider(state, provider).map { PickerModelEntry(provider, it) }
    }
}

/**
 * Applies [scope] and then ranks the models matching [query] through
 * [filterAndRankModels], reporting the live shown / total count for the scope.
 */
fun filterPickerModels(
    entries: List<PickerModelEntry>,
    scope: ModelPickerScope,
    query: String,
    favorites: Set<String>,
): ModelPickerResult {
    val scoped = when (scope) {
        ModelPickerScope.All -> entries
        ModelPickerScope.Favorites -> entries.filter { it.favoriteKey in favorites }
        is ModelPickerScope.Provider -> entries.filter { it.provider == scope.provider }
    }
    if (query.isBlank()) {
        return ModelPickerResult(scoped, scoped.size, scoped.size)
    }
    val ranked = filterAndRankModels(scoped.map { it.model }, query)
    val rankByModel = ranked.withIndex().associate { (index, model) -> model to index }
    val shown = scoped
        .filter { it.model in rankByModel }
        .sortedBy { rankByModel.getValue(it.model) }
    return ModelPickerResult(shown, shown.size, scoped.size)
}

/** Compact context window badge such as `200k` or `1.5M`, or null when unknown. */
fun formatContextWindowBadge(contextWindow: Int): String? {
    if (contextWindow <= 0) return null
    return when {
        contextWindow >= MILLION -> trimContextDecimal(contextWindow / MILLION.toDouble()) + "M"
        else -> {
            val thousands = ((contextWindow + THOUSAND_ROUNDING) / THOUSAND)
            if (thousands >= THOUSAND) "1M" else "${thousands}k"
        }
    }
}

/** True when the model exposes reasoning controls or reasoning levels. */
fun modelSupportsReasoning(model: ProviderModel): Boolean {
    if (model.reasoningLevels.isNotEmpty()) return true
    val mode = model.reasoningMode.trim().lowercase()
    val reasoning = model.reasoning.trim().lowercase()
    return (mode.isNotEmpty() && mode != "none") || (reasoning.isNotEmpty() && reasoning != "none")
}

/** Number of models in [entries] that are pinned as favorites. */
fun favoritePickerCount(entries: List<PickerModelEntry>, favorites: Set<String>): Int =
    entries.count { it.favoriteKey in favorites }

/** Finds the active [ProviderModel] for the session's provider and model id. */
fun activeProviderModel(
    state: ChatWorkspaceState,
    provider: String,
    modelId: String,
): ProviderModel? =
    state.modelsByProvider[provider].orEmpty().firstOrNull { it.id == modelId }
        ?: state.providers.firstOrNull { it.provider == provider }
            ?.availableModels
            ?.firstOrNull { it.id == modelId }

private fun trimContextDecimal(value: Double): String {
    val tenths = (value * 10.0).roundToInt()
    val whole = tenths / 10
    val fraction = tenths % 10
    return if (fraction == 0) whole.toString() else "$whole.$fraction"
}
