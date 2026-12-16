package io.w4y.fabrik.android.theme

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import io.w4y.fabrik.core.designsystem.theme.FabrikAccent
import io.w4y.fabrik.core.designsystem.theme.FabrikThemeMode
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** Persisted theme mode and accent preferences exposed as observable state. */
interface ThemePreferencesStore {
    /** Current theme mode (system, light or dark). */
    val themeMode: StateFlow<FabrikThemeMode>

    /** Current accent preset. */
    val accent: StateFlow<FabrikAccent>

    /** Updates and persists the theme mode. */
    fun setThemeMode(mode: FabrikThemeMode)

    /** Updates and persists the accent preset. */
    fun setAccent(accent: FabrikAccent)
}

/** [ThemePreferencesStore] backed by private SharedPreferences. */
class SharedPrefsThemePreferencesStore(context: Context) : ThemePreferencesStore {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    private val _themeMode = MutableStateFlow(readMode())
    private val _accent = MutableStateFlow(readAccent())

    override val themeMode: StateFlow<FabrikThemeMode> = _themeMode.asStateFlow()
    override val accent: StateFlow<FabrikAccent> = _accent.asStateFlow()

    override fun setThemeMode(mode: FabrikThemeMode) {
        _themeMode.value = mode
        prefs.edit { putString(KEY_THEME_MODE, mode.name) }
    }

    override fun setAccent(accent: FabrikAccent) {
        _accent.value = accent
        prefs.edit { putString(KEY_ACCENT, accent.name) }
    }

    private fun readMode(): FabrikThemeMode =
        parseEnum(prefs.getString(KEY_THEME_MODE, null), FabrikThemeMode.entries, FabrikThemeMode.SYSTEM)

    private fun readAccent(): FabrikAccent =
        parseEnum(prefs.getString(KEY_ACCENT, null), FabrikAccent.entries, FabrikAccent.COBALT)

    private fun <T : Enum<T>> parseEnum(raw: String?, entries: List<T>, fallback: T): T =
        entries.firstOrNull { it.name.equals(raw, ignoreCase = true) } ?: fallback

    private companion object {
        const val PREFS_NAME = "fabrik_theme"
        const val KEY_THEME_MODE = "theme_mode"
        const val KEY_ACCENT = "accent"
    }
}

/** In-memory [ThemePreferencesStore] for tests and previews. */
class InMemoryThemePreferencesStore(
    initialMode: FabrikThemeMode = FabrikThemeMode.SYSTEM,
    initialAccent: FabrikAccent = FabrikAccent.COBALT,
) : ThemePreferencesStore {
    private val _themeMode = MutableStateFlow(initialMode)
    private val _accent = MutableStateFlow(initialAccent)

    override val themeMode: StateFlow<FabrikThemeMode> = _themeMode.asStateFlow()
    override val accent: StateFlow<FabrikAccent> = _accent.asStateFlow()

    override fun setThemeMode(mode: FabrikThemeMode) {
        _themeMode.value = mode
    }

    override fun setAccent(accent: FabrikAccent) {
        _accent.value = accent
    }
}
