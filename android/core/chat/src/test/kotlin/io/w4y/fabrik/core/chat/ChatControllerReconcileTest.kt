package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatHistoryChangedEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.PatchEvent
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withContext
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@Suppress("TooManyFunctions")
class ChatControllerReconcileTest {
    @Test
    fun reselectingThreadKeepsNewSnapshotBufferAndCancelsOldRead() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        val old = CompletableDeferred<List<ChatMessage>>()
        val fresh = CompletableDeferred<List<ChatMessage>>()
        val stopped = CompletableDeferred<Unit>()
        gateway.historyHandler = { _, _ ->
            try {
                old.await()
            } finally {
                stopped.complete(Unit)
            }
        }
        openSession(controller)
        controller.updateDraft("keep")
        gateway.historyHandler = { _, _ -> emptyList() }
        openSession(controller, "sess-2")
        gateway.historyHandler = { _, _ -> fresh.await() }
        openSession(controller)
        gateway.eventsFlow.emit(textPatch(reply = "live", turnId = "turn-1", index = 0))
        advanceUntilIdle()
        val cancelled = stopped.isCompleted
        old.complete(emptyList())
        advanceUntilIdle()
        val loading = assertNotNull(controller.state.value.thread)
        fresh.complete(listOf(ChatMessage(id = "new", sessionId = "sess-1", role = "user", body = "hi")))
        advanceUntilIdle()
        controller.close()
        assertTrue(cancelled)
        assertTrue(loading.isLoadingHistory)
        assertNull(loading.liveTurn)
        val thread = assertNotNull(controller.state.value.thread)
        assertEquals("new", thread.messages.single().id)
        assertEquals("live", thread.liveTurn?.streamingText)
        assertEquals("keep", thread.draft)
    }

    @Test
    fun previousSelectionHistoryErrorDoesNotBecomeWorkspaceError() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        val old = CompletableDeferred<List<ChatMessage>>()
        gateway.historyHandler = { _, _ -> withContext(NonCancellable) { old.await() } }
        openSession(controller)
        gateway.historyHandler = { _, _ -> emptyList() }
        openSession(controller, "sess-2")
        old.completeExceptionally(IllegalStateException("old history failed"))
        advanceUntilIdle()
        controller.close()
        assertNull(controller.state.value.errorBanner)
        assertNull(controller.state.value.thread?.errorBanner)
    }

    @Test
    fun previousRefreshCannotOverwriteReselectedThread() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        val old = CompletableDeferred<List<ChatMessage>>()
        gateway.historyHandler = { _, _ -> withContext(NonCancellable) { old.await() } }
        gateway.resyncFlow.emit(Unit)
        advanceUntilIdle()
        gateway.historyHandler = { id, _ ->
            listOf(ChatMessage(id = "new", sessionId = id, role = "user", body = "hi"))
        }
        openSession(controller, "sess-2")
        openSession(controller)
        old.complete(emptyList())
        advanceUntilIdle()
        controller.close()
        assertEquals(listOf("new"), controller.state.value.thread?.messages?.map { it.id })
    }

    @Test
    fun environmentSwitchDropsDelayedHistoryFromPreviousHost() = runTest {
        val historyGate = CompletableDeferred<List<ChatMessage>>()
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession(id = "sess-a"))
        gateway.historyHandler = { _, _ -> historyGate.await() }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-a", "A")
        advanceUntilIdle()
        controller.selectSession("sess-a")
        advanceUntilIdle()
        val generationA = controller.state.value.connectionGeneration
        assertEquals("sess-a", controller.state.value.selectedSessionId)

        gateway.projects = listOf(CanvasProject(id = "p-b", title = "B", repoPath = "/repo-b"))
        gateway.projectSessionsHandler = { listOf(testSession(id = "sess-b", boardId = "board-b")) }
        gateway.historyHandler = { _, _ -> emptyList() }
        controller.bindEnvironment("env-b", "B")
        advanceUntilIdle()
        assertEquals("env-b", controller.state.value.environmentId)
        assertEquals("sess-b", controller.state.value.projects.first().sessions.first().id)

        historyGate.complete(
            listOf(ChatMessage(id = "m-a", sessionId = "sess-a", role = "assistant", body = "stale")),
        )
        advanceUntilIdle()

        val state = controller.state.value
        assertEquals("env-b", state.environmentId)
        assertEquals(generationA + 1, state.connectionGeneration)
        assertNull(state.selectedSessionId)
        assertNull(state.thread)
        assertEquals(listOf("p-b"), state.projects.map { it.project.id })
        assertTrue(state.projects.first().sessions.none { it.id == "sess-a" })
        controller.close()
    }

    @Test
    fun refreshCoalescesGesturesAndReleasesTheLoaderOnEnvironmentChange() = runTest {
        val gateway = FakeChatGateway()
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("a")
        advanceUntilIdle()
        val delayed = CompletableDeferred<List<CanvasProject>>()
        var requests = 0
        gateway.recentRepos = emptyList()
        gateway.projectsHandler = {
            requests++
            if (requests == 1) delayed.await() else emptyList()
        }
        controller.refreshWorkspace()
        controller.refreshWorkspace()
        advanceUntilIdle()
        assertTrue(controller.state.value.isRefreshing)
        assertEquals(1, requests)
        controller.bindEnvironment("b")
        advanceUntilIdle()
        assertEquals(2, requests)
        assertFalse(controller.state.value.isRefreshing)
        assertFalse(controller.state.value.isLoadingWorkspace)
        controller.refreshWorkspace()
        advanceUntilIdle()
        assertEquals(3, requests)
        assertFalse(controller.state.value.isRefreshing)
        controller.close()
    }

    @Test
    fun environmentSwitchDropsDelayedWorkspaceFromPreviousHost() = runTest {
        val projectsGate = CompletableDeferred<List<CanvasProject>>()
        val gateway = FakeChatGateway()
        var phase = 0
        gateway.projectsHandler = {
            if (phase == 0) {
                projectsGate.await()
            } else {
                listOf(CanvasProject(id = "p-b", title = "B", repoPath = "/repo-b"))
            }
        }
        gateway.projectSessionsHandler = { emptyList() }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-a", "A")
        advanceUntilIdle()

        phase = 1
        controller.bindEnvironment("env-b", "B")
        advanceUntilIdle()
        assertEquals(listOf("p-b"), controller.state.value.projects.map { it.project.id })

        projectsGate.complete(listOf(CanvasProject(id = "p-a", title = "A", repoPath = "/repo-a")))
        advanceUntilIdle()
        assertEquals(listOf("p-b"), controller.state.value.projects.map { it.project.id })
        assertEquals("env-b", controller.state.value.environmentId)
        controller.close()
    }

    @Test
    fun resyncSignalReloadsHistoryAndClearsStaleLiveTurn() = runTest {
        val gateway = FakeChatGateway()
        var active: ActiveChatTurn? = ActiveChatTurn(
            turnId = "turn-1",
            events = listOf(PatchEvent(kind = "text", reply = "Hel")),
            lastIndex = 0,
            active = true,
        )
        gateway.activeTurnHandler = { active }
        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "one"))
        }
        val controller = bootController(gateway)
        openSession(controller)
        assertEquals("Hel", controller.state.value.thread?.liveTurn?.streamingText)

        active = null
        gateway.historyHandler = { _, _ ->
            listOf(
                ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "one"),
                ChatMessage(id = "m2", sessionId = "sess-1", role = "assistant", body = "Hel"),
            )
        }
        gateway.resyncFlow.emit(Unit)
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("m1", "m2"), thread.messages.map { it.id })
        assertNull(thread.liveTurn)
        controller.close()
    }

    @Test
    fun historyChangedEventTriggersCleanHistoryReplacement() = runTest {
        val gateway = FakeChatGateway()
        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "one"))
        }
        val controller = bootController(gateway)
        openSession(controller)
        assertEquals(listOf("m1"), controller.state.value.thread?.messages?.map { it.id })

        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "m2", sessionId = "sess-1", role = "user", body = "rewritten"))
        }
        gateway.eventsFlow.emit(
            FabrikEvent.ChatHistoryChanged(
                5L,
                CanvasChatHistoryChangedEvent(sessionId = "sess-1", reason = "rewind"),
            ),
        )
        advanceUntilIdle()

        assertEquals(listOf("m2"), controller.state.value.thread?.messages?.map { it.id })
        assertTrue(gateway.historyCalls.size >= 2)
        controller.close()
    }

    @Test
    fun unfamiliarTurnPatchTriggersPendingRefreshAndCapturesPersistedHistory() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "u1", sessionId = "sess-1", role = "user", body = "desktop prompt"))
        }
        gateway.activeTurnHandler = {
            ActiveChatTurn(
                turnId = "turn-2",
                events = listOf(PatchEvent(kind = "text", reply = "Hi")),
                lastIndex = 0,
                active = true,
            )
        }

        gateway.eventsFlow.emit(textPatch(reply = "Hi", turnId = "turn-2", index = 0))
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("u1"), thread.messages.map { it.id })
        val live = assertNotNull(thread.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertEquals("Hi", live.streamingText)
        assertFalse(live.hasPendingRefresh)
        assertTrue(gateway.historyCalls.size >= 2)
        controller.close()
    }

    @Test
    fun historyFailureSurfacesBannerWithoutRefreshStorm() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.historyHandler = { _, _ -> throw IllegalStateException("history down") }

        gateway.eventsFlow.emit(textPatch(reply = "Hi", turnId = "turn-2", index = 0))
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals("history down", thread.errorBanner)
        assertEquals("Hi", thread.liveTurn?.streamingText)
        assertTrue(thread.liveTurn?.hasPendingRefresh == true)
        assertEquals(2, gateway.historyCalls.size)
        controller.close()
    }

    @Test
    fun unfamiliarTurnPatchKeepsLiveTurnWhenTurnSnapshotIsEmpty() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "u1", sessionId = "sess-1", role = "user", body = "desktop prompt"))
        }

        gateway.eventsFlow.emit(textPatch(reply = "Hi", turnId = "turn-2", index = 0))
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("u1"), thread.messages.map { it.id })
        val live = assertNotNull(thread.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertEquals("Hi", live.streamingText)
        assertFalse(live.hasPendingRefresh)
        assertTrue(gateway.historyCalls.size >= 2)
        controller.close()
    }

    @Test
    fun reconnectRefreshesWithoutAutoSendingDraftOrUnknownDelivery() = runTest {
        val gateway = FakeChatGateway()
        gateway.sendHandler = { _, _ -> throw IllegalStateException("timeout") }
        val controller = bootController(gateway)
        openSession(controller)

        controller.updateDraft("hi")
        controller.sendMessage()
        advanceUntilIdle()
        assertIs<SendState.DeliveryUnknown>(controller.state.value.thread?.sendState)
        assertEquals(1, gateway.sent.size)
        val listCallsBefore = gateway.calls.count { it == "listProjects" }

        controller.updateDraft("still here")
        gateway.connectionFlow.value = false
        advanceUntilIdle()
        assertFalse(controller.state.value.isConnected)

        gateway.connectionFlow.value = true
        gateway.resyncFlow.emit(Unit)
        advanceUntilIdle()

        val state = controller.state.value
        assertTrue(state.isConnected)
        assertEquals(1, gateway.sent.size)
        assertEquals("still here", state.thread?.draft)
        assertIs<SendState.DeliveryUnknown>(state.thread?.sendState)
        assertTrue(gateway.calls.count { it == "listProjects" } > listCallsBefore)
        controller.close()
    }

    @Test
    fun createNewChatStartsSessionAndSelectsIt() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        gateway.startHandler = { boardId, provider, model ->
            ACPSession(id = "s-new", boardId = boardId, provider = provider, model = model)
        }

        controller.createNewChat("/repo", "opencode", "m1", "build", "high", "full")
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("ensureProjectBoard:/repo"))
        assertTrue(gateway.calls.contains("startWithOptions:board-for-/repo:opencode:m1:build:high:full"))
        assertEquals("s-new", controller.state.value.selectedSessionId)
        assertEquals("s-new", controller.state.value.thread?.session?.id)
        assertTrue(controller.state.value.projects.first().sessions.any { it.id == "s-new" })
        controller.close()
    }

    @Test
    fun viewOnlyDeviceCannotChatOrCreateNewChat() = runTest {
        val gateway = FakeChatGateway()
        gateway.permissionsFlow.value = viewPermissions()
        val controller = bootController(gateway)
        openSession(controller)
        assertFalse(controller.state.value.canChat)

        controller.updateDraft("hi")
        controller.sendMessage()
        controller.createNewChat("/repo", "opencode", "m1")
        advanceUntilIdle()

        assertTrue(gateway.sent.isEmpty())
        assertTrue(gateway.calls.none { it.startsWith("ensureProjectBoard") })
        assertEquals("Chat permission is required", controller.state.value.thread?.errorBanner)
        assertNotNull(controller.state.value.errorBanner)
        controller.close()
    }

    @Test
    fun sessionSettingsForkCompactAndDeleteUpdateState() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.updateHandler = { sessionId ->
            ACPSession(id = sessionId, boardId = "board-1", title = "Updated", provider = "openai", model = "gpt")
        }

        controller.setProvider("openai", "gpt")
        controller.setThinking("high")
        controller.setAgent("build")
        controller.setAccessMode("full")
        controller.renameSession("New title")
        controller.compactSession()
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("setProvider:sess-1:openai:gpt"))
        assertTrue(gateway.calls.contains("setThinking:sess-1:high"))
        assertTrue(gateway.calls.contains("setAgent:sess-1:build"))
        assertTrue(gateway.calls.contains("setAccessMode:sess-1:full"))
        assertTrue(gateway.calls.contains("rename:sess-1:New title"))
        assertTrue(gateway.calls.contains("compact:sess-1"))
        assertEquals("Updated", controller.state.value.thread?.session?.title)

        gateway.forkHandler = { _, _ -> ACPSession(id = "forked-session", boardId = "board-1") }
        controller.forkSession("m1")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("fork:sess-1:m1"))
        assertEquals("forked-session", controller.state.value.selectedSessionId)
        assertEquals("forked-session", controller.state.value.thread?.session?.id)

        controller.archiveSession(true)
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("archive:forked-session:true"))
        assertNull(controller.state.value.selectedSessionId)
        assertNull(controller.state.value.thread)
        assertTrue(
            controller.state.value.projects.none { group ->
                group.sessions.any { it.id == "forked-session" }
            },
        )

        controller.selectSession("sess-1")
        advanceUntilIdle()
        controller.deleteSession()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("close:sess-1"))
        assertNull(controller.state.value.selectedSessionId)
        assertNull(controller.state.value.thread)
        controller.close()
    }

    @Test
    fun loadOlderHistoryRequestsNextPageAndMergesCleanly() = runTest {
        val gateway = FakeChatGateway()
        val page50 = List(50) { ChatMessage(id = "m$it", sessionId = "sess-1", role = "assistant", body = "b") }
        val page70 = List(70) { ChatMessage(id = "m$it", sessionId = "sess-1", role = "assistant", body = "b") }
        gateway.historyHandler = { _, limit -> if (limit <= 50) page50 else page70 }
        val controller = bootController(gateway)
        openSession(controller)
        assertEquals(50, controller.state.value.thread?.messages?.size)
        assertTrue(controller.state.value.thread?.canLoadMore == true)

        controller.loadOlderHistory()
        advanceUntilIdle()

        assertEquals(listOf("sess-1" to 50, "sess-1" to 100), gateway.historyCalls)
        assertEquals(70, controller.state.value.thread?.messages?.size)
        assertEquals(100, controller.state.value.thread?.historyLimit)
        assertFalse(controller.state.value.thread?.canLoadMore == true)
        controller.close()
    }

    @Test
    fun draftMovesBetweenSessionsInController() = runTest {
        val gateway = FakeChatGateway()
        val andAnother = testSession(id = "sess-2")
        gateway.serveProject(testSession(), andAnother)
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        openSession(controller, "sess-1")
        controller.updateDraft("draft one")
        controller.selectSession(null)
        assertNull(controller.state.value.thread)
        assertEquals("draft one", controller.state.value.draftsBySession["sess-1"])
        openSession(controller, "sess-2")
        assertEquals("", controller.state.value.thread?.draft)
        controller.updateDraft("draft two")
        openSession(controller, "sess-1")
        assertEquals("draft one", controller.state.value.thread?.draft)
        assertEquals("draft two", controller.state.value.draftsBySession["sess-2"])
        controller.close()
    }

    @Test
    fun loadModelsEmitsLoadedModelsAndErrorsSetBanner() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        gateway.modelsHandler = { provider ->
            listOf(io.w4y.fabrik.core.protocol.ProviderModel(id = "$provider-model", label = "Model"))
        }
        controller.loadModels("opencode")
        advanceUntilIdle()
        assertEquals(
            listOf("opencode-model"),
            controller.state.value.modelsByProvider["opencode"]?.map { it.id },
        )

        gateway.modelsHandler = { throw IllegalStateException("models failed") }
        controller.loadModels("opencode")
        advanceUntilIdle()
        assertEquals("models failed", controller.state.value.errorBanner)
        controller.close()
    }
}

