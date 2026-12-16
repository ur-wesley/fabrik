package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.ThreadWorktreeInfo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@Suppress("TooManyFunctions")
class ComposerControllerTest {

    private fun attachment(id: String = "a1", size: Long = 1024L): ChatAttachment = ChatAttachment(
        id = id,
        name = "$id.txt",
        mimeType = "text/plain",
        size = size,
        kind = "file",
        textContent = "hello",
    )

    @Test
    fun addAttachmentValidatesLimitsAndRemoveClears() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        assertNull(controller.addAttachment(attachment("a1")))
        assertEquals(listOf("a1"), controller.state.value.selectedAttachments.map { it.id })

        val tooBig = controller.addAttachment(attachment("big", size = 10L * 1024 * 1024 + 1L))
        assertNotNull(tooBig)
        assertTrue(tooBig.contains("10 MB"))
        assertEquals(listOf("a1"), controller.state.value.selectedAttachments.map { it.id })

        assertNull(controller.addAttachment(attachment("b1", size = 9L * 1024 * 1024)))
        assertNull(controller.addAttachment(attachment("b2", size = 9L * 1024 * 1024)))
        val overTotal = controller.addAttachment(attachment("b3", size = 3L * 1024 * 1024))
        assertNotNull(overTotal)
        assertTrue(overTotal.contains("20 MB"))

