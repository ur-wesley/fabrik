package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.chat.reducer.ChatReducer
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.QuestionRequest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

internal fun testSession(
    id: String = "sess-1",
    boardId: String = "board-1",
    title: String = id,
    provider: String = "opencode",
    model: String = "model-1",
): ACPSession = ACPSession(
    id = id,
    boardId = boardId,
    title = title,
    provider = provider,
    model = model,
)

internal fun testWorkspace(
    permissions: PermissionsView? = workPermissions(),
    sessions: List<ACPSession> = listOf(testSession()),
    activeIds: Set<String> = emptySet(),
    repoPath: String = "/repo",
): ChatWorkspaceState {
    val project = CanvasProject(id = "p1", title = "Project", repoPath = repoPath)
    val active = activeIds.map { ActiveChatSession(sessionId = it) }
    return ChatWorkspaceState()
        .apply(ChatAction.SwitchEnvironment("env-1", "Env One"))
        .apply(ChatAction.PermissionsLoaded(permissions))
        .apply(ChatAction.WorkspaceLoaded(listOf(project), active))
        .apply(ChatAction.ProjectSessionsLoaded("p1", sessions, boardId = "board-1"))
}

internal fun selectedWorkspace(
    sessions: List<ACPSession> = listOf(testSession()),
    selectedId: String = sessions.first().id,
    permissions: PermissionsView? = workPermissions(),
): ChatWorkspaceState =
    testWorkspace(permissions = permissions, sessions = sessions).apply(ChatAction.SelectSession(selectedId))

@Suppress("TooManyFunctions")
class ChatReducerTest {
    @Test
    fun initialStateIsSafeAndEmpty() {
        val state = ChatWorkspaceState()

        assertNull(state.environmentId)
        assertNull(state.environmentName)
        assertEquals(0L, state.connectionGeneration)
        assertFalse(state.isConnected)
        assertNull(state.permissions)
        assertTrue(state.projects.isEmpty())
        assertTrue(state.activeSessionIds.isEmpty())
        assertNull(state.selectedSessionId)
        assertNull(state.thread)
        assertTrue(state.draftsBySession.isEmpty())
        assertTrue(state.providers.isEmpty())
        assertTrue(state.modelsByProvider.isEmpty())
        assertFalse(state.isLoadingWorkspace)
        assertNull(state.errorBanner)
        assertFalse(state.canChat)
        assertFalse(state.canEdit)
        assertTrue(state.activeSessions.isEmpty())
    }

    @Test
    fun capabilityGatingFollowsPermissions() {
        val work = testWorkspace(permissions = workPermissions())
        assertTrue(work.canChat)
        assertTrue(work.canEdit)

        val view = testWorkspace(permissions = viewPermissions())
        assertFalse(view.canChat)
        assertFalse(view.canEdit)

        val chatOnly = testWorkspace(permissions = PermissionsView(caps = listOf(Capability.CHAT)))
        assertTrue(chatOnly.canChat)
        assertFalse(chatOnly.canEdit)

        val noPermissions = testWorkspace(permissions = null)
        assertFalse(noPermissions.canChat)
        assertFalse(noPermissions.canEdit)
    }

