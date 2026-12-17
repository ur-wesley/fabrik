package io.w4y.fabrik.feature.chat

import io.w4y.fabrik.core.chat.controller.ChatBusyException
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.ResyncReason
import io.w4y.fabrik.core.network.ws.RpcException
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.RpcMethods
import io.w4y.fabrik.feature.chat.bridge.RemoteChatGateway
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@Suppress("TooManyFunctions")
class RemoteChatGatewayTest {

    @Test
    fun mapsConnectionAndPermissionsFlows() = runTest {
        val session = FakeRemoteSession()
        val gateway = RemoteChatGateway(session)

        assertFalse(gateway.connectionState.first())
        assertNull(gateway.permissions.first())

        val permissions = PermissionsView(preset = "work", caps = listOf(Capability.CHAT, Capability.VIEW))
        session.connectionState.value = ConnectionState.Connected(
            serverId = "server-1",
            bootId = "boot-1",
            permissions = permissions,
        )
        assertTrue(gateway.connectionState.first())
        assertEquals(permissions, gateway.permissions.first())

        session.connectionState.value = ConnectionState.Reconnecting(
            attempt = 2,
            nextRetryMs = 500,
            lastError = "socket dropped",
        )
        assertFalse(gateway.connectionState.first())
        assertNull(gateway.permissions.first())
    }

    @Test
    fun forwardsEventsAndResyncSignals() = runTest {
        val session = FakeRemoteSession()
        val gateway = RemoteChatGateway(session)
        val eventJob = async { gateway.events.first() }
        val resyncJob = async { gateway.resyncSignals.first() }
        runCurrent()

        session.eventFlow.emit(
            FabrikEvent.ChatDone(seq = 7, payload = CanvasChatDoneEvent(sessionId = "s1")),
        )
        session.resyncFlow.emit(ResyncReason.SERVER_RESYNC)

        assertEquals(7L, eventJob.await().seq)
        assertEquals(Unit, resyncJob.await())
    }

    @Test
    fun sendStreamTranslatesBusyRpcExceptionToChatBusyException() = runTest {
        val session = FakeRemoteSession()
        val busyText = "[turn_in_flight] fabrik: session already has an active turn"
        session.responder = { _, _ -> throw RpcException(RpcMethods.ChatService.SEND_STREAM, busyText) }
        val gateway = RemoteChatGateway(session)

        val error = assertFailsWith<ChatBusyException> { gateway.sendStream("s1", "hello") }
        assertEquals(busyText, error.message)
    }

    @Test
    fun enqueueAndSteerTranslateBusyErrorsAndOtherRpcErrorsPassThrough() = runTest {
        val session = FakeRemoteSession()
        session.responder = { _, _ ->
            throw RpcException(
                RpcMethods.ChatService.ENQUEUE,
                "fabrik: session already has an active turn",
            )
        }
        val gateway = RemoteChatGateway(session)
        assertFailsWith<ChatBusyException> { gateway.enqueue("s1", "later") }
        assertFailsWith<ChatBusyException> { gateway.steerDirect("s1", "now") }

        session.responder = { _, _ ->
            throw RpcException(RpcMethods.ChatService.SEND_STREAM, "network exploded")
        }
        val passthrough = assertFailsWith<RpcException> { gateway.sendStream("s1", "hello") }
        assertEquals("network exploded", passthrough.message)
    }

