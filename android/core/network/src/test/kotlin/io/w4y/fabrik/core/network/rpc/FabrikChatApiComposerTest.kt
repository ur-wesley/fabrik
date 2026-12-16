package io.w4y.fabrik.core.network.rpc

import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.ResyncReason
import io.w4y.fabrik.core.network.ws.RpcException
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.RpcMethods
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class FabrikChatApiComposerTest {
    @Test
    fun sendStreamWithAttachmentsSendsExactArgsAndDecodesResult(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("hello", args[1].jsonPrimitive.content)
            assertEquals("""[{"id":"a1"}]""", args[2].jsonPrimitive.content)
            json(
                """{"events":[],"replies":["ok"],"session":{"id":"s1"},""" +
                    """"artifacts_changed":true}""",
            )
        }
        val result = FabrikChatApi(fake).sendStreamWithAttachments(
            "s1",
            "hello",
            """[{"id":"a1"}]""",
        )
        assertEquals(listOf("ok"), result.replies)
        assertEquals("s1", result.session.id)
        assertTrue(result.artifactsChanged)
        assertEquals(
            listOf(RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS),
            fake.calls.map { it.method },
        )
    }

    @Test
    fun listProjectFilesSendsBoardRepoQueryLimitAndDecodesFiles(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.CanvasService.LIST_PROJECT_FILES) {
            json("""[{"path":"src/Composer.kt","dir":"src","name":"Composer.kt"}]""")
        }
        val api = FabrikChatApi(fake)
        val files = api.listProjectFiles("b1", "/repo", "composer", 7)
        assertEquals("src/Composer.kt", files.single().path)
        assertEquals("src", files.single().dir)
        assertEquals("Composer.kt", files.single().name)

        val defaulted = api.listProjectFiles("b1", "/repo")
        assertEquals("src/Composer.kt", defaulted.single().path)
        assertEquals(
            listOf(
                listOf("b1", "/repo", "composer", "7"),
                listOf("b1", "/repo", "", "24"),
            ),
            fake.calls.map { call -> call.args.map { it.jsonPrimitive.content } },
        )
        assertTrue(fake.calls.all { it.method == RpcMethods.CanvasService.LIST_PROJECT_FILES })
    }

    @Test
    fun getSessionToolsDecodesSkillsMcpAndWarnings(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.ChatService.GET_SESSION_TOOLS) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("/repo", args[1].jsonPrimitive.content)
            json(
                """{"session_id":"s1","skills":[{"id":"sk1","title":"Skill",""" +
                    """"description":"desc","source":"repo","scope":"project",""" +
                    """"default_enabled":true,"enabled":true,"overridden":false}],""" +
                    """"mcp":[{"name":"fabrik","transport":"stdio","source":"config",""" +
                    """"config_path":"/c","probe_state":"ok","error":"","available":true,""" +
                    """"repo_local":true,"default_enabled":true,"enabled":false,""" +
                    """"overridden":true}],"discovery_warnings":["w1"],"has_overrides":true}""",
            )
        }
        val state = FabrikChatApi(fake).getSessionTools("s1", "/repo")
        assertEquals("s1", state.sessionId)
        val skill = state.skills.single()
        assertEquals("sk1", skill.id)
        assertTrue(skill.defaultEnabled)
        assertTrue(skill.enabled)
        val mcp = state.mcp.single()
        assertEquals("/c", mcp.configPath)
        assertEquals("ok", mcp.probeState)
        assertTrue(mcp.available)
        assertTrue(mcp.repoLocal)
        assertTrue(mcp.overridden)
        assertEquals(listOf("w1"), state.discoveryWarnings)
        assertTrue(state.hasOverrides)
        assertCall(fake, RpcMethods.ChatService.GET_SESSION_TOOLS, "s1", "/repo")
    }

    @Test
    fun editQueuedSendsSessionQueueAndBodyAndDecodesItem(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.ChatService.EDIT_QUEUED) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("q1", args[1].jsonPrimitive.content)
            assertEquals("edited body", args[2].jsonPrimitive.content)
            json(
                """{"id":"q1","session_id":"s1","body":"edited body","attachments_json":"",""" +
                    """"source":"user","dedupe_key":"","created_at":"2026-01-01T00:00:00Z",""" +
                    """"position":2}""",
            )
        }
        val item = FabrikChatApi(fake).editQueued("s1", "q1", "edited body")
        assertEquals("q1", item.id)
        assertEquals("edited body", item.body)
        assertEquals(2, item.position)
        assertCall(fake, RpcMethods.ChatService.EDIT_QUEUED, "s1", "q1", "edited body")
    }

    @Test
    fun reorderQueuedSendsSessionQueueAndBeforeQueueId(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.onNull(RpcMethods.ChatService.REORDER_QUEUED)
        val api = FabrikChatApi(fake)
        api.reorderQueued("s1", "q2", "q1")
        api.reorderQueued("s1", "q2")
        assertEquals(
            listOf(
                listOf("s1", "q2", "q1"),
                listOf("s1", "q2", ""),
            ),
            fake.calls.map { call -> call.args.map { it.jsonPrimitive.content } },
        )
        assertTrue(fake.calls.all { it.method == RpcMethods.ChatService.REORDER_QUEUED })
    }

    @Test
    fun steerQueuedSendsSessionAndQueueIdToSteerMethod(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.onNull(RpcMethods.ChatService.STEER)
        FabrikChatApi(fake).steerQueued("s1", "q2")
        assertCall(fake, RpcMethods.ChatService.STEER, "s1", "q2")
    }

    @Test
    fun compactWithInstructionsDecodesSession(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.ChatService.COMPACT_WITH_INSTRUCTIONS) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("keep decisions", args[1].jsonPrimitive.content)
            json("""{"id":"s1","last_compacted_at":"2026-01-02T00:00:00Z"}""")
        }
        val session = FabrikChatApi(fake).compactWithInstructions("s1", "keep decisions")
        assertEquals("s1", session.id)
        assertEquals("2026-01-02T00:00:00Z", session.lastCompactedAt)
        assertCall(
            fake,
            RpcMethods.ChatService.COMPACT_WITH_INSTRUCTIONS,
            "s1",
            "keep decisions",
        )
    }

    @Test
    fun createWorktreeSendsBoardSessionSlugAndDecodesInfo(): Unit = runBlocking {
        val fake = FakeComposerSession()
        fake.on(RpcMethods.ChatService.CREATE_WORKTREE) {
            json("""{"path":"/repo-wt","branch":"fabrik/chat-fix-abc","base_branch":"main"}""")
        }
        val api = FabrikChatApi(fake)
        val info = api.createWorktree("b1", "s1", "fix")
        assertEquals("/repo-wt", info.path)
        assertEquals("fabrik/chat-fix-abc", info.branch)
        assertEquals("main", info.baseBranch)

        val defaulted = api.createWorktree("b1", "s1")
        assertEquals("/repo-wt", defaulted.path)
        assertEquals(
            listOf(
                listOf("b1", "s1", "fix"),
                listOf("b1", "s1", ""),
            ),
            fake.calls.map { call -> call.args.map { it.jsonPrimitive.content } },
        )
        assertTrue(fake.calls.all { it.method == RpcMethods.ChatService.CREATE_WORKTREE })
    }

    private fun assertCall(fake: FakeComposerSession, method: String, vararg expectedArgs: String) {
        val call = fake.calls.lastOrNull { it.method == method }
        assertNotNull(call, "expected a call to $method")
        assertEquals(expectedArgs.toList(), call.args.map { it.jsonPrimitive.content })
    }

    private fun json(text: String): JsonElement = FabrikJson.parseToJsonElement(text)

    private class FakeComposerSession : FabrikRemoteSession {
        val calls = mutableListOf<RecordedCall>()
        private val handlers = mutableMapOf<String, (JsonArray) -> JsonElement?>()

        override val connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
        override val events = MutableSharedFlow<FabrikEvent>()
        override val resyncSignals = MutableSharedFlow<ResyncReason>()

        fun on(method: String, handler: (JsonArray) -> JsonElement?) {
            handlers[method] = handler
        }

        fun onNull(vararg methods: String) {
            for (method in methods) on(method) { null }
        }

        override fun connect() {
            // No-op for the fake.
        }

        override fun disconnect() {
            // No-op for the fake.
        }

        override fun reconnectNow() {
            // No-op for the fake.
        }

        override suspend fun <T> call(
            method: String,
            args: JsonArray,
            deserializer: KSerializer<T>,
        ): T {
            val element = callJson(method, args)
            return FabrikJson.decodeFromJsonElement(deserializer, element ?: JsonNull)
        }

        override suspend fun callJson(method: String, args: JsonArray): JsonElement? {
            calls += RecordedCall(method, args)
            val handler = handlers[method] ?: throw RpcException(method, "unknown method")
            return handler(args)
        }
    }

    private data class RecordedCall(val method: String, val args: JsonArray)
}