    @Test
    fun workspaceLifecycleBuildsGroupsAndLoadsSessions() {
        var state = ChatReducer.reduce(ChatWorkspaceState(), ChatAction.SwitchEnvironment("env-9", "Nine"))
        assertEquals("env-9", state.environmentId)
        assertEquals("Nine", state.environmentName)
        assertEquals(1L, state.connectionGeneration)
        assertTrue(state.isLoadingWorkspace)

        state = state.apply(ChatAction.PermissionsLoaded(workPermissions()))
        assertTrue(state.canChat)

        val project = CanvasProject(id = "p1", title = "Project", repoPath = "/repo")
        val first = testSession(id = "s1")
        state = state.apply(
            ChatAction.WorkspaceLoaded(listOf(project), listOf(ActiveChatSession(sessionId = "s1"))),
        )
        assertEquals(1, state.projects.size)
        val group = state.projects.first()
        assertEquals("p1", group.project.id)
        assertTrue(group.isExpanded)
        assertTrue(group.isLoading)
        assertEquals(setOf("s1"), state.activeSessionIds)
        assertFalse(state.isLoadingWorkspace)
        assertTrue(state.activeSessions.isEmpty())

        state = state.apply(ChatAction.ProjectSessionsLoaded("p1", listOf(first), boardId = "board-1"))
        val loaded = state.projects.first()
        assertEquals(listOf(first), loaded.sessions)
        assertEquals("board-1", loaded.boardId)
        assertFalse(loaded.isLoading)
        assertEquals(listOf(first), state.activeSessions)

        state = state.apply(ChatAction.ToggleProjectExpanded("p1"))
        assertFalse(state.projects.first().isExpanded)
        state = state.apply(ChatAction.ToggleProjectExpanded("p1"))
        assertTrue(state.projects.first().isExpanded)

        val discovery = listOf(ProviderDiscovery(provider = "opencode"))
        state = state.apply(ChatAction.ProvidersLoaded(discovery))
        assertEquals(discovery, state.providers)

        val models = listOf(ProviderModel(id = "m1", label = "Model 1"))
        state = state.apply(ChatAction.ModelsLoaded("opencode", models))
        assertEquals(models, state.modelsByProvider["opencode"])

        state = state.apply(ChatAction.ConnectionChanged(true))
        assertTrue(state.isConnected)
        state = state.apply(ChatAction.ConnectionChanged(false))
        assertFalse(state.isConnected)
    }

    @Test
    fun workspaceReloadPreservesExpansionAndExistingSessions() {
        var state = testWorkspace()
        state = state.apply(ChatAction.ToggleProjectExpanded("p1"))
        assertFalse(state.projects.first().isExpanded)

        val project = CanvasProject(id = "p1", title = "Project renamed", repoPath = "/repo")
        state = state.apply(ChatAction.WorkspaceLoaded(listOf(project)))
        val group = state.projects.first()
        assertEquals("Project renamed", group.project.title)
        assertFalse(group.isExpanded)
        assertEquals(listOf("sess-1"), group.sessions.map { it.id })
        assertFalse(group.isLoading)
    }

    @Test
    fun switchEnvironmentClearsEverythingAndBumpsGeneration() {
        var state = selectedWorkspace()
        state = state.apply(ChatAction.DraftChanged("hello"))
        state = state.apply(
            ChatAction.EventReceived(
                chatPatch(
                    patch = PatchEvent(
                        kind = "permission",
                        status = "pending",
                        permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                    ),
                ),
            ),
        )
        state = state.apply(ChatAction.ProvidersLoaded(listOf(ProviderDiscovery(provider = "opencode"))))
        state = state.apply(ChatAction.ModelsLoaded("opencode", listOf(ProviderModel(id = "m1"))))
        state = state.apply(ChatAction.ErrorBanner("boom"))
        state = state.apply(ChatAction.ConnectionChanged(true))
        assertNotNull(state.thread?.pendingPermissions?.firstOrNull())
        val previousGeneration = state.connectionGeneration

        val next = state.apply(ChatAction.SwitchEnvironment("env-2", "Env Two"))

        assertEquals("env-2", next.environmentId)
        assertEquals("Env Two", next.environmentName)
        assertEquals(previousGeneration + 1, next.connectionGeneration)
        assertFalse(next.isConnected)
        assertNull(next.permissions)
        assertTrue(next.projects.isEmpty())
        assertTrue(next.activeSessionIds.isEmpty())
        assertNull(next.selectedSessionId)
        assertNull(next.thread)
        assertTrue(next.draftsBySession.isEmpty())
        assertTrue(next.providers.isEmpty())
        assertTrue(next.modelsByProvider.isEmpty())
        assertNull(next.errorBanner)
        assertTrue(next.isLoadingWorkspace)
    }

