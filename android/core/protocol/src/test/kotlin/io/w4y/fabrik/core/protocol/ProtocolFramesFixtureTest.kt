package io.w4y.fabrik.core.protocol

import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ProtocolFramesFixtureTest {
    private fun frames(): JsonObject =
        ProtocolFixtures.json("protocol_frames.json").obj("frames")

    private fun roundTrips(name: String, raw: JsonObject): WireFrame {
        val decoded = WireFrameCodec.decode(raw.toString())
        val encoded = FabrikJson.parseToJsonElement(WireFrameCodec.encode(decoded))
        assertEquals(raw, encoded, "round-trip $name")
        return decoded
    }

    @Test
    fun mobileHelloFixtureMatches() {
        val raw = frames().obj("mobile_hello")
        val frame = assertIs<HelloFrame>(roundTrips("mobile_hello", raw))
        assertEquals(FrameTypes.HELLO, frame.type)
        assertEquals(1, frame.protocol)
        assertEquals("1.4.0", frame.appVersion)
        assertEquals(ProtocolConstants.CLIENT_KIND_MOBILE, frame.clientKind)
        assertEquals("", frame.serverId)
        assertEquals("", frame.bootId)
        assertEquals(0L, frame.sinceSeq)
    }

    @Test
    fun serverHelloFixtureMatches() {
        val raw = frames().obj("server_hello")
        val frame = assertIs<HelloFrame>(roundTrips("server_hello", raw))
        assertEquals(1, frame.protocol)
        assertEquals("2.4.0", frame.appVersion)
        assertNull(frame.clientKind)
        assertEquals("srv-7f3a2c1d", frame.serverId)
        assertEquals("0123456789abcdef0123456789abcdef", frame.bootId)
    }

    @Test
    fun callFrameFixtureMatches() {
        val raw = frames().obj("call")
        val frame = assertIs<CallFrame>(roundTrips("call", raw))
        assertEquals("c-1", frame.id)
        assertEquals("ChatService.ListProjectSessions", frame.method)
        assertEquals(listOf("/home/user/fabrik"), frame.args.map { (it as JsonPrimitive).content })
    }

    @Test
    fun resultFramesFixtureMatch() {
        val okRaw = frames().obj("result_ok")
        val okFrame = assertIs<ResultFrame>(roundTrips("result_ok", okRaw))
        assertEquals("c-1", okFrame.id)
        assertTrue(okFrame.ok)
        assertEquals("""{"sessions":[]}""", okFrame.value.toString())
        assertNull(okFrame.error)

        val errorRaw = frames().obj("result_error")
        val errorFrame = assertIs<ResultFrame>(roundTrips("result_error", errorRaw))
        assertEquals("c-2", errorFrame.id)
        assertEquals(false, errorFrame.ok)
        assertNull(errorFrame.value)
        assertEquals("permission_denied: capability chat", errorFrame.error)
    }

    @Test
    fun cancelEventResyncByeFramesMatch() {
        val cancel = assertIs<CancelFrame>(roundTrips("cancel", frames().obj("cancel")))
        assertEquals("c-1", cancel.id)

        val event = assertIs<EventFrame>(roundTrips("event", frames().obj("event")))
        assertEquals(42L, event.seq)
        assertEquals(EventNames.CANVAS_CHAT_PATCH, event.name)
        val data = assertIs<JsonObject>(event.data)
        assertEquals("sess-1", data.string("session_id"))
        assertEquals("turn-1", data.string("turn_id"))

        val resync = assertIs<ResyncFrame>(roundTrips("resync", frames().obj("resync")))
        assertEquals(100L, resync.lastSeq)

        val bye = assertIs<ByeFrame>(roundTrips("bye", frames().obj("bye")))
        assertEquals(ByeReasons.VERSION_MISMATCH, bye.reason)
        assertEquals("2.4.0", bye.appVersion)
    }

    @Test
    fun permissionsFixtureMatches() {
        val raw = frames().obj("permissions")
        val view = FabrikJson.decodeFromString(PermissionsView.serializer(), raw.toString())
        assertEquals(PermissionPreset.FULL, view.preset)
        assertTrue(view.allProjects)
        assertEquals(Capability.ALL, view.caps)
        assertEquals(listOf("/home/user/fabrik", "/home/user/work"), view.roots)
        assertTrue(view.terminal)
        assertTrue(view.portForward)
        assertEquals("device-1", view.deviceId)
        assertEquals("Pixel 9", view.deviceName)
        assertTrue(view.has(Capability.CHAT))
        assertTrue(view.has(Capability.PORT_FORWARD))
        assertEquals(false, view.has("unknown_cap"))

        val encoded = FabrikJson.parseToJsonElement(
            FabrikJson.encodeToString(PermissionsView.serializer(), view),
        )
        assertEquals(raw, encoded, "round-trip permissions")
    }

    @Test
    fun unknownFrameTypeFallsBackToUnknownFrame() {
        val raw = JsonObject(
            mapOf(
                "type" to JsonPrimitive("mystery"),
                "payload" to JsonObject(mapOf("x" to JsonPrimitive(1))),
            ),
        )
        val frame = WireFrameCodec.decode(raw.toString())
        val unknown = assertIs<UnknownFrame>(frame)
        assertEquals("mystery", unknown.rawType)
        assertEquals("mystery", unknown.type)
        assertEquals(
            raw,
            FabrikJson.parseToJsonElement(WireFrameCodec.encode(unknown)),
            "unknown frame round-trip",
        )
    }

    @Test
    fun extraUnknownFieldsAreIgnored() {
        val raw = """{"type":"hello","protocol":1,"app_version":"2.4.0","server_id":"srv",""" +
            """"boot_id":"boot","future_field":{"a":1}}"""
        val frame = assertIs<HelloFrame>(WireFrameCodec.decode(raw))
        assertEquals("srv", frame.serverId)
        assertEquals("boot", frame.bootId)
    }

    @Test
    fun malformedFramesAreRejected() {
        assertFailsWith<IllegalArgumentException> { WireFrameCodec.decode("{}") }
        assertFailsWith<IllegalArgumentException> { WireFrameCodec.decode("[]") }
        assertFailsWith<IllegalArgumentException> { WireFrameCodec.decode("{") }
        assertFailsWith<IllegalArgumentException> { WireFrameCodec.decode("""{"type":1}""") }
    }

    @Test
    fun rpcMethodNamesAreStable() {
        assertEquals("\$server.Permissions", RpcMethods.SERVER_PERMISSIONS)
        assertEquals("\$server.RevokeSelf", RpcMethods.SERVER_REVOKE_SELF)
        assertEquals("ChatService.ListProjectSessions", RpcMethods.ChatService.LIST_PROJECT_SESSIONS)
        assertEquals("ChatService.SendStreamWithAttachments", RpcMethods.ChatService.SEND_STREAM_WITH_ATTACHMENTS)
        assertEquals("CanvasService.ListProjects", RpcMethods.CanvasService.LIST_PROJECTS)
        assertEquals("WorkspaceService.GetRecentRepos", RpcMethods.WorkspaceService.GET_RECENT_REPOS)
        assertEquals("ServerInfoService.Info", RpcMethods.ServerInfoService.INFO)
    }
}
