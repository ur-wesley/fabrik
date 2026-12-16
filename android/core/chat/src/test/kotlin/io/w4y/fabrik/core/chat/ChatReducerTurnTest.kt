package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatErrorEvent
import io.w4y.fabrik.core.protocol.CanvasChatHistoryChangedEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.TodoItem
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@Suppress("TooManyFunctions")
class ChatReducerTurnTest {
    private fun msg(id: String, role: String, body: String): ChatMessage =
        ChatMessage(id = id, sessionId = "sess-1", role = role, body = body)

    private fun done(turnId: String = "turn-1", sessionId: String = "sess-1"): FabrikEvent.ChatDone =
        FabrikEvent.ChatDone(10L, CanvasChatDoneEvent(sessionId = sessionId, turnId = turnId))

    private fun error(
        error: String,
        turnId: String = "turn-1",
        rejected: Boolean = false,
        sessionId: String = "sess-1",
    ): FabrikEvent.ChatError = FabrikEvent.ChatError(
        11L,
        CanvasChatErrorEvent(sessionId = sessionId, turnId = turnId, error = error, rejected = rejected),
    )

    private fun loadedMidTurn(): io.w4y.fabrik.core.chat.model.ChatWorkspaceState {
        val turn = ActiveChatTurn(
            turnId = "turn-1",
            startedAt = "2026-12-16T10:00:00Z",
            events = listOf(
                PatchEvent(kind = "text", reply = "Hello"),
                PatchEvent(kind = "thinking", reply = "hmm"),
                PatchEvent(kind = "todos", todos = listOf(TodoItem(id = "t1", content = "Do it"))),
            ),
            lastIndex = 5,
            active = true,
        )
        val queue = CanvasChatQueueEvent(
            sessionId = "sess-1",
            items = listOf(ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "later")),
            paused = true,
            canSteer = true,
        )
        return selectedWorkspace().apply(
            ChatAction.ThreadSnapshotsLoaded(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "Hi")),
                activeTurn = turn,
                queue = queue,
                historyLimit = 50,
            ),
        )
    }

    @Test
    fun threadSnapshotReplaysActiveTurnUsingServerLastIndexNotEventCount() {
        val state = loadedMidTurn()
        val thread = assertNotNull(state.thread)
        val live = assertNotNull(thread.liveTurn)

        assertEquals("turn-1", live.turnId)
        assertEquals(5, live.lastIndex)
        assertEquals("Hello", live.streamingText)
        assertEquals("hmm", live.thinkingText)
        assertEquals(listOf("t1"), live.todos.map { it.id })
        assertEquals("2026-12-16T10:00:00Z", live.startedAt)
        assertFalse(live.hasPendingRefresh)
        assertFalse(live.isDone)
        assertFalse(thread.isLoadingHistory)
        assertEquals(listOf("m1"), thread.messages.map { it.id })
        assertEquals(1, thread.queue.size)
        assertTrue(thread.queuePaused)
        assertTrue(thread.canSteer)
        assertFalse(thread.canLoadMore)
        assertEquals(5, thread.turnGuard.lastIndex)
    }

    @Test
    fun midTurnJoinDropsPatchesAtOrBelowLastIndexAndAcceptsNext() {
        var state = loadedMidTurn()

        state = state.event(textPatch(reply = "X", turnId = "turn-1", index = 4))
        assertEquals("Hello", state.thread?.liveTurn?.streamingText)
        assertEquals(5, state.thread?.liveTurn?.lastIndex)

        state = state.event(textPatch(reply = "X", turnId = "turn-1", index = 5))
        assertEquals("Hello", state.thread?.liveTurn?.streamingText)
        assertEquals(5, state.thread?.liveTurn?.lastIndex)

        state = state.event(textPatch(reply = "!", turnId = "turn-1", index = 6))
        assertEquals("Hello!", state.thread?.liveTurn?.streamingText)
        assertEquals(6, state.thread?.liveTurn?.lastIndex)
    }

    @Test
    fun manualLiveTurnLastIndexAlsoGuardsDuplicatePatches() {
        val base = selectedWorkspace()
        val baseThread = assertNotNull(base.thread)
        val thread = baseThread.copy(
            liveTurn = LiveTurnState(turnId = "turn-1", lastIndex = 7, streamingText = "abc"),
        )
        val state = base.copy(thread = thread)

        val dropped = state.event(textPatch(reply = "x", turnId = "turn-1", index = 7))
        assertEquals("abc", dropped.thread?.liveTurn?.streamingText)

        val accepted = state.event(textPatch(reply = "d", turnId = "turn-1", index = 8))
        assertEquals("abcd", accepted.thread?.liveTurn?.streamingText)
        assertEquals(8, accepted.thread?.liveTurn?.lastIndex)
    }

    @Test
    fun unfamiliarTurnCreatesFreshLiveTurnWithPendingRefresh() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "old", turnId = "turn-1", index = 0))
        state = state.event(
            chatPatch(
                patch = PatchEvent(kind = "todos", todos = listOf(TodoItem(id = "t1", content = "Old task"))),
                turnId = "turn-1",
                index = 1,
            ),
        )
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "permission",
                    status = "pending",
                    permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                ),
                turnId = "turn-1",
                index = 2,
            ),
        )
        assertEquals(1, state.thread?.pendingPermissions?.size)

        state = state.event(textPatch(reply = "fresh", turnId = "turn-2", index = 0))

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertEquals("fresh", live.streamingText)
        assertTrue(live.todos.isEmpty())
        assertTrue(live.toolSteps.isEmpty())
        assertTrue(live.hasPendingRefresh)
        assertEquals(0, live.lastIndex)
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
    }

    @Test
    fun doneMarksTurnDoneClearsPendingAndClearsSending() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("go"))
        state = state.apply(ChatAction.SendStarted("go"))
        state = state.event(textPatch(reply = "Hi", index = 0))
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "permission",
                    status = "pending",
                    permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                ),
                index = 1,
            ),
        )
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "question",
                    status = "pending",
                    question = QuestionRequest(id = "q-1", sessionId = "sess-1"),
                ),
                index = 2,
            ),
        )
        assertIs<SendState.Sending>(state.thread?.sendState)

        state = state.event(done())

        val live = assertNotNull(state.thread?.liveTurn)
        assertTrue(live.isDone)
        assertFalse(live.hasPendingRefresh)
        assertEquals(2, live.lastIndex)
        assertEquals(SendState.Idle, state.thread?.sendState)
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
        assertTrue(state.thread?.pendingQuestions.orEmpty().isEmpty())
        assertFalse(state.activeSessionIds.contains("sess-1"))

        state = state.event(textPatch(reply = "late", index = 3))
        assertEquals("Hi", state.thread?.liveTurn?.streamingText)
        assertEquals(2, state.thread?.liveTurn?.lastIndex)

        val afterSecondDone = state.event(done())
        assertEquals(state.thread?.liveTurn, afterSecondDone.thread?.liveTurn)
    }

    @Test
    fun doneForOlderTurnLeavesNewerLiveTurnIntact() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "newer", turnId = "turn-2", index = 0))
        state = state.event(done(turnId = "turn-1"))

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertFalse(live.isDone)
        assertEquals("newer", live.streamingText)

        state = state.event(textPatch(reply = "stale", turnId = "turn-1", index = 1))
        assertEquals("newer", state.thread?.liveTurn?.streamingText)
        assertEquals(0, state.thread?.liveTurn?.lastIndex)
    }

    @Test
    fun nonRejectedErrorMarksTurnDoneWithInlineErrorAndHistoryClearsIt() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("go"))
        state = state.apply(ChatAction.SendStarted("go"))
        state = state.event(textPatch(reply = "partial", index = 0))
        state = state.event(error("provider failed", turnId = "turn-1"))

        val live = assertNotNull(state.thread?.liveTurn)
        assertTrue(live.isDone)
        assertEquals("provider failed", live.inlineError)
        assertEquals(SendState.Idle, state.thread?.sendState)

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "go"), msg("m2", "assistant", "partial")),
                activeTurn = ActiveChatTurn(turnId = "turn-1", active = false),
            ),
        )
        assertNull(state.thread?.liveTurn)
        assertEquals(listOf("m1", "m2"), state.thread?.messages?.map { it.id })
    }

    @Test
    fun errorWithoutLiveTurnSurfacesThreadBanner() {
        val state = selectedWorkspace().event(error("failed", turnId = "turn-9"))
        assertNull(state.thread?.liveTurn)
        assertEquals("failed", state.thread?.errorBanner)
    }

    @Test
    fun rejectedErrorLeavesLiveTurnAndMovesSendToBusyPromptQueue() {
        var state = selectedWorkspace().apply(ChatAction.DraftChanged("next"))
        state = state.apply(ChatAction.SendStarted("next"))
        state = state.event(textPatch(reply = "running", index = 0))

        state = state.event(error("[turn_in_flight] busy", turnId = "", rejected = true))

        val live = assertNotNull(state.thread?.liveTurn)
        assertFalse(live.isDone)
        assertEquals("running", live.streamingText)
        assertEquals(0, live.lastIndex)
        val busy = assertIs<SendState.BusyPromptQueue>(state.thread?.sendState)
        assertEquals("next", busy.submittedText)
        assertEquals("next", state.thread?.draft)
        assertTrue(state.thread?.messages.orEmpty().none { it.id.startsWith("local-") })
    }

    @Test
    fun rejectedErrorWithoutSendingSurfacesBannerAndKeepsLiveTurn() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "running", index = 0))
        state = state.event(error("busy", turnId = "", rejected = true))

        assertEquals("busy", state.thread?.errorBanner)
        assertEquals("running", state.thread?.liveTurn?.streamingText)
        assertFalse(state.thread?.liveTurn?.isDone ?: true)
        assertEquals(SendState.Idle, state.thread?.sendState)
    }

    @Test
    fun historyChangedClearsLiveTurnAndPendingPromptsUntilRefresh() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "Hi", index = 0))
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "permission",
                    status = "pending",
                    permission = PermissionRequest(id = "perm-1", sessionId = "sess-1"),
                ),
                index = 1,
            ),
        )
        state = state.event(
            FabrikEvent.ChatHistoryChanged(
                12L,
                CanvasChatHistoryChangedEvent(sessionId = "sess-1", reason = "rewind"),
            ),
        )
        assertNull(state.thread?.liveTurn)
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())

        state = state.apply(
            ChatAction.HistoryRefreshed(sessionId = "sess-1", messages = listOf(msg("m1", "user", "kept"))),
        )
        assertEquals(listOf("m1"), state.thread?.messages?.map { it.id })
        assertNull(state.thread?.liveTurn)
    }

    @Test
    fun historyRefreshedAfterDoneReconcilesWithoutDuplicatingFinalReply() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "Hello!", index = 0))
        state = state.event(done())
        assertTrue(state.thread?.liveTurn?.isDone == true)

        val persisted = listOf(msg("m1", "user", "hi"), msg("m2", "assistant", "Hello!"))
        state = state.apply(
            ChatAction.HistoryRefreshed(sessionId = "sess-1", messages = persisted, activeTurn = null),
        )

        assertNull(state.thread?.liveTurn)
        assertEquals(persisted, state.thread?.messages)
        assertEquals(1, state.thread?.messages?.count { it.role == "assistant" })
        assertEquals(1, state.thread?.messages?.count { it.role == "user" })
    }

    @Test
    fun historyRefreshedWithActiveTurnKeepsLocalLiveTurnAndClearsPendingRefresh() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "loc", turnId = "turn-1", index = 2))
        assertTrue(state.thread?.liveTurn?.hasPendingRefresh == true)

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "hi")),
                activeTurn = ActiveChatTurn(
                    turnId = "turn-1",
                    events = listOf(PatchEvent(kind = "text", reply = "snapshot")),
                    lastIndex = 1,
                    active = true,
                ),
            ),
        )

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("loc", live.streamingText)
        assertEquals(2, live.lastIndex)
        assertFalse(live.hasPendingRefresh)
        assertEquals(listOf("m1"), state.thread?.messages?.map { it.id })
    }

    @Test
    fun historyRefreshedWithActiveTurnRebuildsWhenNoLocalTurn() {
        var state = selectedWorkspace()
        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = emptyList(),
                activeTurn = ActiveChatTurn(
                    turnId = "turn-1",
                    startedAt = "2026-12-16T10:00:00Z",
                    events = listOf(
                        PatchEvent(kind = "text", reply = "from snapshot"),
                        PatchEvent(
                            kind = "permission",
                            status = "pending",
                            permission = PermissionRequest(id = "perm-9", sessionId = "sess-1"),
                        ),
                    ),
                    lastIndex = 3,
                    active = true,
                ),
            ),
        )

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("from snapshot", live.streamingText)
        assertEquals(3, live.lastIndex)
        assertFalse(live.hasPendingRefresh)
        assertEquals(listOf("perm-9"), state.thread?.pendingPermissions?.map { it.id })
    }

    @Test
    fun historyRefreshedWithInactiveTurnClearsLiveTurnAndPending() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "gone", turnId = "turn-1", index = 0))
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "question",
                    status = "pending",
                    question = QuestionRequest(id = "q-1", sessionId = "sess-1"),
                ),
                index = 1,
            ),
        )

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "hi")),
                activeTurn = ActiveChatTurn(turnId = "turn-1", active = false, lastIndex = 1),
            ),
        )

        assertNull(state.thread?.liveTurn)
        assertTrue(state.thread?.pendingQuestions.orEmpty().isEmpty())
        state = state.event(textPatch(reply = "late", turnId = "turn-1", index = 2))
        assertNull(state.thread?.liveTurn)
    }

    @Test
    fun historyRefreshedWithUnrelatedInactiveTurnKeepsPendingLiveTurn() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "live", turnId = "turn-2", index = 0))
        assertTrue(state.thread?.liveTurn?.hasPendingRefresh == true)

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "hi")),
                activeTurn = ActiveChatTurn(turnId = "turn-1", active = false),
            ),
        )
        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertEquals("live", live.streamingText)
        assertFalse(live.hasPendingRefresh)
        assertEquals(listOf("m1"), state.thread?.messages?.map { it.id })

        state = state.event(textPatch(reply = "!", turnId = "turn-2", index = 1))
        assertEquals("live!", state.thread?.liveTurn?.streamingText)
    }

    @Test
    fun historyRefreshedWithoutTurnKeepsPendingLiveTurnAndClearsRefreshFlag() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "live", turnId = "turn-2", index = 0))

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "hi")),
                activeTurn = null,
            ),
        )

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-2", live.turnId)
        assertEquals("live", live.streamingText)
        assertFalse(live.hasPendingRefresh)
    }

    @Test
    fun historyRefreshedWithoutTurnReconciliationKeepsLiveTurn() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "live", turnId = "turn-1", index = 0))

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(msg("m1", "user", "hi")),
                activeTurn = null,
                reconcileTurn = false,
            ),
        )

        assertEquals("live", state.thread?.liveTurn?.streamingText)
        assertEquals(listOf("m1"), state.thread?.messages?.map { it.id })
    }

    @Test
    fun historyRefreshedComputesCanLoadMoreFromLimit() {
        var state = selectedWorkspace()
        val fifty = List(50) { msg("m$it", "assistant", "body") }
        val seventy = List(70) { msg("m$it", "assistant", "body") }

        state = state.apply(ChatAction.HistoryRefreshed("sess-1", fifty, historyLimit = 50))
        assertTrue(state.thread?.canLoadMore == true)
        assertEquals(50, state.thread?.historyLimit)

        state = state.apply(ChatAction.HistoryRefreshed("sess-1", seventy, historyLimit = 100))
        assertFalse(state.thread?.canLoadMore == true)
        assertEquals(100, state.thread?.historyLimit)
        assertEquals(70, state.thread?.messages?.size)

        state = state.apply(ChatAction.HistoryRefreshed("sess-1", fifty, historyLimit = 50))
        assertTrue(state.thread?.canLoadMore == true)
    }

    @Test
    fun queueEventUpdatesSelectedThreadOnly() {
        val item = ChatQueueItem(id = "q-1", sessionId = "sess-1", body = "later", position = 0)
        var state = selectedWorkspace()

        state = state.event(
            FabrikEvent.ChatQueue(
                3L,
                CanvasChatQueueEvent(sessionId = "sess-1", items = listOf(item), paused = true, canSteer = true),
            ),
        )
        assertEquals(listOf(item), state.thread?.queue)
        assertTrue(state.thread?.queuePaused == true)
        assertTrue(state.thread?.canSteer == true)

        state = state.event(
            FabrikEvent.ChatQueue(
                4L,
                CanvasChatQueueEvent(sessionId = "other", items = emptyList(), paused = false, canSteer = false),
            ),
        )
        assertEquals(listOf(item), state.thread?.queue)
        assertTrue(state.thread?.queuePaused == true)
    }

    @Test
    fun eventsForOtherSessionsDoNotTouchSelectedThread() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "elsewhere", turnId = "turn-1", index = 0, sessionId = "other"))

        assertNull(state.thread?.liveTurn)
        assertTrue(state.activeSessionIds.contains("other"))
        state = state.event(done(turnId = "turn-1", sessionId = "other"))
        assertFalse(state.activeSessionIds.contains("other"))
    }

    @Test
    fun staleSnapshotsForOldSessionsAreIgnored() {
        var state = selectedWorkspace()
        state = state.apply(
            ChatAction.ThreadSnapshotsLoaded(sessionId = "sess-2", messages = listOf(msg("m1", "user", "stale"))),
        )
        state = state.apply(
            ChatAction.HistoryRefreshed(sessionId = "sess-2", messages = listOf(msg("m2", "user", "stale"))),
        )

        assertTrue(state.thread?.messages.orEmpty().isEmpty())
        assertTrue(state.thread?.isLoadingHistory == true)
    }

    @Test
    fun threadSnapshotSetsHistoryLimitAndCanLoadMore() {
        val hundred = List(100) { msg("m$it", "assistant", "body") }
        val state = selectedWorkspace().apply(
            ChatAction.ThreadSnapshotsLoaded(sessionId = "sess-1", messages = hundred, historyLimit = 100),
        )
        assertEquals(100, state.thread?.historyLimit)
        assertTrue(state.thread?.canLoadMore == true)
    }
}