        controller.removeAttachment("a1")
        assertEquals(listOf("b1", "b2"), controller.state.value.selectedAttachments.map { it.id })
        controller.clearAttachments()
        assertTrue(controller.state.value.selectedAttachments.isEmpty())
        controller.close()
    }

    @Test
    fun sendWithAttachmentsUsesAttachmentStreamAndClearsStagedAttachments() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        controller.addAttachment(attachment("a1", size = 2048L))
        controller.updateDraft("see attached")

        controller.sendMessage()
        advanceUntilIdle()

        val (sessionId, message, json) = gateway.sentWithAttachments.single()
        assertEquals("sess-1", sessionId)
        assertEquals("see attached", message)
        assertTrue(json.contains("\"id\":\"a1\""))
        assertTrue(gateway.sent.isEmpty())
        assertTrue(controller.state.value.selectedAttachments.isEmpty())
        assertEquals("", controller.state.value.thread?.draft)

        controller.addAttachment(attachment("a2"))
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals("", gateway.sentWithAttachments.last().second)
        assertTrue(gateway.sentWithAttachments.last().third.contains("\"id\":\"a2\""))
        controller.close()
    }

    @Test
    fun queueAndSteerAttachStagedAttachmentsAndClearOnSuccess() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.addAttachment(attachment("q1"))
        controller.updateDraft("later")
        controller.queueMessage("later")
        advanceUntilIdle()
        assertEquals(listOf("sess-1" to "later"), gateway.enqueued)
        assertTrue(gateway.enqueuedAttachments.single().contains("\"id\":\"q1\""))
        assertTrue(controller.state.value.selectedAttachments.isEmpty())

        controller.addAttachment(attachment("s1"))
        controller.updateDraft("now")
        controller.steerMessage("now")
        advanceUntilIdle()
        assertEquals(listOf("sess-1" to "now"), gateway.steered)
        assertTrue(gateway.steeredAttachments.single().contains("\"id\":\"s1\""))
        assertTrue(controller.state.value.selectedAttachments.isEmpty())
        controller.close()
    }

    @Test
    fun editQueuedRunsEditGatewayThenRestoresStashedDraft() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        controller.updateDraft("draft before")
        val item = ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "queued body")

        controller.startEditingQueued(item)
        assertEquals("q-1", controller.state.value.selectedEditingQueued?.id)
        assertEquals("queued body", controller.state.value.thread?.draft)
        assertEquals("draft before", controller.state.value.stashedDraftBySession["sess-1"])

        controller.updateDraft("edited body")
        controller.sendMessage()
        advanceUntilIdle()

        assertEquals(listOf(Triple("sess-1", "q-1", "edited body")), gateway.editedQueued)
        assertNull(controller.state.value.selectedEditingQueued)
        assertEquals("draft before", controller.state.value.thread?.draft)
        assertTrue(gateway.sent.isEmpty())
        controller.close()
    }

    @Test
    fun cancelEditingQueuedRestoresStashedDraft() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        controller.updateDraft("draft two")
        val item = ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "queued body")

        controller.startEditingQueued(item)
        controller.updateDraft("half edit")
        controller.cancelEditingQueued()

        assertNull(controller.state.value.selectedEditingQueued)
        assertEquals("draft two", controller.state.value.thread?.draft)
        assertEquals("draft two", controller.state.value.draftsBySession["sess-1"])
        assertTrue(gateway.editedQueued.isEmpty())
        controller.close()
    }

    @Test
    fun reorderAndSteerQueuedForwardToGateway() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.reorderQueued("q2", "q1")
        controller.steerQueued("q1")
        advanceUntilIdle()

        assertEquals(listOf(Triple("sess-1", "q2", "q1")), gateway.reorderedQueued)
        assertEquals(listOf("sess-1" to "q1"), gateway.steeredQueued)
        controller.close()
    }

    @Test
    fun pendingWorktreeCreatesWorktreeOnTurnZeroAndClearsFlag() = runTest {
        val gateway = FakeChatGateway()
        gateway.createWorktreeHandler = { _, _, _ -> ThreadWorktreeInfo("/wt", "feat/x", "main") }
        val controller = bootController(gateway)
        openSession(controller)
        controller.setPendingWorktree(true)
        assertTrue(controller.state.value.selectedPendingWorktree)

        controller.updateDraft("first turn")
        controller.sendMessage()
        advanceUntilIdle()

        assertEquals(listOf(Triple("board-1", "sess-1", "")), gateway.worktreeCalls)
        assertEquals(listOf("sess-1" to "first turn"), gateway.sent)
        assertTrue(!controller.state.value.selectedPendingWorktree)
        assertEquals("/wt", controller.state.value.thread?.session?.worktreePath)
        controller.close()
    }

    @Test
    fun pendingWorktreeIsIgnoredWhenHistoryExists() = runTest {
        val gateway = FakeChatGateway()
        gateway.historyHandler = { _, _ ->
            listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "old"))
        }
        val controller = bootController(gateway)
        openSession(controller)
        controller.setPendingWorktree(true)

        controller.updateDraft("later turn")
        controller.sendMessage()
        advanceUntilIdle()

        assertTrue(gateway.worktreeCalls.isEmpty())
        assertEquals(listOf("sess-1" to "later turn"), gateway.sent)
        controller.close()
    }

    @Test
    fun slashPlanSwitchesAgentAndSendsRestOrClearsBare() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.updateDraft("/plan add auth")
        controller.sendMessage()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("setAgent:sess-1:architect"))
        assertEquals(listOf("sess-1" to "add auth"), gateway.sent)
        assertEquals("", controller.state.value.thread?.draft)

        controller.updateDraft("/plan")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals(2, gateway.calls.count { it == "setAgent:sess-1:architect" })
        assertEquals(1, gateway.sent.size)
        assertEquals("", controller.state.value.thread?.draft)

        controller.updateDraft("/discuss trade-offs")
        controller.sendMessage()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("setAgent:sess-1:discuss"))
        assertEquals("trade-offs", gateway.sent.last().second)
        controller.close()
    }

    @Test
    fun slashBuildUsesDefaultPromptForBareCommand() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.updateDraft("/build")
        controller.sendMessage()
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("setAgent:sess-1:build"))
        assertEquals("Proceed with implementing the approved plan.", gateway.sent.single().second)

        controller.updateDraft("/verify")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals(
            "Run the project's test, lint, and build verification gates and report the results.",
            gateway.sent.last().second,
        )
        controller.close()
    }

    @Test
    fun slashRenameCompactClearTangentWorktreeAndAccept() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.updateDraft("/rename New Title")
        controller.sendMessage()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("rename:sess-1:New Title"))
        assertEquals("", controller.state.value.thread?.draft)

        controller.updateDraft("/compact focus on tests")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals(listOf("sess-1" to "focus on tests"), gateway.compactInstructions)
        assertEquals("", controller.state.value.thread?.draft)

        controller.updateDraft("/compact")
        controller.sendMessage()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("compact:sess-1"))

        controller.updateDraft("/clear")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals("", controller.state.value.thread?.draft)
        assertTrue(gateway.sent.isEmpty())

        controller.updateDraft("/tangent side quest")
        controller.sendMessage()
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("fork:sess-1:"))
        assertEquals("", controller.state.value.thread?.draft)

        controller.selectSession("sess-1")
        advanceUntilIdle()
        controller.updateDraft("/worktree feat/x")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals(listOf(Triple("board-1", "sess-1", "feat/x")), gateway.worktreeCalls)

        controller.updateDraft("/accept")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals("Approved. Proceed with implementing the plan.", gateway.sent.last().second)
        controller.close()
    }

    @Test
    fun slashAskAndUnknownCommandsSendVerbatim() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        controller.updateDraft("/ask explain this")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals(listOf("sess-1" to "/ask explain this"), gateway.sent)

        controller.updateDraft("/unknown thing")
        controller.sendMessage()
        advanceUntilIdle()
        assertEquals("/unknown thing", gateway.sent.last().second)
        controller.close()
    }

    @Test
    fun slashIsSentVerbatimWhenAttachmentsAreStaged() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)
        controller.addAttachment(attachment("a1"))
        controller.updateDraft("/plan with file")

        controller.sendMessage()
        advanceUntilIdle()

        assertTrue(gateway.calls.none { it.startsWith("setAgent:") })
        assertEquals("/plan with file", gateway.sentWithAttachments.single().second)
        assertTrue(gateway.sent.isEmpty())
        controller.close()
    }

    @Test
    fun listProjectFilesAndGetSessionToolsResolveBoardAndRepo() = runTest {
        val gateway = FakeChatGateway()
        gateway.listProjectFilesHandler = { boardId, repoPath, query, limit ->
            assertEquals("board-1", boardId)
            assertEquals("/repo", repoPath)
            assertEquals("main", query)
            assertEquals(24, limit)
            listOf(CanvasProjectFile(path = "src/Main.kt", dir = "src", name = "Main.kt"))
        }
        gateway.sessionToolsHandler = { sessionId, repoPath ->
            assertEquals("sess-1", sessionId)
            assertEquals("/repo", repoPath)
            ChatSessionToolsState(sessionId = sessionId)
        }
        val controller = bootController(gateway)
        openSession(controller)

        val files = controller.listProjectFiles("main")
        assertEquals(listOf("src/Main.kt"), files.map { it.path })
        assertEquals(listOf(Triple("board-1", "/repo", "main")), gateway.projectFileQueries)

        val tools = controller.getSessionTools()
        assertEquals("sess-1", tools?.sessionId)
        assertEquals(listOf("sess-1" to "/repo"), gateway.sessionToolsCalls)
        controller.close()
    }

    @Test
    fun queueAndEditableComposerStateIsPerSession() = runTest {
        val gateway = FakeChatGateway()
        gateway.serveProject(testSession(id = "sess-1"), testSession(id = "sess-2"))
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()
        openSession(controller, "sess-1")

        controller.addAttachment(attachment("a1"))
        controller.updateDraft("one")
        controller.setPendingWorktree(true)
        controller.selectSession("sess-2")
        advanceUntilIdle()

        assertTrue(controller.state.value.selectedAttachments.isEmpty())
        assertTrue(!controller.state.value.selectedPendingWorktree)
        controller.selectSession("sess-1")
        advanceUntilIdle()
        assertEquals(listOf("a1"), controller.state.value.selectedAttachments.map { it.id })
        assertTrue(controller.state.value.selectedPendingWorktree)
        assertEquals("one", controller.state.value.thread?.draft)
        controller.close()
    }

    @Test
    fun queueEventStillPopulatesQueueAfterComposerChanges() = runTest {
        val gateway = FakeChatGateway()
        val queued = ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "later")
        gateway.queueHandler = { sessionId ->
            CanvasChatQueueEvent(sessionId = sessionId, items = listOf(queued), paused = false, canSteer = true)
        }
        val controller = bootController(gateway)
        openSession(controller)
        assertEquals(listOf("q-1"), controller.state.value.thread?.queue?.map { it.id })
        assertTrue(controller.state.value.thread?.canSteer == true)
        controller.close()
    }
}
