package io.w4y.fabrik.android.ui

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import io.w4y.fabrik.feature.chat.viewmodel.ModelFavoritesStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Pure favorites state machine persisted through [save] on every change. */
class ModelFavoritesRepository(
    initial: Set<String> = emptySet(),
    private val save: (Set<String>) -> Unit = {},
) {
    private val _favorites = MutableStateFlow(normalize(initial))

    /** Currently pinned favorite model keys. */
    val favorites: StateFlow<Set<String>> = _favorites.asStateFlow()

    /** Pins or unpins [key]. */
    fun toggle(key: String) {
        val clean = key.trim()
        if (clean.isEmpty()) return
        setFavorite(clean, clean !in _favorites.value)
    }

    /** Pins or unpins [key] explicitly and persists the resulting set when it changed. */
    fun setFavorite(key: String, favorite: Boolean) {
        val clean = key.trim()
        if (clean.isEmpty()) return
        val next = if (favorite) _favorites.value + clean else _favorites.value - clean
        if (next == _favorites.value) return
        _favorites.value = next
        save(next)
    }

    private companion object {
        fun normalize(keys: Set<String>): Set<String> =
            keys.map { it.trim() }.filter { it.isNotEmpty() }.toSet()
    }
}

/** [ModelFavoritesStore] persisted in private SharedPreferences. */
class SharedPrefsModelFavoritesStore(context: Context) : ModelFavoritesStore {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private val repository = ModelFavoritesRepository(initial = readFavorites(prefs)) { next ->
        prefs.edit { putStringSet(KEY_FAVORITE_MODELS, next) }
    }

    override val favorites: StateFlow<Set<String>> = repository.favorites

    override fun toggle(key: String) = repository.toggle(key)

    override fun setFavorite(key: String, favorite: Boolean) = repository.setFavorite(key, favorite)

    private companion object {
        const val PREFS_NAME = "fabrik_model_favorites"
        const val KEY_FAVORITE_MODELS = "favorite_models"

        fun readFavorites(prefs: SharedPreferences): Set<String> =
            prefs.getStringSet(KEY_FAVORITE_MODELS, emptySet())?.toSet().orEmpty()
    }
}