    @Test
    fun selectSessionRestoresPerSessionDrafts() {
        val sessions = listOf(testSession(id = "s1"), testSession(id = "s2"))
        var state = testWorkspace(sessions = sessions).apply(ChatAction.SelectSession("s1"))
        assertTrue(state.thread?.isLoadingHistory == true)
        assertEquals("", state.thread?.draft)

        state = state.apply(ChatAction.DraftChanged("draft one"))
        assertEquals("draft one", state.thread?.draft)
        assertEquals("draft one", state.draftsBySession["s1"])

        state = state.apply(ChatAction.SelectSession("s2"))
        assertEquals("s2", state.selectedSessionId)
        assertEquals("", state.thread?.draft)
        assertEquals("draft one", state.draftsBySession["s1"])

        state = state.apply(ChatAction.DraftChanged("draft two"))
        state = state.apply(ChatAction.SelectSession("s1"))
        assertEquals("s1", state.selectedSessionId)
        assertEquals("draft one", state.thread?.draft)
        assertEquals("draft two", state.draftsBySession["s2"])
        assertEquals("s1", state.thread?.session?.id)
    }

    @Test
    fun selectSessionNullClearsSelectionButKeepsDrafts() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("keep me"))
        state = state.apply(ChatAction.SelectSession(null))

        assertNull(state.selectedSessionId)
        assertNull(state.thread)
        assertEquals("keep me", state.draftsBySession["sess-1"])
    }

    @Test
    fun selectSessionUsesProvidedSessionWhenNotInGroups() {
        val external = testSession(id = "external", title = "External")
        val state = selectedWorkspace().apply(ChatAction.SelectSession("external", external))

        assertEquals("external", state.selectedSessionId)
        assertEquals(external, state.thread?.session)
    }

    @Test
    fun sendLifecycleTracksSendingConfirmedUncertainAndDismiss() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("hello"))
        state = state.apply(ChatAction.SendStarted("hello"))

        val sending = assertIs<SendState.Sending>(state.thread?.sendState)
        assertEquals("hello", sending.submittedText)
        assertEquals("", state.thread?.draft)
        assertFalse(state.draftsBySession.containsKey("sess-1"))
        val optimistic = state.thread?.messages?.last()
        assertEquals("user", optimistic?.role)
        assertEquals("hello", optimistic?.body)
        assertTrue(optimistic?.id?.startsWith("local-") == true)

        state = state.apply(ChatAction.SendConfirmed)
        assertEquals(SendState.Idle, state.thread?.sendState)

        state = state.apply(ChatAction.SendUncertain("hello", "timeout"))
        val unknown = assertIs<SendState.DeliveryUnknown>(state.thread?.sendState)
        assertEquals("hello", unknown.submittedText)
        assertEquals("timeout", unknown.error)

        state = state.apply(ChatAction.DismissSendState)
        assertEquals(SendState.Idle, state.thread?.sendState)
    }

    @Test
    fun busyRejectionPreservesActiveTurnAndDraft() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "partial", turnId = "turn-1", index = 0))
        assertEquals("partial", state.thread?.liveTurn?.streamingText)

        state = state.apply(ChatAction.DraftChanged("retry me"))
        state = state.apply(ChatAction.SendStarted("retry me"))
        state = state.apply(ChatAction.SendRejectedBusy("retry me"))

        val busy = assertIs<SendState.BusyPromptQueue>(state.thread?.sendState)
        assertEquals("retry me", busy.submittedText)
        assertEquals("retry me", state.thread?.draft)
        assertEquals("retry me", state.draftsBySession["sess-1"])
        val live = state.thread?.liveTurn
        assertNotNull(live)
        assertEquals("partial", live.streamingText)
        assertFalse(live.isDone)
        assertEquals(0, live.lastIndex)
        assertTrue(state.thread?.messages.orEmpty().none { it.id.startsWith("local-") })
    }

    @Test
    fun errorBannersCanTargetWorkspaceOrThread() {
        var state = selectedWorkspace()
        state = state.apply(ChatAction.ErrorBanner("workspace oops"))
        assertEquals("workspace oops", state.errorBanner)
        assertNull(state.thread?.errorBanner)

        state = state.apply(ChatAction.ErrorBanner("thread oops", sessionId = "sess-1"))
        assertEquals("thread oops", state.thread?.errorBanner)
        assertEquals("workspace oops", state.errorBanner)

        state = state.apply(ChatAction.DismissError(sessionId = "sess-1"))
        assertNull(state.thread?.errorBanner)
        assertEquals("workspace oops", state.errorBanner)

        state = state.apply(ChatAction.DismissError())
        assertNull(state.errorBanner)
        assertNull(state.thread?.errorBanner)
    }

    @Test
    fun sessionUpdatedRefreshesGroupAndThreadAndAttachesNewSessions() {
        var state = selectedWorkspace()
        val renamed = testSession(title = "Renamed")
        state = state.apply(ChatAction.SessionUpdated(renamed))

        assertEquals("Renamed", state.thread?.session?.title)
        assertEquals("Renamed", state.projects.first().sessions.first().title)

        val attachedByRepo = testSession(id = "sess-2", title = "New")
        state = state.apply(ChatAction.SessionUpdated(attachedByRepo, repoPath = "/repo"))
        assertEquals(listOf("sess-2", "sess-1"), state.projects.first().sessions.map { it.id })

        val attachedByBoard = testSession(id = "sess-3", boardId = "board-1")
        state = state.apply(ChatAction.SessionUpdated(attachedByBoard))
        assertEquals(listOf("sess-3", "sess-2", "sess-1"), state.projects.first().sessions.map { it.id })

        val unattached = testSession(id = "sess-4", boardId = "other-board")
        state = state.apply(ChatAction.SessionUpdated(unattached, repoPath = "/elsewhere"))
        assertEquals(listOf("sess-3", "sess-2", "sess-1"), state.projects.first().sessions.map { it.id })
    }

    @Test
    fun sessionRemovedDropsSessionSelectionAndDraft() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("bye"))
        state = state.apply(ChatAction.SessionRemoved("sess-1"))

        assertTrue(state.projects.first().sessions.isEmpty())
        assertNull(state.selectedSessionId)
        assertNull(state.thread)
        assertFalse(state.draftsBySession.containsKey("sess-1"))
        assertFalse(state.activeSessionIds.contains("sess-1"))
    }

    @Test
    fun permissionAndQuestionAnsweredClearPendingPrompts() {
        var state = selectedWorkspace()
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "permission",
                    status = "pending",
                    taskId = "perm-1",
                    permission = PermissionRequest(id = "perm-1", sessionId = "sess-1", action = "execute"),
                ),
                index = 0,
            ),
        )
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "question",
                    status = "pending",
                    taskId = "q-1",
                    question = QuestionRequest(id = "q-1", sessionId = "sess-1", title = "Where?"),
                ),
                index = 1,
            ),
        )
        assertEquals(listOf("perm-1"), state.thread?.pendingPermissions?.map { it.id })
        assertEquals(listOf("q-1"), state.thread?.pendingQuestions?.map { it.id })

        state = state.apply(ChatAction.PermissionAnswered("perm-1"))
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
        assertEquals(listOf("q-1"), state.thread?.pendingQuestions?.map { it.id })

        state = state.apply(ChatAction.QuestionAnswered("q-1"))
        assertTrue(state.thread?.pendingQuestions.orEmpty().isEmpty())
    }

    @Test
    fun activeSessionsHelperTracksActiveIdsAndEvents() {
        val sessions = listOf(testSession(id = "s1"), testSession(id = "s2"))
        var state = testWorkspace(sessions = sessions, activeIds = setOf("s2"))
        assertEquals(listOf("s2"), state.activeSessions.map { it.id })

        state = state.event(textPatch(reply = "hi", sessionId = "s1", turnId = "turn-1", index = 0))
        assertEquals(listOf("s1", "s2"), state.activeSessions.map { it.id })

        state = state.event(
            io.w4y.fabrik.core.protocol.FabrikEvent.ChatDone(
                2L,
                io.w4y.fabrik.core.protocol.CanvasChatDoneEvent(sessionId = "s1", turnId = "turn-1"),
            ),
        )
        assertEquals(listOf("s2"), state.activeSessions.map { it.id })
    }
}
