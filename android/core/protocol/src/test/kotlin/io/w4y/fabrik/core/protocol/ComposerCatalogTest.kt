package io.w4y.fabrik.core.protocol

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ComposerCatalogTest {
    @Test
    fun scoreFuzzyRanksExactPrefixBoundarySubstringAndSubsequence() {
        val exact = scoreFuzzy("plan", "plan")
        val prefix = scoreFuzzy("pl", "plan")
        val boundary = scoreFuzzy("plan", "my-plan")
        val substring = scoreFuzzy("lan", "planning")
        val subsequence = scoreFuzzy("pln", "plan")
        assertTrue(exact > prefix)
        assertTrue(prefix > boundary)
        assertTrue(boundary > substring)
        assertTrue(substring > subsequence)
        assertTrue(subsequence > 0)
    }

    @Test
    fun scoreFuzzyIsCaseInsensitiveAndRejectsNonMatches() {
        assertEquals(scoreFuzzy("plan", "Plan"), scoreFuzzy("PLAN", "plan"))
        assertEquals(3000, scoreFuzzy("plan", "plan"))
        assertEquals(0, scoreFuzzy("xyz", "claude sonnet"))
        assertEquals(0, scoreFuzzy("sc", "claude sonnet"))
        assertEquals(0, scoreFuzzy("", "plan"))
        assertEquals(0, scoreFuzzy("longer-than-target", "small"))
        assertTrue(scoreFuzzy("sonnet", "Claude Sonnet 4.5") > 0)
        assertTrue(scoreFuzzy("cs", "claude sonnet") > 0)
    }

    @Test
    fun agentModeOptionsMatchDesktopIdsAndLabels() {
        assertEquals(
            listOf("general", "discuss", "architect", "build"),
            AGENT_MODE_OPTIONS.map { it.id },
        )
        assertEquals(
            listOf("Chat", "Discuss", "Plan", "Build"),
            AGENT_MODE_OPTIONS.map { it.label },
        )
        assertTrue(AGENT_MODE_OPTIONS.all { it.description.isNotBlank() })
    }

    @Test
    fun filterSlashCommandsTriggersOnlyOnLeadingSlashWithoutWhitespace() {
        val all = filterSlashCommands("/")
        assertEquals(25, all.size)
        assertEquals("discuss", all.first().id)
        val expectedIds = listOf(
            "discuss", "plan", "build", "verify", "do", "ask", "idea", "accept",
            "delegate", "worktree", "ship", "pause", "resume", "retry", "status",
            "canvas", "spec", "link-files", "tangent", "new-project", "rename",
            "copy", "clear", "rewind", "compact",
        )
        assertEquals(expectedIds, all.map { it.id })
        assertEquals("plan", filterSlashCommands("/pl").first().id)
        assertTrue(filterSlashCommands("/cmp").any { it.id == "compact" })
        assertTrue(filterSlashCommands("/plan [topic]").isEmpty())
        assertTrue(filterSlashCommands("hello /plan").isEmpty())
        assertTrue(filterSlashCommands(" /plan").isEmpty())
    }

    @Test
    fun slashCommandsCarryUsageDescriptionAndCategory() {
        val compact = SLASH_COMMANDS.first { it.id == "compact" }
        assertEquals("/compact [focus]", compact.usage)
        assertTrue(compact.description.contains("Compact conversation"))
        assertEquals("session", compact.category)
        assertTrue(SLASH_COMMANDS.all { it.usage.startsWith("/") && it.category.isNotBlank() })
    }

    @Test
    fun findActiveMentionFindsTokenAtCaret() {
        val trigger = findActiveMention("hello @can", 10)
        assertNotNull(trigger)
        assertEquals(6, trigger.startIndex)
        assertEquals(10, trigger.endIndex)
        assertEquals("can", trigger.query)

        val empty = findActiveMention("hello @", 7)
        assertNotNull(empty)
        assertEquals(6, empty.startIndex)
        assertEquals(7, empty.endIndex)
        assertEquals("", empty.query)

        assertEquals("foo", findActiveMention("@FOO", 4)?.query)
        assertNull(findActiveMention("hello world", 11))
        assertNull(findActiveMention("mail me@host", 12))
        assertNull(findActiveMention("hello @can more", 14))
    }

    @Test
    fun applyMentionReplacesSpanAndPositionsCaret() {
        val trigger = MentionTrigger(startIndex = 6, endIndex = 10, query = "can")
        val appended = applyMention("hello @can", trigger, "@canvas-planner")
        assertEquals("hello @canvas-planner ", appended.first)
        assertEquals(appended.first.length, appended.second)

        val withSuffix = applyMention("hello @can world", trigger, "@canvas-planner")
        assertEquals("hello @canvas-planner world", withSuffix.first)
        assertEquals(21, withSuffix.second)
    }

    @Test
    fun staticMentionsMatchDesktopCatalog() {
        assertEquals(
            listOf("@diff", "@issue:", "@memory:", "@symbol:"),
            HINT_MENTIONS.map { it.handle },
        )
        assertEquals(
            listOf(
                "@canvas-planner",
                "@canvas-tasks",
                "@canvas-writer",
                "@canvas-context",
                "@canvas-queue",
            ),
            SUBAGENT_MENTIONS.map { it.handle },
        )
        assertEquals("Blueprint & Task Card planner", SUBAGENT_MENTIONS.first().role)
        assertEquals("Working diff", HINT_MENTIONS.first().title)
    }

    @Test
    fun filterAndRankModelsSearchesLabelIdFamilyFamilyLabelAndProviderPrefix() {
        val models = listOf(
            ProviderModel(
                id = "anthropic/claude-sonnet-4-5",
                label = "Claude Sonnet 4.5",
                family = "claude-sonnet",
                familyLabel = "Sonnet",
            ),
            ProviderModel(
                id = "openai/gpt-5",
                label = "GPT-5",
                family = "gpt-5",
                familyLabel = "GPT-5",
            ),
            ProviderModel(
                id = "google/gemini-2.5",
                label = "Gemini 2.5",
                family = "gemini",
                familyLabel = "Gemini",
            ),
        )
        assertEquals(models, filterAndRankModels(models, "   "))
        assertEquals(
            listOf("anthropic/claude-sonnet-4-5"),
            filterAndRankModels(models, "sonnet").map { it.id },
        )
        assertEquals(
            listOf("google/gemini-2.5"),
            filterAndRankModels(models, "google").map { it.id },
        )
        assertEquals(
            "openai/gpt-5",
            filterAndRankModels(models, "gpt-5").first().id,
        )
        assertTrue(filterAndRankModels(models, "zzzz").isEmpty())
    }

    @Test
    fun effectiveThinkingLevelsUsesModelLevelsNoneAndDefault() {
        val defaults = listOf("auto", "off", "low", "medium", "high", "max")
        assertEquals(defaults, effectiveThinkingLevels(null))
        assertEquals(defaults, effectiveThinkingLevels(ProviderModel(reasoningMode = "effort")))
        assertEquals(emptyList(), effectiveThinkingLevels(ProviderModel(reasoningMode = "none")))
        assertEquals(
            listOf("low", "high"),
            effectiveThinkingLevels(
                ProviderModel(reasoningMode = "effort", reasoningLevels = listOf("low", "high")),
            ),
        )
    }
}
