package io.w4y.fabrik.core.protocol

import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatEventsFixtureTest {
    private fun events(): JsonObject = ProtocolFixtures.json("chat_events.json").obj("events")

    private fun parse(name: String, data: JsonObject, seq: Long = 11): FabrikEvent =
        FabrikEventParser.parse(EventFrame(seq = seq, name = name, data = data))

    @Test
    fun chatPatchEventsDecodeEveryKind() {
        val patches = events().obj("canvas-chat-patch")
        val kinds = patches.keys
        val expectedKinds = listOf(
            "text",
            "thinking",
            "tool_start",
            "tool_end",
            "permission",
            "question",
            "todos",
            "error",
        )
        assertTrue(kinds.containsAll(expectedKinds))
        for (kind in kinds) {
            val raw = patches.obj(kind)
            val decoded = FabrikJson.decodeFromString(CanvasChatPatchEvent.serializer(), raw.toString())
            assertEquals("sess-1", decoded.sessionId, "session $kind")
            assertEquals("turn-1", decoded.turnId, "turn $kind")
            assertEquals("board-1", decoded.boardId, "board $kind")
            assertEquals("/home/user/fabrik", decoded.repoPath, "repo $kind")
            assertEquals("Fix login", decoded.title, "title $kind")
            assertEquals(kind, decoded.event.kind, "kind $kind")

            val event = parse(EventNames.CANVAS_CHAT_PATCH, raw)
            val chatPatch = assertIs<FabrikEvent.ChatPatch>(event, "parse $kind")
            assertEquals(11L, chatPatch.seq)
            assertEquals(EventNames.CANVAS_CHAT_PATCH, chatPatch.name)
            assertEquals(decoded, chatPatch.payload, "payload $kind")
        }
    }

    @Test
    fun chatPatchNestedPayloadsPreserveFields() {
        val patches = events().obj("canvas-chat-patch")

        val text = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("text").toString(),
        )
        assertEquals("Hello from the agent", text.event.reply)
        assertEquals(0, text.index)

        val toolStart = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("tool_start").toString(),
        )
        assertEquals("tool-1", toolStart.event.taskId)
        assertEquals("read", toolStart.event.tool)
        assertEquals("running", toolStart.event.status)
        assertEquals(1, toolStart.event.locations.size)
        assertEquals("README.md", toolStart.event.locations[0].path)
        assertEquals(1, toolStart.event.locations[0].startLine)
        assertEquals(20, toolStart.event.locations[0].endLine)

        val toolEnd = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("tool_end").toString(),
        )
        assertEquals("completed", toolEnd.event.status)
        assertEquals(42, toolEnd.event.durationMs)
        val edit = toolEnd.event.edit
        assertEquals("README.md", edit?.path)
        assertEquals("update", edit?.operation)
        assertEquals(1, edit?.adds)
        assertEquals(1, edit?.dels)
        assertTrue(edit?.diff.orEmpty().startsWith("@@"))

        val permission = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("permission").toString(),
        )
        assertEquals("perm-1", permission.event.permission?.id)
        assertEquals("execute", permission.event.permission?.action)
        assertEquals("go test ./...", permission.event.permission?.command)
        assertEquals(listOf("main.go"), permission.event.permission?.resources)
        assertEquals("pending", permission.event.status)

        val question = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("question").toString(),
        )
        val request = question.event.question
        assertEquals("q-1", request?.id)
        assertEquals("Where should I deploy?", request?.title)
        assertEquals(1, request?.fields?.size)
        assertEquals("env", request?.fields?.get(0)?.key)
        assertEquals("select", request?.fields?.get(0)?.type)
        assertEquals(listOf("staging", "prod"), request?.fields?.get(0)?.options?.map { it.value })
        assertEquals("Production", request?.fields?.get(0)?.options?.get(1)?.label)

        val todos = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("todos").toString(),
        )
        assertEquals(listOf("t1", "t2"), todos.event.todos.map { it.id })
        assertEquals("Add mobile endpoint", todos.event.todos[0].content)
        assertEquals("Adding mobile endpoint", todos.event.todos[0].activeForm)
        assertEquals("in_progress", todos.event.todos[0].status)
        assertEquals("pending", todos.event.todos[1].status)

        val error = FabrikJson.decodeFromString(
            CanvasChatPatchEvent.serializer(),
            patches.obj("error").toString(),
        )
        assertEquals("Provider failed", error.event.title)
        assertEquals("failed", error.event.status)
        assertEquals("upstream timeout", error.event.detail)
    }

    @Test
    fun chatDoneErrorQueueSessionHistoryEventsDecode() {
        val done = parse(EventNames.CANVAS_CHAT_DONE, events().obj("canvas-chat-done"))
        val doneEvent = assertIs<FabrikEvent.ChatDone>(done)
        assertEquals(EventNames.CANVAS_CHAT_DONE, doneEvent.name)
        assertEquals("sess-1", doneEvent.payload.sessionId)
        assertEquals("turn-1", doneEvent.payload.turnId)
        assertEquals(listOf("Done.", "All tests pass."), doneEvent.payload.replies)

        val error = parse(EventNames.CANVAS_CHAT_ERROR, events().obj("canvas-chat-error"))
        val errorEvent = assertIs<FabrikEvent.ChatError>(error)
        assertEquals("provider failed: upstream timeout", errorEvent.payload.error)
        assertEquals(false, errorEvent.payload.rejected)

        val queue = parse(EventNames.CANVAS_CHAT_QUEUE, events().obj("canvas-chat-queue"))
        val queueEvent = assertIs<FabrikEvent.ChatQueue>(queue)
        assertEquals("sess-1", queueEvent.payload.sessionId)
        assertEquals(1, queueEvent.payload.items.size)
        val item = queueEvent.payload.items[0]
        assertEquals("q-1", item.id)
        assertEquals("Follow-up question", item.body)
        assertEquals("[]", item.attachmentsJson)
        assertEquals("user", item.source)
        assertEquals("2026-12-16T10:00:00.000000000Z", item.createdAt)
        assertEquals(0, item.position)
        assertEquals(false, queueEvent.payload.paused)
        assertEquals("q-0", queueEvent.payload.startedId)
        assertTrue(queueEvent.payload.canSteer)

        val created = parse(
            EventNames.CANVAS_CHAT_SESSION_CREATED,
            events().obj("canvas-chat-session-created"),
        )
        val createdEvent = assertIs<FabrikEvent.ChatSessionCreated>(created)
        assertEquals("board-1", createdEvent.payload.boardId)
        assertEquals("/home/user/fabrik", createdEvent.payload.repoPath)
        assertEquals("Fix login", createdEvent.payload.title)
        assertEquals("opencode", createdEvent.payload.provider)

        val history = parse(
            EventNames.CANVAS_CHAT_HISTORY_CHANGED,
            events().obj("canvas-chat-history-changed"),
        )
        val historyEvent = assertIs<FabrikEvent.ChatHistoryChanged>(history)
        assertEquals("sess-1", historyEvent.payload.sessionId)
        assertEquals("board-1", historyEvent.payload.boardId)
        assertEquals("rewind", historyEvent.payload.reason)
    }

    @Test
    fun activeChatTurnAndChatMessageFixturesDecode() {
        val all = events()
        val turn = FabrikJson.decodeFromString(ActiveChatTurn.serializer(), all.obj("active_chat_turn").toString())
        assertEquals("turn-1", turn.turnId)
        assertEquals("2026-12-16T10:00:00.000000000Z", turn.startedAt)
        assertEquals(1, turn.events.size)
        assertEquals("text", turn.events[0].kind)
        assertEquals("Hello from the agent", turn.events[0].reply)
        assertEquals(0, turn.lastIndex)
        assertTrue(turn.active)

        val message = FabrikJson.decodeFromString(ChatMessage.serializer(), all.obj("chat_message").toString())
        assertEquals("msg-1", message.id)
        assertEquals("sess-1", message.sessionId)
        assertEquals("user", message.role)
        assertEquals("Fix the login flow", message.body)
        assertEquals("2026-12-16T09:59:00.000000000Z", message.createdAt)
    }

    @Test
    fun chatPromptForwardedPendingPermissionParses() {
        val data = JsonObject(
            mapOf(
                "board_id" to JsonPrimitive("b-1"),
                "session_id" to JsonPrimitive("s-1"),
                "request_id" to JsonPrimitive("chat-action-1"),
                "source_kind" to JsonPrimitive("chat_action"),
                "source_id" to JsonPrimitive("turn-1"),
                "kind" to JsonPrimitive("permission"),
                "permission" to JsonObject(
                    mapOf(
                        "id" to JsonPrimitive("chat-action-1"),
                        "session_id" to JsonPrimitive("s-1"),
                        "action" to JsonPrimitive("git_pull"),
                        "command" to JsonPrimitive("git pull --ff-only"),
                        "message" to JsonPrimitive("git pull --ff-only"),
                    ),
                ),
                "resolved" to JsonPrimitive(false),
                "decision" to JsonPrimitive(""),
            ),
        )
        val parsed = parse(EventNames.CANVAS_CHAT_PROMPT_FORWARDED, data)
        val forwarded = assertIs<FabrikEvent.ChatPromptForwarded>(parsed)
        assertEquals(EventNames.CANVAS_CHAT_PROMPT_FORWARDED, forwarded.name)
        assertEquals(11L, forwarded.seq)
        val payload = forwarded.payload
        assertEquals("b-1", payload.boardId)
        assertEquals("s-1", payload.sessionId)
        assertEquals("chat-action-1", payload.requestId)
        assertEquals("chat_action", payload.sourceKind)
        assertEquals("turn-1", payload.sourceId)
        assertEquals("permission", payload.kind)
        assertEquals(false, payload.resolved)
        assertEquals("", payload.decision)
        val permission = payload.permission
        assertEquals("chat-action-1", permission?.id)
        assertEquals("s-1", permission?.sessionId)
        assertEquals("git_pull", permission?.action)
        assertEquals("git pull --ff-only", permission?.command)
        assertEquals("git pull --ff-only", permission?.message)
    }

    @Test
    fun chatPromptForwardedResolvedPayloadParses() {
        val data = JsonObject(
            mapOf(
                "board_id" to JsonPrimitive("b-1"),
                "session_id" to JsonPrimitive("s-1"),
                "request_id" to JsonPrimitive("chat-action-1"),
                "source_kind" to JsonPrimitive("chat_action"),
                "source_id" to JsonPrimitive("turn-1"),
                "kind" to JsonPrimitive("permission"),
                "resolved" to JsonPrimitive(true),
                "decision" to JsonPrimitive("always"),
            ),
        )
        val parsed = parse(EventNames.CANVAS_CHAT_PROMPT_FORWARDED, data)
        val forwarded = assertIs<FabrikEvent.ChatPromptForwarded>(parsed)
        assertEquals(true, forwarded.payload.resolved)
        assertEquals("always", forwarded.payload.decision)
        assertEquals("chat-action-1", forwarded.payload.requestId)
        assertNull(forwarded.payload.permission)
    }

    @Test
    fun forwardedPromptDtoParses() {
        val data = JsonObject(
            mapOf(
                "board_id" to JsonPrimitive("b-1"),
                "origin_session_id" to JsonPrimitive("s-1"),
                "source_kind" to JsonPrimitive("chat_action"),
                "source_id" to JsonPrimitive("turn-1"),
                "kind" to JsonPrimitive("permission"),
                "request_id" to JsonPrimitive("chat-action-1"),
                "permission" to JsonObject(
                    mapOf(
                        "id" to JsonPrimitive("chat-action-1"),
                        "session_id" to JsonPrimitive("s-1"),
                        "action" to JsonPrimitive("git_push"),
                        "command" to JsonPrimitive("git push"),
                        "message" to JsonPrimitive("git push"),
                    ),
                ),
                "created_at" to JsonPrimitive("2026-12-17T10:00:00Z"),
            ),
        )
        val dto = FabrikJson.decodeFromString(ForwardedPromptDto.serializer(), data.toString())
        assertEquals("b-1", dto.boardId)
        assertEquals("s-1", dto.originSessionId)
        assertEquals("chat_action", dto.sourceKind)
        assertEquals("turn-1", dto.sourceId)
        assertEquals("permission", dto.kind)
        assertEquals("chat-action-1", dto.requestId)
        assertEquals("git_push", dto.permission?.action)
        assertEquals("2026-12-17T10:00:00Z", dto.createdAt)
    }

    @Test
    fun unknownEventNameReturnsUnknownWithoutThrowing() {
        val data = JsonObject(mapOf("anything" to JsonPrimitive("value")))
        val event = FabrikEventParser.parse(EventFrame(seq = 77, name = "wiki-updated", data = data))
        val unknown = assertIs<FabrikEvent.Unknown>(event)
        assertEquals(77L, unknown.seq)
        assertEquals("wiki-updated", unknown.name)
        assertEquals(data, unknown.data)
        assertNull(unknown.error)

        val nullData = FabrikEventParser.parse(EventFrame(seq = 1, name = "ping"))
        assertNull(assertIs<FabrikEvent.Unknown>(nullData).data)
    }

    @Test
    fun unknownPatchKindAndExtraFieldsDecodeSafely() {
        val raw = JsonObject(
            mapOf(
                "session_id" to JsonPrimitive("sess-1"),
                "turn_id" to JsonPrimitive("turn-1"),
                "future_top_level" to JsonPrimitive(true),
                "event" to JsonObject(
                    mapOf(
                        "kind" to JsonPrimitive("mystery_kind"),
                        "future_nested" to JsonPrimitive(42),
                        "reply" to JsonPrimitive("hello"),
                    ),
                ),
                "index" to JsonPrimitive(3),
            ),
        )
        val decoded = FabrikJson.decodeFromString(CanvasChatPatchEvent.serializer(), raw.toString())
        assertEquals("mystery_kind", decoded.event.kind)
        assertEquals("hello", decoded.event.reply)
        assertEquals(3, decoded.index)
        assertEquals("", decoded.boardId)
        assertTrue(decoded.event.todos.isEmpty())

        val parsed = parse(EventNames.CANVAS_CHAT_PATCH, raw)
        assertIs<FabrikEvent.ChatPatch>(parsed)
    }

    @Test
    fun malformedKnownEventFallsBackToUnknown() {
        val event = FabrikEventParser.parse(
            EventFrame(seq = 5, name = EventNames.CANVAS_CHAT_DONE, data = JsonPrimitive("not-an-object")),
        )
        val unknown = assertIs<FabrikEvent.Unknown>(event)
        assertEquals(5L, unknown.seq)
        assertEquals(EventNames.CANVAS_CHAT_DONE, unknown.name)
    }

    @Test
    fun artifactsChangedEventParses() {
        val data = JsonObject(mapOf("session_id" to JsonPrimitive("sess-1")))
        val event = parse(EventNames.CANVAS_CHAT_ARTIFACTS_CHANGED, data)
        val changed = assertIs<FabrikEvent.ChatArtifactsChanged>(event)
        assertEquals("sess-1", changed.payload.sessionId)
    }

    @Test
    fun fullEventFixtureTopLevelIsValid() {
        val root = ProtocolFixtures.json("chat_events.json")
        assertEquals(ProtocolConstants.PROTOCOL_VERSION, root.int("protocol_version"))
        val all = root.getValue("events").jsonObject
        assertTrue(all.containsKey("active_chat_turn"))
        assertTrue(all.containsKey("chat_message"))
    }
}
