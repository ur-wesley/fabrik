package io.w4y.fabrik.feature.chat.ui

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.feature.chat.viewmodel.filterProjectsByQuery
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatInteractionTest {
    private val thread = ThreadState(session = ACPSession(id = "a", title = "Fix login"), draft = "next")
    private val live = LiveTurnState(turnId = "turn", lastIndex = 1)
    private val connected = ConnectionState.Connected("server", "boot", PermissionsView())

    @Test
    fun oldDraftAndTranscriptAreNotPresentedUnderTheNewSelection() {
        val state = ChatWorkspaceState(selectedSessionId = "a", thread = thread, isConnected = true)
        assertEquals(thread, state.forDisplay(connected).thread)
        assertNull(state.copy(selectedSessionId = "b").forDisplay(connected).thread)
        assertNull(state.copy(selectedSessionId = null).forDisplay(connected).thread)
    }

    @Test
    fun bothConnectionSignalsMustBeReadyBeforeSending() {
        val state = ChatWorkspaceState(isConnected = true, activeSessionIds = setOf("a"))
        assertTrue(state.forDisplay(connected).isConnected)
        assertEquals(setOf("a"), state.forDisplay(connected).activeSessionIds)
        assertTrue(state.forDisplay(ConnectionState.Disconnected).activeSessionIds.isEmpty())
        assertEquals(setOf("a"), state.activeSessionIds)
        assertFalse(state.forDisplay(ConnectionState.Disconnected).isConnected)
        assertFalse(state.forDisplay(ConnectionState.Reconnecting(1, 100, "retry")).isConnected)
        assertFalse(state.copy(isConnected = false).forDisplay(connected).isConnected)
    }

    @Test
    fun streamingAllowsFollowUpsWhileInitialSendIsStillPending() {
        val pending = thread.copy(sendState = SendState.Sending("first"))
        assertFalse(pending.canSubmitPrompt())
        assertFalse(pending.canQueueDraft())
        assertTrue(pending.copy(liveTurn = live).canQueueDraft())
        assertFalse(thread.copy(liveTurn = live).canSubmitPrompt())
        val finished = thread.copy(liveTurn = live.copy(isDone = true))
        assertTrue(finished.canSubmitPrompt())
        assertFalse(finished.canQueueDraft())
    }

    @Test
    fun unresolvedDeliveryRequiresAnExplicitDecision() {
        for (send in listOf(SendState.BusyPromptQueue("first"), SendState.DeliveryUnknown("first", "timeout"))) {
            assertFalse(thread.copy(sendState = send).canSubmitPrompt())
            assertFalse(thread.copy(sendState = send, liveTurn = live).canQueueDraft())
        }
    }

    @Test
    fun searchShowsMatchingThreadsWithoutChangingProjectExpansion() {
        val group = ProjectThreadsGroup(
            project = CanvasProject(id = "p", title = "App"),
            sessions = listOf(thread.session, ACPSession(id = "b", title = "Other")),
            isExpanded = false,
        )
        val result = filterProjectsByQuery(listOf(group), "login").single()
        assertTrue(result.isExpanded)
        assertEquals(listOf(thread.session), result.sessions)
        assertFalse(filterProjectsByQuery(listOf(group), "").single().isExpanded)
    }
}
