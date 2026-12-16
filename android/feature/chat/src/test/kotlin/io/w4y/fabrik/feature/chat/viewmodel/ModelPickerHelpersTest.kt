package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ModelPickerHelpersTest {
    private val gpt = ProviderModel(
        id = "openai/gpt-5",
        label = "GPT-5",
        family = "gpt",
        familyLabel = "GPT family",
        reasoningMode = "auto",
        contextWindow = 200_000,
    )
    private val claude = ProviderModel(
        id = "anthropic/claude-sonnet",
        label = "Claude Sonnet",
        familyLabel = "Claude",
        reasoningLevels = listOf("off", "high"),
        contextWindow = 1_000_000,
    )
    private val state = ChatWorkspaceState(
        providers = listOf(
            ProviderDiscovery(
                provider = "openai",
                enabled = true,
                availableModels = listOf(gpt),
            ),
            ProviderDiscovery(
                provider = "anthropic",
                enabled = true,
                availableModels = listOf(claude),
            ),
        ),
    )

    @Test
    fun favoritesKeyUsesProviderColonModel() {
        assertEquals("openai:gpt-5", modelFavoriteKey("openai", "gpt-5"))
    }

    @Test
    fun pickerProviderTabsPreferEnabledProviders() {
        assertEquals(listOf("openai", "anthropic"), pickerProviderTabs(state))
        val disabled = state.copy(
            providers = state.providers.map { it.copy(enabled = false) },
            modelsByProvider = mapOf("custom" to listOf(gpt)),
        )
        assertEquals(listOf("openai", "anthropic", "custom"), pickerProviderTabs(disabled))
    }

    @Test
    fun pickerModelsUseLoadedListThenDiscoveryFallback() {
        val fromDiscovery = allPickerModels(state)
        assertEquals(
            listOf("openai:openai/gpt-5", "anthropic:anthropic/claude-sonnet"),
            fromDiscovery.map { it.favoriteKey },
        )
        val loaded = state.copy(
            modelsByProvider = mapOf("openai" to listOf(gpt.copy(id = "gpt-5.1", label = "GPT-5.1"))),
        )
        val fromLoaded = allPickerModels(loaded)
        assertEquals("openai:gpt-5.1", fromLoaded.first().favoriteKey)
        assertEquals("anthropic:anthropic/claude-sonnet", fromLoaded.last().favoriteKey)
    }

    @Test
    fun filterPickerModelsRanksAndScopesWithCounts() {
        val entries = allPickerModels(state)
        val all = filterPickerModels(entries, ModelPickerScope.All, query = "", favorites = emptySet())
        assertEquals(2, all.shownCount)
        assertEquals(2, all.totalCount)

        val gptOnly = filterPickerModels(entries, ModelPickerScope.All, query = "gpt", favorites = emptySet())
        assertEquals(1, gptOnly.shownCount)
        assertEquals(2, gptOnly.totalCount)
        assertEquals("openai", gptOnly.entries.single().provider)

        val favoriteKey = modelFavoriteKey("anthropic", "anthropic/claude-sonnet")
        val favorites = filterPickerModels(
            entries,
            ModelPickerScope.Favorites,
            query = "",
            favorites = setOf(favoriteKey),
        )
        assertEquals(1, favorites.shownCount)
        assertEquals(1, favorites.totalCount)
        assertEquals("anthropic", favorites.entries.single().provider)

        val provider = filterPickerModels(
            entries,
            ModelPickerScope.Provider("anthropic"),
            query = "",
            favorites = emptySet(),
        )
        assertEquals(listOf("anthropic/claude-sonnet"), provider.entries.map { it.model.id })

        val missed = filterPickerModels(entries, ModelPickerScope.All, query = "zzz", favorites = emptySet())
        assertEquals(0, missed.shownCount)
        assertEquals(2, missed.totalCount)
    }

    @Test
    fun contextWindowBadgesFormatKAndM() {
        assertNull(formatContextWindowBadge(0))
        assertEquals("200k", formatContextWindowBadge(200_000))
        assertEquals("128k", formatContextWindowBadge(128_000))
        assertEquals("1M", formatContextWindowBadge(1_000_000))
        assertEquals("1.5M", formatContextWindowBadge(1_500_000))
    }

    @Test
    fun reasoningSupportDetectsLevelsAndModes() {
        assertTrue(modelSupportsReasoning(gpt))
        assertTrue(modelSupportsReasoning(claude))
        assertFalse(modelSupportsReasoning(ProviderModel(id = "plain")))
        assertFalse(modelSupportsReasoning(ProviderModel(id = "none", reasoningMode = "none", reasoning = "none")))
        assertTrue(modelSupportsReasoning(ProviderModel(id = "legacy", reasoning = "enabled")))
    }

    @Test
    fun favoriteCountAndActiveModelLookup() {
        val entries = allPickerModels(state)
        val favorites = setOf(
            modelFavoriteKey("openai", "openai/gpt-5"),
            modelFavoriteKey("other", "missing"),
        )
        assertEquals(1, favoritePickerCount(entries, favorites))
        assertEquals("GPT-5", activeProviderModel(state, "openai", "openai/gpt-5")?.label)
        assertNull(activeProviderModel(state, "openai", "missing"))

        val loaded = state.copy(modelsByProvider = mapOf("openai" to listOf(gpt.copy(label = "Loaded GPT"))))
        assertEquals("Loaded GPT", activeProviderModel(loaded, "openai", "openai/gpt-5")?.label)
    }

    @Test
    fun inMemoryFavoritesStoreTogglesAndIgnoresBlank() {
        val store = InMemoryModelFavoritesStore(setOf(" openai:gpt-5 "))
        assertTrue("openai:gpt-5" in store.favorites.value)
        store.toggle("anthropic:claude")
        assertEquals(setOf("openai:gpt-5", "anthropic:claude"), store.favorites.value)
        store.toggle("anthropic:claude")
        assertFalse("anthropic:claude" in store.favorites.value)
        store.setFavorite("build:model", true)
        assertTrue("build:model" in store.favorites.value)
        store.setFavorite("", true)
        store.setFavorite("   ", true)
        assertEquals(2, store.favorites.value.size)
    }
}
