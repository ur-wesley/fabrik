package io.w4y.fabrik.android.session

import io.w4y.fabrik.android.mock.MockFabrikRemoteSession
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikConnectionConfig
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.ResyncReason
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.PublicDevice
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentStore
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentTokenVault
import io.w4y.fabrik.feature.environments.store.SavedEnvironment
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class ActiveSessionManagerTest {
    private val fingerprint = "ab".repeat(32)

    private fun environment(
        repository: EnvironmentRepository,
        serverId: String,
        host: String,
        name: String,
        token: String = "tok-$serverId",
    ): SavedEnvironment = repository.savePaired(
        PairedCredentials(
            wssUrl = "wss://$host:7420",
            host = host,
            port = 7420,
            fingerprint = fingerprint,
            token = token,
            device = PublicDevice(id = "device-$serverId", name = "Pixel Test"),
            serverId = serverId,
        ),
        name,
    )

    private fun TestScope.harness(
        vault: InMemoryEnvironmentTokenVault = InMemoryEnvironmentTokenVault(),
    ): Harness {
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), vault)
        val created = mutableListOf<TrackingSession>()
        val configs = mutableListOf<FabrikConnectionConfig>()
        val manager = ActiveSessionManager(
            repository = repository,
            sessionFactory = { config ->
                configs += config
                TrackingSession(MockFabrikRemoteSession(stepDelayMs = 0L)).also { created += it }
            },
            scope = this,
            appVersion = "9.9.9",
        )
        return Harness(repository, manager, created, configs)
    }

    @Test
    fun connectToEnvironmentLoadsConfigConnectsAndLoadsWorkspace() = runTest {
        val harness = harness()
        val env = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")

        harness.manager.connectToEnvironment(env)
        advanceUntilIdle()

        val config = harness.configs.single()
        assertEquals(env.id, config.envId)
        assertEquals("wss://10.0.0.1:7420", config.wssUrl)
        assertEquals(fingerprint, config.fingerprint)
        assertEquals("tok-srv-a", config.token)
        assertEquals("9.9.9", config.appVersion)
        val session = harness.created.single()
        assertEquals(1, session.connectCalls)

        assertFalse(harness.manager.isDemoMode.value)
        assertEquals(env.id, harness.manager.activeEnvironmentId.value)
        assertEquals(env.id, harness.repository.activeEnvironmentId.value)
        assertIs<ConnectionState.Connected>(harness.manager.connectionState.value)
        assertEquals(env.id, harness.manager.workspaceState.value.environmentId)
        assertEquals("Studio A", harness.manager.workspaceState.value.environmentName)
        assertEquals(3, harness.manager.workspaceState.value.projects.size)
        assertNotNull(harness.manager.activeController)
        assertSame(session, harness.manager.activeSession)
        harness.manager.close()
    }

    @Test
    fun switchingEnvironmentsDisconnectsPreviousSessionAndIsolatesChatState() = runTest {
        val harness = harness()
        val envA = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        val envB = environment(harness.repository, "srv-b", "10.0.0.2", "Studio B")

        harness.manager.connectToEnvironment(envA)
        advanceUntilIdle()
        val firstSession = harness.created[0]
        val firstController = assertNotNull(harness.manager.activeController)
        firstController.selectSession("sess-fabrik-wiring")
        advanceUntilIdle()
        assertEquals("sess-fabrik-wiring", firstController.state.value.selectedSessionId)
        assertEquals(4, firstController.state.value.thread?.messages?.size)

        harness.manager.connectToEnvironment(envB)
        advanceUntilIdle()

        assertEquals(1, firstSession.disconnectCalls)
        val secondSession = harness.created[1]
        assertEquals(1, secondSession.connectCalls)
        assertEquals(0, secondSession.disconnectCalls)
        assertTrue(firstController !== harness.manager.activeController)
        val state = harness.manager.workspaceState.value
        assertEquals(envB.id, state.environmentId)
        assertEquals("Studio B", state.environmentName)
        assertNull(state.selectedSessionId)
        assertNull(state.thread)
        assertEquals(envB.id, harness.repository.activeEnvironmentId.value)
        harness.manager.close()
    }

    @Test
    fun removingActiveEnvironmentDisconnectsAndClearsState() = runTest {
        val harness = harness()
        val envA = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        val envB = environment(harness.repository, "srv-b", "10.0.0.2", "Studio B")
        harness.manager.connectToEnvironment(envA)
        advanceUntilIdle()
        val session = harness.created.single()

        harness.manager.onEnvironmentRemoved(envB.id)
        assertEquals(0, session.disconnectCalls)
        assertNotNull(harness.manager.activeSession)

        harness.manager.onEnvironmentRemoved(envA.id)
        assertEquals(1, session.disconnectCalls)
        assertNull(harness.manager.activeSession)
        assertNull(harness.manager.activeController)
        assertEquals(ConnectionState.Disconnected, harness.manager.connectionState.value)
        assertNull(harness.manager.workspaceState.value.environmentId)
        assertFalse(harness.manager.isDemoMode.value)
        assertNull(harness.manager.activeEnvironmentId.value)
        harness.manager.close()
    }

    @Test
    fun demoModeSwitchesCleanlyAndBackToRealEnvironment() = runTest {
        val harness = harness()
        val envA = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        harness.manager.connectToEnvironment(envA)
        advanceUntilIdle()
        val realSession = harness.created.single()

        harness.manager.connectToDemo()
        advanceUntilIdle()

        assertEquals(1, realSession.disconnectCalls)
        assertTrue(harness.manager.isDemoMode.value)
        assertEquals("demo", harness.manager.activeEnvironmentId.value)
        val workspace = harness.manager.workspaceState.value
        assertEquals("demo", workspace.environmentId)
        assertEquals("Demo Environment", workspace.environmentName)
        assertEquals(3, workspace.projects.size)
        assertEquals(listOf("opencode", "claude"), workspace.providers.map { it.provider })
        assertIs<ConnectionState.Connected>(harness.manager.connectionState.value)
        assertNotNull(harness.manager.activeController)

        val envB = environment(harness.repository, "srv-b", "10.0.0.2", "Studio B")
        harness.manager.connectToEnvironment(envB)
        advanceUntilIdle()
        assertFalse(harness.manager.isDemoMode.value)
        assertEquals(envB.id, harness.manager.activeEnvironmentId.value)
        assertEquals(envB.id, harness.manager.workspaceState.value.environmentId)
        harness.manager.close()
    }

    @Test
    fun onAppForegroundReconnectsOnlyDisconnectedOrReconnectingRealSessions() = runTest {
        val harness = harness()
        val env = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        harness.manager.connectToEnvironment(env)
        advanceUntilIdle()
        val session = harness.created.single()

        harness.manager.onAppForeground()
        assertEquals(0, session.reconnectCalls)

        session.state.value = ConnectionState.Reconnecting(2, 1_000L, "socket dropped")
        harness.manager.onAppForeground()
        assertEquals(1, session.reconnectCalls)

        session.state.value = ConnectionState.Disconnected
        harness.manager.onAppForeground()
        assertEquals(2, session.reconnectCalls)

        session.state.value = ConnectionState.Connecting
        harness.manager.onAppForeground()
        assertEquals(2, session.reconnectCalls)
        harness.manager.close()
    }

    @Test
    fun connectToEnvironmentWithoutStoredTokenLeavesManagerDisconnected() = runTest {
        val vault = InMemoryEnvironmentTokenVault()
        val harness = harness(vault)
        val env = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        vault.deleteToken(env.id)

        assertFalse(harness.manager.connectToEnvironment(env))
        advanceUntilIdle()

        assertTrue(harness.created.isEmpty())
        assertNull(harness.manager.activeSession)
        assertEquals(ConnectionState.Disconnected, harness.manager.connectionState.value)
        assertNull(harness.manager.workspaceState.value.environmentId)
        harness.manager.close()
    }

    @Test
    fun reselectingActiveEnvironmentKeepsLiveSessionAndSelectedThread() = runTest {
        val harness = harness()
        val env = environment(harness.repository, "srv-a", "10.0.0.1", "Studio A")
        assertTrue(harness.manager.connectToEnvironment(env))
        advanceUntilIdle()
        val session = harness.created.single()
        val controller = assertNotNull(harness.manager.activeController)
        controller.selectSession("sess-fabrik-wiring")
        advanceUntilIdle()
        assertEquals("sess-fabrik-wiring", harness.manager.workspaceState.value.selectedSessionId)

        assertTrue(harness.manager.connectToEnvironment(env))
        advanceUntilIdle()

        assertEquals(1, harness.created.size)
        assertSame(session, harness.manager.activeSession)
        assertSame(controller, harness.manager.activeController)
        assertEquals(1, session.connectCalls)
        assertEquals(0, session.disconnectCalls)
        assertEquals("sess-fabrik-wiring", controller.state.value.selectedSessionId)
        assertEquals("sess-fabrik-wiring", harness.manager.workspaceState.value.selectedSessionId)
        harness.manager.close()
    }

    private data class Harness(
        val repository: EnvironmentRepository,
        val manager: ActiveSessionManager,
        val created: MutableList<TrackingSession>,
        val configs: MutableList<FabrikConnectionConfig>,
    )

    private class TrackingSession(
        private val delegate: FabrikRemoteSession,
    ) : FabrikRemoteSession {
        val state = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
        override val connectionState: StateFlow<ConnectionState> = state
        override val events: SharedFlow<FabrikEvent> get() = delegate.events
        override val resyncSignals: SharedFlow<ResyncReason> get() = delegate.resyncSignals
        var connectCalls = 0
        var disconnectCalls = 0
        var reconnectCalls = 0

        override fun connect() {
            connectCalls += 1
            state.value = ConnectionState.Connected(
                serverId = "tracked-server",
                bootId = "boot-$connectCalls",
                permissions = PermissionsView(
                    preset = "full",
                    allProjects = true,
                    caps = Capability.PRESET_FULL,
                ),
            )
        }

        override fun disconnect() {
            disconnectCalls += 1
            state.value = ConnectionState.Disconnected
            delegate.disconnect()
        }

        override fun reconnectNow() {
            reconnectCalls += 1
        }

        override suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T =
            delegate.call(method, args, deserializer)

        override suspend fun callJson(method: String, args: JsonArray): JsonElement? =
            delegate.callJson(method, args)
    }
}