    @Test
    fun forwardsWorkspaceAndHistoryCalls() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ -> defaultPayload(method) }
        val gateway = RemoteChatGateway(session)

        assertEquals(emptyList(), gateway.listProjects())
        assertEquals(emptyList(), gateway.listRecentRepos())
        assertEquals(emptyList(), gateway.listProjectSessions("/repo"))
        assertEquals(emptyList(), gateway.listActiveSessions())
        assertEquals(emptyList(), gateway.acpDiscovery())
        assertEquals(emptyList(), gateway.listModels("opencode"))
        assertEquals(emptyList(), gateway.history("s1", 25))
        assertEquals("s1", gateway.listQueue("s1").sessionId)
        assertEquals("b1", gateway.ensureProjectBoard("/repo").id)
        val turn = gateway.activeTurn("s1")
        assertNotNull(turn)
        assertEquals("turn-1", turn.turnId)

        assertEquals(
            listOf(
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.WorkspaceService.GET_RECENT_REPOS,
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
                RpcMethods.ChatService.LIST_ACTIVE_SESSIONS,
                RpcMethods.ChatService.ACP_DISCOVERY,
                RpcMethods.ChatService.LIST_MODELS,
                RpcMethods.ChatService.HISTORY,
                RpcMethods.ChatService.LIST_QUEUE,
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.ChatService.ACTIVE_TURN,
            ),
            session.calls.map { it.method },
        )
        val sessionsCall = session.calls.first { it.method == RpcMethods.ChatService.LIST_PROJECT_SESSIONS }
        assertEquals(JsonPrimitive("/repo"), sessionsCall.args[0])
        val historyCall = session.calls.first { it.method == RpcMethods.ChatService.HISTORY }
        assertEquals(JsonPrimitive(25), historyCall.args[1])
    }

    @Test
    fun listRootRepoDiscoveryForwardsContainerRoots() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ ->
            when (method) {
                RpcMethods.ServerInfoService.BROWSE_DIRECTORIES -> FabrikJson.parseToJsonElement(
                    """{"current_dir":"/workspace","roots":["/workspace"],""" +
                        """"entries":[{"path":"/workspace/my-project","name":"my-project","is_git_repo":true}]}""",
                )

                else -> defaultPayload(method)
            }
        }
        val gateway = RemoteChatGateway(session)

        val discovery = gateway.listRootRepoDiscovery()

        assertEquals(listOf("/workspace/my-project"), discovery.repos.map { it.path })
        assertEquals(setOf("/workspace"), discovery.containerRoots)
        assertEquals(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES, session.calls.single().method)
    }

    @Test
    fun activeTurnReturnsNullWhenServerReportsNoActiveTurn() = runTest {
        val session = FakeRemoteSession()
        session.responder = { _, _ ->
            buildJsonObject {
                put("turn_id", "")
                put("active", false)
            }
        }
        val gateway = RemoteChatGateway(session)
        assertNull(gateway.activeTurn("s1"))
    }

    @Test
    fun forwardsRenderingsAndArtifactReads() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ ->
            when (method) {
                RpcMethods.ChatService.READ_HTML_RENDER -> buildJsonObject {
                    put("id", "hr_0123456789ab")
                    put("title", "Chart")
                    put("html", "<p>x</p>")
                }

                RpcMethods.ChatService.LIST_ARTIFACTS -> JsonArray(
                    listOf(buildJsonObject { put("id", "cca-1"); put("kind", "plan") }),
                )

                RpcMethods.ChatService.READ_ARTIFACT -> buildJsonObject {
                    put("path", "docs/plan.md")
                    put("content", "# Plan")
                    put("exists", true)
                }

                RpcMethods.ChatService.READ_ARTIFACT_BINARY -> buildJsonObject {
                    put("path", "img.png")
                    put("data_base64", "AQID")
                }

                else -> defaultPayload(method)
            }
        }
        val gateway = RemoteChatGateway(session)

        val render = gateway.readHtmlRender("s1", "hr_0123456789ab")
        assertEquals("hr_0123456789ab", render?.id)
        assertEquals("<p>x</p>", render?.html)
        assertEquals("cca-1", gateway.listArtifacts("s1").single().id)
        assertEquals("# Plan", gateway.readArtifact("s1", "cca-1")?.content)
        assertEquals("AQID", gateway.readArtifactBinary("s1", "cca-1")?.dataBase64)
        assertEquals(
            listOf(
                RpcMethods.ChatService.READ_HTML_RENDER,
                RpcMethods.ChatService.LIST_ARTIFACTS,
                RpcMethods.ChatService.READ_ARTIFACT,
                RpcMethods.ChatService.READ_ARTIFACT_BINARY,
            ),
            session.calls.map { it.method },
        )
        assertEquals(
            listOf("s1", "hr_0123456789ab"),
            session.calls.first().args.map { it.jsonPrimitive.content },
        )
        assertEquals(
            listOf("s1", "cca-1"),
            session.calls.last().args.map { it.jsonPrimitive.content },
        )
    }

    @Test
    fun forwardsSessionMutationAndPromptCalls() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ -> defaultPayload(method) }
        val gateway = RemoteChatGateway(session)

        gateway.startWithOptions(boardId = "b1", provider = "opencode", model = "m1")
        gateway.sendStream("s1", "hi")
        gateway.enqueue("s1", "later")
        gateway.steerDirect("s1", "now")
        gateway.removeQueued("s1", "q1")
        gateway.resumeQueue("s1")
        gateway.interrupt("s1")
        gateway.cancel("s1")
        gateway.replyPermission("s1", "p1", "always")
        gateway.replyQuestion("s1", "f1", "{\"a\":\"b\"}")
        gateway.rejectQuestion("s1", "f1")
        gateway.setProvider("s1", "opencode", "m2")
        gateway.setThinking("s1", "high")
        gateway.setAgent("s1", "builder")
        gateway.setAccessMode("s1", "full")
        gateway.rename("s1", "Title")
        gateway.archive("s1", true)
        gateway.close("s1")
        gateway.fork("s1", "m1")
        gateway.compact("s1")

        assertEquals(
            listOf(
                RpcMethods.ChatService.START_WITH_OPTIONS,
                RpcMethods.ChatService.SEND_STREAM,
                RpcMethods.ChatService.ENQUEUE,
                RpcMethods.ChatService.STEER_DIRECT,
                RpcMethods.ChatService.REMOVE_QUEUED,
                RpcMethods.ChatService.RESUME_QUEUE,
                RpcMethods.ChatService.INTERRUPT,
                RpcMethods.ChatService.CANCEL,
                RpcMethods.ChatService.REPLY_PERMISSION,
                RpcMethods.ChatService.REPLY_QUESTION,
                RpcMethods.ChatService.REJECT_QUESTION,
                RpcMethods.ChatService.SET_PROVIDER,
                RpcMethods.ChatService.SET_THINKING,
                RpcMethods.ChatService.SET_AGENT,
                RpcMethods.ChatService.SET_ACCESS_MODE,
                RpcMethods.ChatService.RENAME,
                RpcMethods.ChatService.ARCHIVE,
                RpcMethods.ChatService.CLOSE,
                RpcMethods.ChatService.FORK,
                RpcMethods.ChatService.COMPACT,
            ),
            session.calls.map { it.method },
        )
        assertEquals(JsonPrimitive("{}"), session.calls.first().args[3])
        val enqueueCall = session.calls.first { it.method == RpcMethods.ChatService.ENQUEUE }
        assertEquals(JsonPrimitive("[]"), enqueueCall.args[2])
        val steerCall = session.calls.first { it.method == RpcMethods.ChatService.STEER_DIRECT }
        assertEquals(JsonPrimitive("[]"), steerCall.args[2])
    }

    @Test
    fun forwardsForwardedPromptCalls() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ -> defaultPayload(method) }
        val gateway = RemoteChatGateway(session)

        val prompts = gateway.listForwardedPrompts("b1", "s1")
        gateway.replyForwardedPermission("b1", "s1", "chat-action-1", "always")

        assertTrue(prompts.isEmpty())
        assertEquals(
            listOf(
                RpcMethods.ChatService.LIST_FORWARDED_PROMPTS,
                RpcMethods.ChatService.REPLY_FORWARDED_PERMISSION,
            ),
            session.calls.map { it.method },
        )
        assertEquals(listOf("b1", "s1"), session.calls[0].args.map { it.jsonPrimitive.content })
        assertEquals(
            listOf("b1", "s1", "chat-action-1", "always"),
            session.calls[1].args.map { it.jsonPrimitive.content },
        )
    }

    @Test
    fun sendStreamWithAttachmentsTranslatesBusyErrors() = runTest {
        val session = FakeRemoteSession()
        val busyText = "[turn_in_flight] fabrik: session already has an active turn"
        session.responder = { _, _ ->
            throw RpcException(RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS, busyText)
        }
        val gateway = RemoteChatGateway(session)

        val error = assertFailsWith<ChatBusyException> {
            gateway.sendStreamWithAttachments("s1", "look", "[{\"id\":\"a1\"}]")
        }
        assertEquals(busyText, error.message)
    }

    @Test
    fun forwardsComposerAttachmentQueueToolsAndWorktreeCalls() = runTest {
        val session = FakeRemoteSession()
        session.responder = { method, _ ->
            when (method) {
                RpcMethods.CanvasService.LIST_PROJECT_FILES -> JsonArray(
                    listOf(
                        buildJsonObject {
                            put("path", "src/Main.kt")
                            put("dir", "src")
                            put("name", "Main.kt")
                        },
                    ),
                )

                RpcMethods.ChatService.GET_SESSION_TOOLS -> buildJsonObject {
                    put("session_id", "s1")
                    put("skills", JsonArray(emptyList()))
                    put("mcp", JsonArray(emptyList()))
                    put("discovery_warnings", JsonArray(emptyList()))
                    put("has_overrides", false)
                }

                RpcMethods.ChatService.EDIT_QUEUED -> buildJsonObject {
                    put("id", "q1")
                    put("session_id", "s1")
                    put("body", "edited")
                }

                RpcMethods.ChatService.COMPACT_WITH_INSTRUCTIONS -> buildJsonObject { put("id", "s1") }
                RpcMethods.ChatService.CREATE_WORKTREE -> buildJsonObject {
                    put("path", "/wt")
                    put("branch", "feat/x")
                    put("base_branch", "main")
                }

                else -> defaultPayload(method)
            }
        }
        val gateway = RemoteChatGateway(session)

        gateway.sendStreamWithAttachments("s1", "look", "[{\"id\":\"a1\"}]")
        val files = gateway.listProjectFiles("b1", "/repo", "Main", 10)
        val tools = gateway.getSessionTools("s1", "/repo")
        val edited = gateway.editQueued("s1", "q1", "edited")
        gateway.reorderQueued("s1", "q2", "q1")
        gateway.steerQueued("s1", "q1")
        val compacted = gateway.compactWithInstructions("s1", "focus")
        val worktree = gateway.createWorktree("b1", "s1", "slug")

        assertEquals(listOf("src/Main.kt"), files.map { it.path })
        assertEquals("s1", tools?.sessionId)
        assertEquals("edited", edited?.body)
        assertEquals("s1", compacted?.id)
        assertEquals("/wt", worktree?.path)
        assertEquals("feat/x", worktree?.branch)
        assertEquals("main", worktree?.baseBranch)
        assertEquals(
            listOf(
                RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS,
                RpcMethods.CanvasService.LIST_PROJECT_FILES,
                RpcMethods.ChatService.GET_SESSION_TOOLS,
                RpcMethods.ChatService.EDIT_QUEUED,
                RpcMethods.ChatService.REORDER_QUEUED,
                RpcMethods.ChatService.STEER,
                RpcMethods.ChatService.COMPACT_WITH_INSTRUCTIONS,
                RpcMethods.ChatService.CREATE_WORKTREE,
            ),
            session.calls.map { it.method },
        )
        val sendCall = session.calls.first { it.method == RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS }
        assertEquals(
            listOf("s1", "look", "[{\"id\":\"a1\"}]"),
            sendCall.args.map { it.jsonPrimitive.content },
        )
        val filesCall = session.calls.first { it.method == RpcMethods.CanvasService.LIST_PROJECT_FILES }
        assertEquals(
            listOf("b1", "/repo", "Main", "10"),
            filesCall.args.map { it.jsonPrimitive.content },
        )
        val reorderCall = session.calls.first { it.method == RpcMethods.ChatService.REORDER_QUEUED }
        assertEquals(
            listOf("s1", "q2", "q1"),
            reorderCall.args.map { it.jsonPrimitive.content },
        )
        val worktreeCall = session.calls.first { it.method == RpcMethods.ChatService.CREATE_WORKTREE }
        assertEquals(
            listOf("b1", "s1", "slug"),
            worktreeCall.args.map { it.jsonPrimitive.content },
        )
    }
}

