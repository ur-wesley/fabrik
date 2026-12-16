package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.network.RecordingExecutor
import io.w4y.fabrik.core.network.TestTlsIdentity
import io.w4y.fabrik.core.protocol.ByeReasons
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.EventFrame
import io.w4y.fabrik.core.protocol.EventNames
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HelloFrame
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.ProtocolConstants
import io.w4y.fabrik.core.protocol.ResyncFrame
import io.w4y.fabrik.core.network.tls.FabrikOkHttpFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Dispatcher as OkHttpDispatcher
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.Executors
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class OkHttpFabrikRemoteSessionTest {
    private lateinit var identity: TestTlsIdentity
    private lateinit var server: MockWebServer

    @BeforeTest
    fun setUp() {
        identity = TestTlsIdentity.create()
        server = MockWebServer()
        server.useHttps(identity.socketFactory, false)
        server.start()
    }

    @AfterTest
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun sendsBearerMobileHelloAndPermissionsWithoutOrigin(): Unit = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            val connected = awaitConnected(session)
            assertEquals("srv-1", connected.serverId)
            assertEquals("boot-1", connected.bootId)
            assertEquals(listOf("view", "chat"), connected.permissions.caps)
            assertEquals("dev-1", connected.permissions.deviceId)

            val hello = listener.helloFrames.single()
            assertEquals(ProtocolConstants.PROTOCOL_VERSION, hello.protocol)
            assertEquals(ProtocolConstants.CLIENT_KIND_MOBILE, hello.clientKind)
            assertEquals("1.0.0", hello.appVersion)
            assertEquals(0L, hello.sinceSeq)

            val recorded = server.takeRequest()
            assertEquals("GET", recorded.method)
            assertEquals("/v1/ws", recorded.path)
            assertEquals("Bearer tok-123", recorded.getHeader("Authorization"))
            assertNull(recorded.getHeader("Origin"))
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun streamsTypedEventsInOrder(): Unit = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            val received = async(start = CoroutineStart.UNDISPATCHED) {
                session.events.take(2).toList()
            }
            val patch = CanvasChatPatchEvent(
                sessionId = "sess-1",
                turnId = "turn-1",
                event = PatchEvent(kind = "agent", reply = "hi"),
            )
            listener.send(
                EventFrame(
                    seq = 7L,
                    name = EventNames.CANVAS_CHAT_PATCH,
                    data = FabrikJson.encodeToJsonElement(CanvasChatPatchEvent.serializer(), patch),
                ),
            )
            listener.send(EventFrame(seq = 8L, name = "custom-event"))

            val events = withTimeout(5_000L) { received.await() }
            val first = events[0] as FabrikEvent.ChatPatch
            assertEquals(7L, first.seq)
            assertEquals("sess-1", first.payload.sessionId)
            assertEquals("hi", first.payload.event.reply)
            val second = events[1] as FabrikEvent.Unknown
            assertEquals(8L, second.seq)
            assertEquals("custom-event", second.name)
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun concurrentCallsAndCancellationSendsCancelFrame(): Unit = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)

            val echo = async {
                session.callJson("Test.Echo", JsonArray(listOf(JsonPrimitive("a"))))
            }
            val echoCall = withTimeout(5_000L) { listener.calls.receive() }
            assertEquals("Test.Echo", echoCall.method)
            assertEquals("a", echoCall.args.single().jsonPrimitive.content)
            listener.reply(echoCall.id, JsonPrimitive("echo-a"))
            assertEquals("echo-a", echo.await()?.jsonPrimitive?.content)

            val batch = (1..8).map { index ->
                async {
                    session.callJson("Test.Echo", JsonArray(listOf(JsonPrimitive("v$index"))))
                }
            }
            val serverCalls = (1..8).map {
                withTimeout(5_000L) { listener.calls.receive() }
            }
            for (call in serverCalls.reversed()) {
                listener.reply(call.id, call.args.single())
            }
            batch.forEachIndexed { index, deferred ->
                assertEquals("v${index + 1}", deferred.await()?.jsonPrimitive?.content)
            }

            val slow = async { session.callJson("Test.Slow", JsonArray(emptyList())) }
            val slowCall = withTimeout(5_000L) { listener.calls.receive() }
            slow.cancel()
            val cancel = withTimeout(5_000L) { listener.cancels.receive() }
            assertEquals(slowCall.id, cancel.id)
            withTimeout(5_000L) { slow.join() }
            assertTrue(slow.isCancelled)
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun serverErrorBecomesRpcException(): Unit = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            val call = async {
                runCatching { session.callJson("ChatService.Nope", JsonArray(emptyList())) }
            }
            val frame = withTimeout(5_000L) { listener.calls.receive() }
            listener.replyError(frame.id, "permission_denied: capability chat")
            val outcome = call.await()
            val failure = outcome.exceptionOrNull() as RpcException
            assertEquals("ChatService.Nope", failure.method)
            assertTrue(failure.message.contains("permission_denied"))
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun reconnectCarriesLastSeenSequence(): Unit = runBlocking {
        val first = ScriptedWsServer()
        val second = ScriptedWsServer()
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            val event = async(start = CoroutineStart.UNDISPATCHED) { session.events.first() }
            first.send(EventFrame(seq = 5L, name = "custom-event"))
            withTimeout(5_000L) { event.await() }

            first.cancelSocket()
            awaitTrue { second.helloFrames.size == 1 }
            assertEquals(5L, second.helloFrames.single().sinceSeq)
            awaitTrue { second.hasPermissionsRequest() }
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun transientFailureEntersReconnectingAndRetries(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(500).setBody("boom"))
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        val states = CopyOnWriteArrayList<ConnectionState>()
        val collector = launch { session.connectionState.collect { states += it } }
        try {
            session.connect()
            awaitTrue { states.any { it is ConnectionState.Reconnecting } }
            val reconnecting = states.first { it is ConnectionState.Reconnecting } as ConnectionState.Reconnecting
            assertEquals(1, reconnecting.attempt)
            assertTrue(reconnecting.nextRetryMs in 30L..90L)
            assertTrue(reconnecting.lastError.isNotEmpty())

            val connected = awaitConnected(session)
            assertEquals("srv-1", connected.serverId)
            awaitTrue { listener.helloFrames.size == 1 }
        } finally {
            collector.cancel()
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun resyncFrameEmitsServerResync(): Unit = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            val resync = async(start = CoroutineStart.UNDISPATCHED) { session.resyncSignals.first() }
            listener.send(ResyncFrame(lastSeq = 42L))
            assertEquals(ResyncReason.SERVER_RESYNC, withTimeout(5_000L) { resync.await() })
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun bootIdChangeResetsSequenceAndEmitsBootIdChanged(): Unit = runBlocking {
        val first = ScriptedWsServer()
        val second = ScriptedWsServer(hello = serverHello(bootId = "boot-2"))
        val third = ScriptedWsServer(hello = serverHello(bootId = "boot-2"))
        enqueue(first)
        enqueue(second)
        enqueue(third)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            val event = async(start = CoroutineStart.UNDISPATCHED) { session.events.first() }
            first.send(EventFrame(seq = 5L, name = "custom-event"))
            withTimeout(5_000L) { event.await() }

            val reasons = CopyOnWriteArrayList<ResyncReason>()
            val collector = launch(start = CoroutineStart.UNDISPATCHED) {
                session.resyncSignals.collect { reasons += it }
            }
            first.cancelSocket()
            awaitTrue { second.hasPermissionsRequest() }
            awaitTrue { reasons.contains(ResyncReason.BOOT_ID_CHANGED) }
            assertEquals(5L, second.helloFrames.single().sinceSeq)
            assertFalse(reasons.contains(ResyncReason.SERVER_RESYNC))

            second.cancelSocket()
            awaitTrue { third.helloFrames.size == 1 }
            assertEquals(0L, third.helloFrames.single().sinceSeq)
            collector.cancel()
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun byeRevokedStopsReconnect(): Unit = runBlocking {
        val first = ScriptedWsServer()
        val second = ScriptedWsServer()
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            first.sayBye(ByeReasons.REVOKED, 1008)
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.Revoked }
            }
            assertEquals(ConnectionState.Revoked, state)
            assertNull(withTimeoutOrNull(500L) { second.opened.await() })
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun byeShutdownReconnects(): Unit = runBlocking {
        val first = ScriptedWsServer()
        val second = ScriptedWsServer()
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)
            first.sayBye(ByeReasons.SHUTDOWN, 1001)
            awaitTrue { second.helloFrames.size == 1 }
            awaitTrue { second.hasPermissionsRequest() }
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun incompatibleServerHelloStopsWithVersionMismatch(): Unit = runBlocking {
        val first = ScriptedWsServer(hello = serverHello().copy(protocol = 2, appVersion = "9.9.9"))
        val second = ScriptedWsServer()
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.VersionMismatch }
            } as ConnectionState.VersionMismatch
            assertEquals("9.9.9", state.serverVersion)
            assertNull(withTimeoutOrNull(500L) { second.opened.await() })
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun wrongPinStopsWithPinMismatch(): Unit = runBlocking {
        val wrong = "0".repeat(64)
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, fingerprint = wrong)
        try {
            session.connect()
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.PinMismatch }
            } as ConnectionState.PinMismatch
            assertEquals(wrong, state.expected)
            assertEquals(identity.fingerprint, state.actual)
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun teardownFailsPendingAndRacingCallsWithoutHanging() = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope)
        try {
            session.connect()
            awaitConnected(session)

            val pending = async { runCatching { session.callJson("Test.Hold", JsonArray(emptyList())) } }
            withTimeout(5_000L) { listener.calls.receive() }
            val racers = (1..32).map {
                async { runCatching { session.callJson("Test.Race", JsonArray(emptyList())) } }
            }
            session.disconnect()

            val pendingFailure = withTimeout(5_000L) { pending.await() }.exceptionOrNull()
            assertTrue(pendingFailure is RpcException)
            val racerOutcomes = withTimeout(5_000L) { racers.map { it.await() } }
            for (outcome in racerOutcomes) {
                assertTrue(outcome.exceptionOrNull() is RpcException)
            }
            assertEquals(ConnectionState.Disconnected, session.connectionState.value)
        } finally {
            session.close()
            scope.cancel()
        }
    }

    @Test
    fun closeReleasesOwnedScopeAndHttpClientResources() = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val session = OkHttpFabrikRemoteSession(
            config = FabrikConnectionConfig(
                envId = "env-1",
                wssUrl = "wss://127.0.0.1:${server.port}",
                fingerprint = identity.fingerprint,
                token = "tok-123",
                appVersion = "1.0.0",
            ),
            reconnectMinMs = 30L,
            reconnectMaxMs = 90L,
        )
        session.connect()
        awaitConnected(session)

        session.close()

        awaitTrue { session.ownedResourcesReleased() }
        assertEquals(ConnectionState.Disconnected, session.connectionState.value)
        val outcome = runCatching { session.callJson("Test.Echo", JsonArray(emptyList())) }
        assertTrue(outcome.exceptionOrNull() is RpcException)
        session.close()
    }

    @Test
    fun closeReleasesOwnedHttpClientOffCallerThread() = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val callerThread = Thread.currentThread()
        val recorder = RecordingExecutor(Executors.newCachedThreadPool())
        val session = OkHttpFabrikRemoteSession(
            config = FabrikConnectionConfig(
                envId = "env-1",
                wssUrl = "wss://127.0.0.1:${server.port}",
                fingerprint = identity.fingerprint,
                token = "tok-123",
                appVersion = "1.0.0",
            ),
            reconnectMinMs = 30L,
            reconnectMaxMs = 90L,
            clientFactory = { cfg ->
                FabrikOkHttpFactory.pinned(cfg.fingerprint, FabrikOkHttpFactory.Timeouts.WEB_SOCKET)
                    .newBuilder()
                    .dispatcher(OkHttpDispatcher(recorder))
                    .build()
            },
        )
        session.connect()
        awaitConnected(session)

        session.close()

        awaitTrue { session.ownedResourcesReleased() }
        val shutdownThread = recorder.shutdownThreads.singleOrNull()
        assertNotNull(shutdownThread, "session did not release its OkHttp client")
        assertTrue(
            shutdownThread !== callerThread,
            "OkHttp client was released on the caller thread ${callerThread.name}",
        )
    }

    @Test
    fun closeLeavesCallerSuppliedClientAndScopeRunning() = runBlocking {
        val listener = ScriptedWsServer()
        enqueue(listener)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val client: OkHttpClient = FabrikOkHttpFactory.pinned(
            identity.fingerprint,
            FabrikOkHttpFactory.Timeouts.WEB_SOCKET,
        )
        val session = OkHttpFabrikRemoteSession(
            config = FabrikConnectionConfig(
                envId = "env-1",
                wssUrl = "wss://127.0.0.1:${server.port}",
                fingerprint = identity.fingerprint,
                token = "tok-123",
                appVersion = "1.0.0",
            ),
            client = client,
            scope = scope,
            reconnectMinMs = 30L,
            reconnectMaxMs = 90L,
        )
        try {
            session.connect()
            awaitConnected(session)
            session.close()

            assertTrue(scope.isActive)
            assertFalse(client.dispatcher.executorService.isShutdown)
        } finally {
            scope.cancel()
            client.dispatcher.executorService.shutdown()
        }
    }

    private fun enqueue(listener: ScriptedWsServer) {
        server.enqueue(MockResponse().withWebSocketUpgrade(listener))
    }

    private fun serverHello(
        serverId: String = "srv-1",
        bootId: String = "boot-1",
    ): HelloFrame = HelloFrame(
        protocol = ProtocolConstants.PROTOCOL_VERSION,
        appVersion = "2.4.0",
        serverId = serverId,
        bootId = bootId,
    )

    private fun session(
        scope: CoroutineScope,
        fingerprint: String = identity.fingerprint,
    ): OkHttpFabrikRemoteSession = OkHttpFabrikRemoteSession(
        config = FabrikConnectionConfig(
            envId = "env-1",
            wssUrl = "wss://127.0.0.1:${server.port}",
            fingerprint = fingerprint,
            token = "tok-123",
            appVersion = "1.0.0",
        ),
        scope = scope,
        reconnectMinMs = 30L,
        reconnectMaxMs = 90L,
    )

    private suspend fun awaitConnected(session: OkHttpFabrikRemoteSession): ConnectionState.Connected =
        withTimeout(5_000L) {
            session.connectionState.first { it is ConnectionState.Connected }
        } as ConnectionState.Connected

    private suspend fun awaitTrue(condition: () -> Boolean) {
        withTimeout(5_000L) {
            while (!condition()) delay(10L)
        }
    }
}
