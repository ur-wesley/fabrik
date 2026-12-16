package io.w4y.fabrik.android.ui

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ModelFavoritesRepositoryTest {
    @Test
    fun togglesAndPersistsTrimmedKeys() {
        val saved = mutableListOf<Set<String>>()
        val repository = ModelFavoritesRepository(initial = emptySet(), save = { saved.add(it) })
        repository.toggle(" openai:gpt-5 ")
        assertEquals(setOf("openai:gpt-5"), repository.favorites.value)
        repository.toggle("anthropic:claude")
        repository.toggle("openai:gpt-5")
        assertEquals(setOf("anthropic:claude"), repository.favorites.value)
        assertEquals(3, saved.size)
        assertEquals(setOf("anthropic:claude"), saved.last())
    }

    @Test
    fun skipsBlankKeysAndUnchangedSets() {
        val saved = mutableListOf<Set<String>>()
        val repository = ModelFavoritesRepository(initial = setOf("openai:gpt-5"), save = { saved.add(it) })
        repository.toggle("   ")
        repository.setFavorite("", true)
        repository.setFavorite("openai:gpt-5", true)
        assertTrue(saved.isEmpty())
        repository.setFavorite("openai:gpt-5", false)
        assertFalse("openai:gpt-5" in repository.favorites.value)
        assertEquals(1, saved.size)
    }

    @Test
    fun restoresAndNormalizesInitialSet() {
        val repository = ModelFavoritesRepository(initial = setOf(" a:b ", "", "  ", "c:d"))
        assertEquals(setOf("a:b", "c:d"), repository.favorites.value)
    }
}
