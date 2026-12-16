package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.network.TestTlsIdentity
import io.w4y.fabrik.core.protocol.ByeFrame
import io.w4y.fabrik.core.protocol.ByeReasons
import io.w4y.fabrik.core.protocol.HelloFrame
import io.w4y.fabrik.core.protocol.ProtocolConstants
import io.w4y.fabrik.core.protocol.WireFrameCodec
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import okhttp3.WebSocket
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class OkHttpFabrikRemoteSessionVersionFallbackTest {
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
    fun versionMismatchByeRenegotiatesSupportedServerVersionAndConnects(): Unit = runBlocking {
        val first = ScriptedWsServer(helloHandler = versionGateHelloHandler(acceptedVersion = "3.3.0"))
        val second = ScriptedWsServer(helloHandler = versionGateHelloHandler(acceptedVersion = "3.3.0"))
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, appVersion = "0.1.0")
        val states = CopyOnWriteArrayList<ConnectionState>()
        val collector = launch { session.connectionState.collect { states += it } }
        try {
            session.connect()
            val connected = awaitConnected(session)
            assertEquals("srv-1", connected.serverId)
            assertEquals("0.1.0", first.helloFrames.single().appVersion)
            assertEquals(ProtocolConstants.CLIENT_KIND_MOBILE, first.helloFrames.single().clientKind)
            awaitTrue { second.helloFrames.size == 1 }
            val retriedHello = second.helloFrames.single()
            assertEquals(ProtocolConstants.PROTOCOL_VERSION, retriedHello.protocol)
            assertEquals("3.3.0", retriedHello.appVersion)
            assertEquals(ProtocolConstants.CLIENT_KIND_MOBILE, retriedHello.clientKind)
            assertTrue(second.hasPermissionsRequest())
            assertFalse(states.any { it is ConnectionState.VersionMismatch })
            assertFalse(states.any { it is ConnectionState.Reconnecting })
        } finally {
            collector.cancel()
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun versionMismatchByeRenegotiatesDevServerVersionAndConnects(): Unit = runBlocking {
        val first = ScriptedWsServer(helloHandler = versionGateHelloHandler(acceptedVersion = "dev"))
        val second = ScriptedWsServer(helloHandler = versionGateHelloHandler(acceptedVersion = "dev"))
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, appVersion = "0.1.0")
        try {
            session.connect()
            awaitConnected(session)
            awaitTrue { second.helloFrames.size == 1 }
            assertEquals("dev", second.helloFrames.single().appVersion)
            assertTrue(second.hasPermissionsRequest())
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun versionMismatchByeStopsWhenRetryIsRejectedAgain(): Unit = runBlocking {
        val first = ScriptedWsServer(helloHandler = versionRejectingHelloHandler("3.3.0"))
        val second = ScriptedWsServer(helloHandler = versionRejectingHelloHandler("3.3.0"))
        val third = ScriptedWsServer(helloHandler = versionRejectingHelloHandler("3.3.0"))
        enqueue(first)
        enqueue(second)
        enqueue(third)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, appVersion = "0.1.0")
        try {
            session.connect()
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.VersionMismatch }
            } as ConnectionState.VersionMismatch
            assertEquals("3.3.0", state.serverVersion)
            awaitTrue { second.helloFrames.size == 1 }
            assertEquals("3.3.0", second.helloFrames.single().appVersion)
            assertNull(withTimeoutOrNull(500L) { third.opened.await() })
            assertEquals(1, second.helloFrames.size)
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun versionMismatchByeWithIncompatibleMajorStopsImmediately(): Unit = runBlocking {
        val first = ScriptedWsServer(helloHandler = versionRejectingHelloHandler("4.0.0"))
        val second = ScriptedWsServer(helloHandler = versionRejectingHelloHandler("4.0.0"))
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, appVersion = "0.1.0")
        try {
            session.connect()
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.VersionMismatch }
            } as ConnectionState.VersionMismatch
            assertEquals("4.0.0", state.serverVersion)
            assertEquals("0.1.0", first.helloFrames.single().appVersion)
            assertNull(withTimeoutOrNull(500L) { second.opened.await() })
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun versionMismatchByeWithEmptyServerVersionStopsImmediately(): Unit = runBlocking {
        val first = ScriptedWsServer(helloHandler = versionRejectingHelloHandler(null))
        val second = ScriptedWsServer(helloHandler = versionRejectingHelloHandler(null))
        enqueue(first)
        enqueue(second)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        val session = session(scope, appVersion = "0.1.0")
        try {
            session.connect()
            val state = withTimeout(5_000L) {
                session.connectionState.first { it is ConnectionState.VersionMismatch }
            } as ConnectionState.VersionMismatch
            assertEquals("", state.serverVersion)
            assertNull(withTimeoutOrNull(500L) { second.opened.await() })
        } finally {
            session.disconnect()
            scope.cancel()
        }
    }

    @Test
    fun supportedServerVersionPredicateAcceptsOnlyProtocolV1FabrikVersions() {
        assertTrue(isSupportedFabrikServerVersion("dev"))
        assertTrue(isSupportedFabrikServerVersion("3.3.0"))
        assertTrue(isSupportedFabrikServerVersion("v3.3.0"))
        assertTrue(isSupportedFabrikServerVersion("V3.3.0"))
        assertTrue(isSupportedFabrikServerVersion("3.4.0-rc1"))
        assertTrue(isSupportedFabrikServerVersion("3.3"))
        assertFalse(isSupportedFabrikServerVersion(""))
        assertFalse(isSupportedFabrikServerVersion("4.0.0"))
        assertFalse(isSupportedFabrikServerVersion("v4.0.0"))
        assertFalse(isSupportedFabrikServerVersion("3"))
        assertFalse(isSupportedFabrikServerVersion("3.x.0"))
        assertFalse(isSupportedFabrikServerVersion("dev-3.3.0"))
    }

    private fun enqueue(listener: ScriptedWsServer) {
        server.enqueue(MockResponse().withWebSocketUpgrade(listener))
    }

    private fun session(
        scope: CoroutineScope,
        appVersion: String,
    ): OkHttpFabrikRemoteSession = OkHttpFabrikRemoteSession(
        config = FabrikConnectionConfig(
            envId = "env-1",
            wssUrl = "wss://127.0.0.1:${server.port}",
            fingerprint = identity.fingerprint,
            token = "tok-123",
            appVersion = appVersion,
        ),
        scope = scope,
        reconnectMinMs = 30L,
        reconnectMaxMs = 90L,
    )

    private fun versionGateHelloHandler(
        acceptedVersion: String,
        serverVersion: String = acceptedVersion,
    ): (WebSocket, HelloFrame) -> Unit = { socket, clientHello ->
        if (clientHello.appVersion == acceptedVersion) {
            socket.send(
                WireFrameCodec.encode(
                    HelloFrame(
                        protocol = ProtocolConstants.PROTOCOL_VERSION,
                        appVersion = serverVersion,
                        serverId = "srv-1",
                        bootId = "boot-1",
                    ),
                ),
            )
        } else {
            socket.send(
                WireFrameCodec.encode(
                    ByeFrame(reason = ByeReasons.VERSION_MISMATCH, appVersion = serverVersion),
                ),
            )
            socket.close(1008, ByeReasons.VERSION_MISMATCH)
        }
    }

    private fun versionRejectingHelloHandler(serverVersion: String?): (WebSocket, HelloFrame) -> Unit =
        { socket, _ ->
            socket.send(
                WireFrameCodec.encode(
                    ByeFrame(reason = ByeReasons.VERSION_MISMATCH, appVersion = serverVersion),
                ),
            )
            socket.close(1008, ByeReasons.VERSION_MISMATCH)
        }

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