private data class RecordedCall(val method: String, val args: JsonArray)

private class FakeRemoteSession : FabrikRemoteSession {
    override val connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
    val eventFlow = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = 16)
    val resyncFlow = MutableSharedFlow<ResyncReason>(extraBufferCapacity = 16)
    override val events: SharedFlow<FabrikEvent> = eventFlow
    override val resyncSignals: SharedFlow<ResyncReason> = resyncFlow

    val calls = mutableListOf<RecordedCall>()
    var responder: suspend (String, JsonArray) -> JsonElement? = { _, _ -> JsonNull }

    override fun connect() = Unit
    override fun disconnect() = Unit
    override fun reconnectNow() = Unit

    override suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T {
        calls += RecordedCall(method, args)
        val payload = responder(method, args) ?: JsonNull
        return FabrikJson.decodeFromJsonElement(deserializer, payload)
    }

    override suspend fun callJson(method: String, args: JsonArray): JsonElement? {
        calls += RecordedCall(method, args)
        return responder(method, args)
    }
}

private val EMPTY_LIST_METHODS = setOf(
    RpcMethods.CanvasService.LIST_PROJECTS,
    RpcMethods.WorkspaceService.GET_RECENT_REPOS,
    RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
    RpcMethods.ChatService.LIST_ACTIVE_SESSIONS,
    RpcMethods.ChatService.ACP_DISCOVERY,
    RpcMethods.ChatService.LIST_MODELS,
    RpcMethods.ChatService.HISTORY,
    RpcMethods.ChatService.LIST_FORWARDED_PROMPTS,
)

private fun defaultPayload(method: String): JsonElement = when {
    method in EMPTY_LIST_METHODS -> JsonArray(emptyList())
    method == RpcMethods.ChatService.LIST_QUEUE -> buildJsonObject {
        put("session_id", "s1")
        put("items", JsonArray(emptyList()))
        put("paused", false)
        put("can_steer", false)
    }
    method == RpcMethods.ChatService.ENSURE_PROJECT_BOARD -> buildJsonObject { put("id", "b1") }
    method == RpcMethods.ChatService.ACTIVE_TURN -> buildJsonObject {
        put("turn_id", "turn-1")
        put("active", true)
        put("last_index", 0)
    }
    method == RpcMethods.ChatService.ENQUEUE -> buildJsonObject { put("id", "q1") }
    method == RpcMethods.ChatService.STEER_DIRECT -> buildJsonObject {
        put("mode", "steer")
        put("start_now", true)
    }
    else -> buildJsonObject { put("id", "s1") }
}
