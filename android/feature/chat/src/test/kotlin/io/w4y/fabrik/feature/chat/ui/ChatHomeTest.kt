package io.w4y.fabrik.feature.chat.ui

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ChatHomeTest {
    private val group = ProjectThreadsGroup(project = CanvasProject(title = "Mobile"))

    @Test
    fun ranksFiveUniqueVisibleChatsAcrossCollapsedProjects() {
        val sessions = (1..6).map { ACPSession(id = "$it", createdAt = "2026-01-0${it}T00:00:00Z") }
        val other = ProjectThreadsGroup(
            project = CanvasProject(repoPath = "/repos/web"),
            isExpanded = false,
            sessions = listOf(
                ACPSession(id = "archived", archivedAt = "yes", lastTurnAt = "2026-04-01T00:00:00Z"),
                ACPSession(id = "2", title = "  Sign in  ", lastMessageAt = "2026-03-01T00:00:00Z"),
                ACPSession(id = "6", lastTurnAt = "2026-02-01T00:00:00Z"),
            ),
        )
        val chats = recentChats(listOf(group.copy(sessions = sessions), other))
        assertEquals(listOf("2", "6", "5", "4", "3"), chats.map { it.id })
        assertEquals("Sign in", chats.first().title)
        assertEquals("web", chats.first().project)
        assertEquals("Mobile", chats.last().project)
    }

    @Test
    fun comparesInstantsAndPlacesUndatedChatsLast() {
        val sessions = listOf(
            ACPSession(id = "unknown", createdAt = "invalid"),
            ACPSession(id = "earlier", lastTurnAt = "2026-01-01T12:00:00+02:00"),
            ACPSession(id = "later", lastTurnAt = "invalid", lastMessageAt = "2026-01-01T11:00:00Z"),
        )
        val chats = recentChats(listOf(group.copy(sessions = sessions)))
        assertEquals(listOf("later", "earlier", "unknown"), chats.map { it.id })
    }

    @Test
    fun reservesEmptyCopyForCompletedConnectedLoads() {
        val state = ChatWorkspaceState(isConnected = true, projects = listOf(group))
        assertEquals("Loading chats…", state.copy(isLoadingWorkspace = true).homeNotice(false))
        assertEquals("Loading chats…", state.copy(projects = listOf(group.copy(isLoading = true))).homeNotice(false))
        assertNull(state.copy(errorBanner = "Failed").homeNotice(false))
        assertEquals("Connect to see your chats.", state.copy(isConnected = false).homeNotice(false))
        assertEquals("No recent chats", state.homeNotice(false))
        assertNull(state.homeNotice(true))
    }
}
