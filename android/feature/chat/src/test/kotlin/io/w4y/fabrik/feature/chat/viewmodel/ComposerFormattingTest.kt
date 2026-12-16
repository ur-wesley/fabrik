package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ProviderModel
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ComposerFormattingTest {
    private val idleThread = ThreadState(session = ACPSession(id = "s1"))
    private val runningThread = idleThread.copy(
        liveTurn = LiveTurnState(turnId = "t1", lastIndex = 0),
        canSteer = true,
    )

    @Test
    fun agentLabelsCoverCatalogAndFallbacks() {
        assertEquals("Chat", agentModeLabel("general"))
        assertEquals("Discuss", agentModeLabel("discuss"))
        assertEquals("Plan", agentModeLabel("architect"))
        assertEquals("Build", agentModeLabel("build"))
        assertEquals("Chat", agentModeLabel(""))
        assertEquals("Custom", agentModeLabel("custom"))
        assertEquals("general", agentModeOption("GENERAL")?.id)
        assertNull(agentModeOption("unknown-agent"))
    }

    @Test
    fun contextWindowFallsBackToDefault() {
        assertEquals(200_000, contextWindowFor(null))
        assertEquals(200_000, contextWindowFor(ProviderModel(id = "m", contextWindow = 0)))
        assertEquals(128_000, contextWindowFor(ProviderModel(id = "m", contextWindow = 128_000)))
    }

    @Test
    fun contextUsagePercentClampsAndTonesAtThresholds() {
        assertEquals(0, contextUsagePercent(0, 200_000))
        assertEquals(0, contextUsagePercent(100, 0))
        assertEquals(50, contextUsagePercent(100_000, 200_000))
        assertEquals(100, contextUsagePercent(500_000, 200_000))
        assertEquals(StatusTone.NEUTRAL, contextUsageTone(69))
        assertEquals(StatusTone.WARNING, contextUsageTone(70))
        assertEquals(StatusTone.WARNING, contextUsageTone(84))
        assertEquals(StatusTone.DANGER, contextUsageTone(85))
    }

    @Test
    fun tokenCountsAndCostsFormatCompactly() {
        assertEquals("0", formatTokenCount(0))
        assertEquals("950", formatTokenCount(950))
        assertEquals("1.5k", formatTokenCount(1_500))
        assertEquals("200k", formatTokenCount(200_000))
        assertEquals("1.5M", formatTokenCount(1_500_000))
        assertEquals("\$0.00", formatCostUsd(0.0))
        assertEquals("\$1.23", formatCostUsd(1.234))
        assertEquals("\$0.00", formatCostUsd(Double.NaN))
    }

    @Test
    fun draftTokenEstimateOnlyShowsPastThreshold() {
        assertNull(draftTokenEstimateLabel("a".repeat(4_000)))
        assertEquals("~1001 tok", draftTokenEstimateLabel("a".repeat(4_001)))
        assertEquals(0, estimateDraftTokens(""))
        assertEquals(2, estimateDraftTokens("abcde"))
    }

    @Test
    fun answerOnlyPrefixTogglesOnDraft() {
        assertEquals("/ask hello", toggleAnswerOnlyPrefix("hello", enabled = true))
        assertEquals("/ask hello", toggleAnswerOnlyPrefix("/ask hello", enabled = true))
        assertEquals("/ask ", toggleAnswerOnlyPrefix("", enabled = true))
        assertEquals("hello", toggleAnswerOnlyPrefix("/ask hello", enabled = false))
        assertEquals("hello", toggleAnswerOnlyPrefix("hello", enabled = false))
        assertTrue(isAnswerOnlyDraft("/ask what?"))
        assertFalse(isAnswerOnlyDraft("what?"))
    }

    @Test
    fun attachmentSizesFormatHumanReadable() {
        assertEquals("0 B", formatAttachmentSize(0))
        assertEquals("512 B", formatAttachmentSize(512))
        assertEquals("1.5 KB", formatAttachmentSize(1_536))
        assertEquals("2.5 MB", formatAttachmentSize(2_621_440))
    }

    @Test
    fun composerSendAllowsAttachmentsAndQueuedEdits() {
        assertTrue(composerCanSend(true, "hi", 0, false, idleThread))
        assertTrue(composerCanSend(true, "", 1, false, idleThread))
        assertFalse(composerCanSend(true, "", 0, false, idleThread))
        assertFalse(composerCanSend(false, "hi", 0, false, idleThread))
        assertFalse(composerCanSend(true, "hi", 0, false, runningThread))
        assertFalse(composerCanSend(true, "", 0, true, idleThread))
        assertTrue(composerCanSend(true, "fix wording", 0, true, idleThread))
        assertFalse(composerCanSend(true, "fix wording", 0, true, idleThread.copy(sendState = SendState.Sending("x"))))
    }

    @Test
    fun composerQueueAndSteerRules() {
        assertTrue(composerCanQueue(true, "next", 0, false, runningThread))
        assertTrue(composerCanQueue(true, "", 1, false, runningThread))
        assertFalse(composerCanQueue(true, "", 0, false, runningThread))
        assertFalse(composerCanQueue(true, "next", 0, true, runningThread))
        assertFalse(composerCanQueue(true, "next", 0, false, idleThread))

        assertTrue(composerCanSteerDirect(true, "steer now", 0, false, runningThread))
        assertFalse(composerCanSteerDirect(true, "steer now", 1, false, runningThread))
        assertFalse(composerCanSteerDirect(true, "   ", 0, false, runningThread))
        assertFalse(composerCanSteerDirect(true, "steer now", 0, true, runningThread))
        assertFalse(composerCanSteerDirect(true, "steer now", 0, false, idleThread))
        assertFalse(composerCanSteerDirect(true, "steer now", 0, false, runningThread.copy(canSteer = false)))
    }
}
