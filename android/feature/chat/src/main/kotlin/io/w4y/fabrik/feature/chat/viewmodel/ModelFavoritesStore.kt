package io.w4y.fabrik.feature.chat.viewmodel

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Observable persisted set of favorite model keys (`<provider>:<modelId>`). */
interface ModelFavoritesStore {
    /** Currently pinned favorite model keys. */
    val favorites: StateFlow<Set<String>>

    /** Pins or unpins [key]. */
    fun toggle(key: String)

    /** Pins or unpins [key] explicitly. */
    fun setFavorite(key: String, favorite: Boolean)
}

/** In-memory [ModelFavoritesStore] for previews and tests. */
class InMemoryModelFavoritesStore(initial: Set<String> = emptySet()) : ModelFavoritesStore {
    private val _favorites = MutableStateFlow(initial.map(::normalizeKey).filter { it.isNotEmpty() }.toSet())
    override val favorites: StateFlow<Set<String>> = _favorites.asStateFlow()

    override fun toggle(key: String) {
        val clean = normalizeKey(key)
        if (clean.isEmpty()) return
        setFavorite(clean, clean !in _favorites.value)
    }

    override fun setFavorite(key: String, favorite: Boolean) {
        val clean = normalizeKey(key)
        if (clean.isEmpty()) return
        _favorites.value = if (favorite) _favorites.value + clean else _favorites.value - clean
    }
}

private fun normalizeKey(key: String): String = key.trim()
