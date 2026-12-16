package io.w4y.fabrik.core.chat

import app.cash.turbine.test
import io.w4y.fabrik.core.chat.controller.ChatBusyException
import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatHistoryChangedEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.QuestionRequest
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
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
class ChatControllerTest {

    @Test
    fun bindEnvironmentLoadsWorkspaceAndEmitsEnvironmentSwitch() = runTest {
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession())
        gateway.activeSessions = listOf(ActiveChatSession(sessionId = "sess-1"))
        gateway.discovery = listOf(ProviderDiscovery(provider = "opencode"))
        val controller = ChatController(gateway, this)

        controller.state.test {
            assertNull(awaitItem().environmentId)
            controller.bindEnvironment("env-1", "Env One")
            val switched = awaitItem()
            assertEquals("env-1", switched.environmentId)
            assertEquals(1L, switched.connectionGeneration)
            cancelAndIgnoreRemainingEvents()
        }

        advanceUntilIdle()
        val state = controller.state.value
        assertEquals("Env One", state.environmentName)
        assertTrue(state.isConnected)
        assertTrue(state.canChat)
        assertTrue(state.canEdit)
        assertFalse(state.isLoadingWorkspace)
        assertEquals(1, state.projects.size)
        assertEquals(listOf("sess-1"), state.projects.first().sessions.map { it.id })
        assertFalse(state.projects.first().isLoading)
        assertEquals(setOf("sess-1"), state.activeSessionIds)
        assertEquals(listOf("opencode"), state.providers.map { it.provider })
        controller.close()
    }

    @Test
    fun selectSessionBuffersPatchesDuringSnapshotLoadAndAppliesOnlyNewerIndexes() = runTest {
        val historyGate = CompletableDeferred<List<ChatMessage>>()
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession())
        gateway.historyHandler = { _, _ -> historyGate.await() }
        gateway.activeTurnHandler = {
            ActiveChatTurn(
                turnId = "turn-1",
                events = listOf(PatchEvent(kind = "text", reply = "Hello")),
                lastIndex = 0,
                active = true,
            )
        }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        controller.selectSession("sess-1")
        advanceUntilIdle()
        assertEquals("sess-1", controller.state.value.selectedSessionId)
        assertTrue(controller.state.value.thread?.isLoadingHistory == true)

        gateway.eventsFlow.emit(textPatch(reply = " world", turnId = "turn-1", index = 1))
        gateway.eventsFlow.emit(textPatch(reply = "DUP", turnId = "turn-1", index = 0))
        advanceUntilIdle()
        assertNull(controller.state.value.thread?.liveTurn)

        historyGate.complete(listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "Hi")))
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        val live = assertNotNull(thread.liveTurn)
        assertEquals("Hello world", live.streamingText)
        assertEquals(1, live.lastIndex)
        assertEquals(listOf("m1"), thread.messages.map { it.id })
        assertFalse(thread.isLoadingHistory)
        assertFalse(live.hasPendingRefresh)
        controller.close()
    }

    @Test
    fun sendStreamsThenDoneReconcilesHistoryWithoutDuplicates() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        val persisted = listOf(
            ChatMessage(id = "u1", sessionId = "sess-1", role = "user", body = "hi"),
            ChatMessage(id = "a1", sessionId = "sess-1", role = "assistant", body = "Hello!"),
        )
        gateway.historyHandler = { _, _ -> persisted }
        gateway.sendHandler = { sessionId, _ ->
            gateway.eventsFlow.emit(textPatch(reply = "Hello!", sessionId = sessionId, turnId = "turn-1", index = 0))
            gateway.eventsFlow.emit(
                FabrikEvent.ChatDone(2L, CanvasChatDoneEvent(sessionId = sessionId, turnId = "turn-1")),
            )
        }

        controller.updateDraft("hi")
        controller.sendMessage()
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("u1", "a1"), thread.messages.map { it.id })
        assertEquals(1, thread.messages.count { it.body == "hi" })
        assertEquals(1, thread.messages.count { it.body == "Hello!" })
        assertTrue(thread.messages.none { it.id.startsWith("local-") })
        assertNull(thread.liveTurn)
        assertEquals(SendState.Idle, thread.sendState)
        assertEquals("", thread.draft)
        assertEquals(listOf("sess-1" to "hi"), gateway.sent)
        controller.close()
    }

    @Test
    fun busySendMovesToBusyPromptQueueAndPreservesDraft() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.sendHandler = { _, _ -> throw ChatBusyException() }

        controller.updateDraft("queue me")
        controller.sendMessage()
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        val busy = assertIs<SendState.BusyPromptQueue>(thread.sendState)
        assertEquals("queue me", busy.submittedText)
        assertEquals("queue me", thread.draft)
        assertEquals("queue me", controller.state.value.draftsBySession["sess-1"])
        assertTrue(thread.messages.none { it.id.startsWith("local-") })
        assertTrue(gateway.enqueued.isEmpty())
        assertEquals(listOf("sess-1" to "queue me"), gateway.sent)
        controller.close()
    }

    @Test
    fun busyMessagePatternIsAlsoTreatedAsBusyRejection() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.sendHandler = { _, _ ->
            throw IllegalStateException("fabrik: [turn_in_flight] session already has an active turn")
        }

        controller.updateDraft("again")
        controller.sendMessage()
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertIs<SendState.BusyPromptQueue>(thread.sendState)
        assertTrue(gateway.enqueued.isEmpty())
        controller.close()
    }

    @Test
    fun uncertainSendMovesToDeliveryUnknownAndRefreshesHistoryAndQueue() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        val persisted = listOf(ChatMessage(id = "u1", sessionId = "sess-1", role = "user", body = "hi"))
        gateway.historyHandler = { _, _ -> persisted }
        gateway.sendHandler = { _, _ -> throw IllegalStateException("network down") }

        controller.updateDraft("hi")
        controller.sendMessage()
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        val unknown = assertIs<SendState.DeliveryUnknown>(thread.sendState)
        assertEquals("hi", unknown.submittedText)
        assertEquals("network down", unknown.error)
        assertEquals(listOf("u1"), thread.messages.map { it.id })
        assertTrue(gateway.historyCalls.size >= 2)
        assertTrue(gateway.calls.count { it == "listQueue:sess-1" } >= 2)
        assertEquals(listOf("sess-1" to "hi"), gateway.sent)
        controller.close()
    }

    @Test
    fun queueSteerInterruptCancelAndRemoveQueuedReachGateway() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        val queued = ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "next")
        gateway.queueHandler = { sessionId ->
            CanvasChatQueueEvent(sessionId = sessionId, items = listOf(queued), paused = true, canSteer = true)
        }

        controller.updateDraft("next")
        controller.queueMessage("next")
        advanceUntilIdle()

        assertEquals(listOf("sess-1" to "next"), gateway.enqueued)
        assertEquals("", controller.state.value.thread?.draft)
        assertEquals(listOf("q-1"), controller.state.value.thread?.queue?.map { it.id })
        assertTrue(controller.state.value.thread?.queuePaused == true)
        assertTrue(controller.state.value.thread?.canSteer == true)

        controller.steerMessage("now")
        advanceUntilIdle()
        assertEquals(listOf("sess-1" to "now"), gateway.steered)

        controller.removeQueued("q-1")
        controller.resumeQueue()
        controller.interrupt()
        controller.cancel()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("removeQueued:sess-1:q-1"))
        assertTrue(gateway.calls.contains("resumeQueue:sess-1"))
        assertTrue(gateway.calls.contains("interrupt:sess-1"))
        assertTrue(gateway.calls.contains("cancel:sess-1"))
        controller.close()
    }

    @Test
    fun permissionAndQuestionRepliesClearPendingPromptsAndCallGateway() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        gateway.activeTurnHandler = {
            ActiveChatTurn(
                turnId = "turn-1",
                events = listOf(
                    PatchEvent(
                        kind = "permission",
                        status = "pending",
                        taskId = "perm-1",
                        permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                    ),
                    PatchEvent(
                        kind = "question",
                        status = "pending",
                        taskId = "q-1",
                        question = QuestionRequest(id = "q-1", sessionId = "sess-1"),
                    ),
                ),
                lastIndex = 1,
                active = true,
            )
        }
        gateway.eventsFlow.emit(
            chatPatch(
                patch = PatchEvent(
                    kind = "permission",
                    status = "pending",
                    taskId = "perm-1",
                    permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                ),
                index = 0,
            ),
        )
        gateway.eventsFlow.emit(
            chatPatch(
                patch = PatchEvent(
                    kind = "question",
                    status = "pending",
                    taskId = "q-1",
                    question = QuestionRequest(id = "q-1", sessionId = "sess-1"),
                ),
                index = 1,
            ),
        )
        advanceUntilIdle()
        assertEquals(listOf("perm-1"), controller.state.value.thread?.pendingPermissions?.map { it.id })
        assertEquals(listOf("q-1"), controller.state.value.thread?.pendingQuestions?.map { it.id })

        controller.replyPermission("perm-1", "allow", "ok")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("replyPermission:sess-1:perm-1:allow:ok"))
        assertTrue(controller.state.value.thread?.pendingPermissions.orEmpty().isEmpty())

        controller.replyQuestion("q-1", "{\"env\":\"prod\"}")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("replyQuestion:sess-1:q-1:{\"env\":\"prod\"}"))
        assertTrue(controller.state.value.thread?.pendingQuestions.orEmpty().isEmpty())

        gateway.eventsFlow.emit(
            chatPatch(
                patch = PatchEvent(
                    kind = "question",
                    status = "pending",
                    taskId = "q-2",
                    question = QuestionRequest(id = "q-2", sessionId = "sess-1"),
                ),
                index = 2,
            ),
        )
        advanceUntilIdle()
        controller.rejectQuestion("q-2")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("rejectQuestion:sess-1:q-2"))
        assertTrue(controller.state.value.thread?.pendingQuestions.orEmpty().isEmpty())
        controller.close()
    }

    @Test
    fun nonSelectedThreadRenameArchiveDeleteKeepSelectionAndDoNotFlashErrors() = runTest {
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession(id = "sess-1"), testSession(id = "sess-2"))
        gateway.updateHandler = { sessionId ->
            ACPSession(
                id = sessionId,
                boardId = "board-1",
                title = "Renamed",
                provider = "opencode",
                model = "model-1",
            )
        }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()
        openSession(controller, "sess-1")

        controller.renameSession("Renamed", "sess-2")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("rename:sess-2:Renamed"))
        assertEquals("sess-1", controller.state.value.selectedSessionId)
        assertEquals("sess-1", controller.state.value.thread?.session?.id)
        assertNull(controller.state.value.errorBanner)
        assertNull(controller.state.value.thread?.errorBanner)

        controller.archiveSession(true, "sess-2")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("archive:sess-2:true"))
        assertEquals("sess-1", controller.state.value.selectedSessionId)
        assertEquals("sess-1", controller.state.value.thread?.session?.id)
        assertTrue(
            controller.state.value.projects.none { group ->
                group.sessions.any { it.id == "sess-2" }
            },
        )
        assertNull(controller.state.value.errorBanner)

        controller.deleteSession("sess-2")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("close:sess-2"))
        assertEquals("sess-1", controller.state.value.selectedSessionId)
        assertEquals("sess-1", controller.state.value.thread?.session?.id)
        assertNull(controller.state.value.errorBanner)
        controller.close()
    }

    @Test
    fun initialBindWhileDisconnectedDoesNotLoadWorkspaceOrFlashNotConnected() = runTest {
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession())
        gateway.projectsHandler = {
            if (!gateway.connectionFlow.value) error("not connected")
            gateway.projects
        }
        gateway.connectionFlow.value = false
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        assertFalse(controller.state.value.isConnected)
        assertNull(controller.state.value.errorBanner)
        assertTrue(controller.state.value.projects.isEmpty())
        assertTrue(gateway.calls.none { it == "listProjects" })

        gateway.connectionFlow.value = true
        gateway.resyncFlow.emit(Unit)
        advanceUntilIdle()

        assertTrue(controller.state.value.isConnected)
        assertNull(controller.state.value.errorBanner)
        assertEquals(1, controller.state.value.projects.size)
        assertEquals(1, gateway.calls.count { it == "listProjects" })
        controller.close()
    }

}
