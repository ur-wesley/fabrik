package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatErrorEvent
import io.w4y.fabrik.core.protocol.CanvasChatHistoryChangedEvent
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.CanvasChatSessionCreatedEvent
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.EventNames
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatFixtureReplayTest {
    private val events: JsonObject get() = ChatFixtures.events()

    private fun JsonObject.obj(key: String): JsonObject = getValue(key).jsonObject

    private fun patch(kind: String): CanvasChatPatchEvent = FabrikJson.decodeFromString(
        CanvasChatPatchEvent.serializer(),
        events.obj("canvas-chat-patch").obj(kind).toString(),
    )

    private fun done(): CanvasChatDoneEvent = FabrikJson.decodeFromString(
        CanvasChatDoneEvent.serializer(),
        events.obj("canvas-chat-done").toString(),
    )

    private fun error(): CanvasChatErrorEvent = FabrikJson.decodeFromString(
        CanvasChatErrorEvent.serializer(),
        events.obj("canvas-chat-error").toString(),
    )

    private fun queue(): CanvasChatQueueEvent = FabrikJson.decodeFromString(
        CanvasChatQueueEvent.serializer(),
        events.obj("canvas-chat-queue").toString(),
    )

    private fun activeTurn(): ActiveChatTurn = FabrikJson.decodeFromString(
        ActiveChatTurn.serializer(),
        events.obj("active_chat_turn").toString(),
    )

    private fun chatMessage(): ChatMessage = FabrikJson.decodeFromString(
        ChatMessage.serializer(),
        events.obj("chat_message").toString(),
    )

    private fun CanvasChatPatchEvent.asEvent(seq: Long = 1L): FabrikEvent.ChatPatch =
        FabrikEvent.ChatPatch(seq, this)

    @Test
    fun replaysEveryFixturePatchKindInOrder() {
        var state = selectedWorkspace()
        val kinds = listOf("text", "thinking", "tool_start", "tool_end", "permission", "question", "todos", "error")
        for ((offset, kind) in kinds.withIndex()) {
            state = state.event(patch(kind).asEvent(seq = offset.toLong()))
        }

        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-1", live.turnId)
        assertEquals(7, live.lastIndex)
        assertEquals("Hello from the agent", live.streamingText)
        assertEquals("Inspecting the project files", live.thinkingText)
        assertEquals(1, live.toolSteps.size)
        val tool = live.toolSteps.first()
        assertEquals("tool-1", tool.id)
        assertEquals("read", tool.tool)
        assertEquals("read", tool.toolKind)
        assertEquals("Read README.md", tool.title)
        assertEquals("completed", tool.status)
        assertEquals("README.md", tool.edit?.path)
        assertEquals("update", tool.edit?.operation)
        assertEquals(1, tool.edit?.adds)
        assertEquals(1, tool.edit?.dels)
        assertEquals(1, tool.locations.size)
        assertEquals(20, tool.locations.first().endLine)
        assertEquals(listOf("t1", "t2"), live.todos.map { it.id })
        assertEquals("Add mobile endpoint", live.todos.first().content)
        assertEquals("upstream timeout", live.inlineError)
        assertEquals(listOf("perm-1"), state.thread?.pendingPermissions?.map { it.id })
        assertEquals("go test ./...", state.thread?.pendingPermissions?.first()?.command)
        assertEquals(listOf("q-1"), state.thread?.pendingQuestions?.map { it.id })
        assertEquals("Where should I deploy?", state.thread?.pendingQuestions?.first()?.title)
        assertTrue(state.activeSessionIds.contains("sess-1"))
    }

    @Test
    fun fixtureDoneEventMarksTurnDoneAndClearsPendingPrompts() {
        var state = selectedWorkspace()
        state = state.event(patch("text").asEvent())
        state = state.event(patch("permission").asEvent(seq = 2))
        state = state.event(patch("question").asEvent(seq = 3))

        state = state.event(FabrikEvent.ChatDone(4L, done()))

        val live = assertNotNull(state.thread?.liveTurn)
        assertTrue(live.isDone)
        assertFalse(live.hasPendingRefresh)
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
        assertTrue(state.thread?.pendingQuestions.orEmpty().isEmpty())
        assertEquals(SendState.Idle, state.thread?.sendState)
        assertFalse(state.activeSessionIds.contains("sess-1"))
    }

    @Test
    fun fixtureMidTurnJoinUsesActiveTurnLastIndexAndDropsBufferedDuplicate() {
        val turn = activeTurn()
        assertEquals("turn-1", turn.turnId)
        assertEquals(0, turn.lastIndex)
        assertTrue(turn.active)

        var state = selectedWorkspace().apply(
            ChatAction.ThreadSnapshotsLoaded(
                sessionId = "sess-1",
                messages = listOf(chatMessage()),
                activeTurn = turn,
                queue = queue(),
                historyLimit = 50,
            ),
        )
        val live = assertNotNull(state.thread?.liveTurn)
        assertEquals("turn-1", live.turnId)
        assertEquals(0, live.lastIndex)
        assertEquals("Hello from the agent", live.streamingText)
        assertEquals("2026-12-16T10:00:00.000000000Z", live.startedAt)
        assertFalse(live.hasPendingRefresh)
        assertEquals(listOf("msg-1"), state.thread?.messages?.map { it.id })
        assertEquals("Fix the login flow", state.thread?.messages?.first()?.body)
        assertEquals(listOf("q-1"), state.thread?.queue?.map { it.id })
        assertFalse(state.thread?.queuePaused ?: true)
        assertTrue(state.thread?.canSteer ?: false)

        val duplicate = patch("text").asEvent(seq = 5)
        state = state.event(duplicate)
        assertEquals("Hello from the agent", state.thread?.liveTurn?.streamingText)
        assertEquals(0, state.thread?.liveTurn?.lastIndex)

        state = state.event(patch("thinking").asEvent(seq = 6))
        assertEquals(1, state.thread?.liveTurn?.lastIndex)
        assertEquals("Inspecting the project files", state.thread?.liveTurn?.thinkingText)
    }

    @Test
    fun fixtureQueueErrorHistoryAndSessionEventsApply() {
        var state = selectedWorkspace().event(textPatch(reply = "Hi", index = 0))
        val queueEvent = queue()
        state = state.event(FabrikEvent.ChatQueue(7L, queueEvent))
        assertEquals(listOf("q-1"), state.thread?.queue?.map { it.id })
        assertEquals("Follow-up question", state.thread?.queue?.first()?.body)
        assertFalse(state.thread?.queuePaused ?: true)
        assertTrue(state.thread?.canSteer ?: false)

        val errorEvent = error()
        assertFalse(errorEvent.rejected)
        state = state.event(FabrikEvent.ChatError(8L, errorEvent))
        assertEquals("provider failed: upstream timeout", state.thread?.liveTurn?.inlineError)
        assertTrue(state.thread?.liveTurn?.isDone == true)

        val historyChanged = FabrikJson.decodeFromString(
            CanvasChatHistoryChangedEvent.serializer(),
            events.obj("canvas-chat-history-changed").toString(),
        )
        state = state.event(FabrikEvent.ChatHistoryChanged(9L, historyChanged))
        assertNull(state.thread?.liveTurn)

        val created = FabrikJson.decodeFromString(
            CanvasChatSessionCreatedEvent.serializer(),
            events.obj("canvas-chat-session-created").toString(),
        )
        assertEquals(EventNames.CANVAS_CHAT_SESSION_CREATED, FabrikEvent.ChatSessionCreated(10L, created).name)
        state = state.event(FabrikEvent.ChatSessionCreated(10L, created))
        assertNull(state.thread?.liveTurn)
    }
}
