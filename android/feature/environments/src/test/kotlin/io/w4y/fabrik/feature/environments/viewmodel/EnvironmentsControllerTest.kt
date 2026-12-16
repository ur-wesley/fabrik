package io.w4y.fabrik.feature.environments.viewmodel

import app.cash.turbine.test
import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.pairing.PairingException
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentStore
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentTokenVault
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.After
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class EnvironmentsControllerTest {
    @After
    fun tearDown() {
        cancelActiveControllerScope()
    }

    @Test
    fun pairLinkSuccessSavesSelectsAndEmitsPaired() = runTest {
        val store = InMemoryEnvironmentStore(deviceId = "phone-1", deviceName = "Pixel Test")
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(store, vault)
        val service = FakePairingService()
        val controller = controller(repository = repository, service = service)

        controller.state.test {
            val initial = awaitItem()
            assertIs<PairingUiState.Idle>(initial.pairingState)

            controller.handlePairLinkOrQr(pairLink())
            advanceUntilIdle()
            val paired = awaitMatching { it.pairingState is PairingUiState.Paired }
            val environment = (paired.pairingState as PairingUiState.Paired).environment

            assertEquals("srv-1", environment.serverId)
            assertEquals("100.64.0.10", environment.host)
            assertEquals(7420, environment.port)
            assertEquals("tok-secret", vault.getToken(environment.id))
            assertEquals(environment.id, repository.activeEnvironmentId.value)
            assertEquals(listOf(environment), repository.environments.value)
            assertEquals(listOf(environment), paired.saved)
            assertEquals(environment.id, paired.activeEnvironmentId)
            val call = service.redeemPairLinkCalls.single()
            assertEquals("Pixel Test", call.deviceName)
            assertEquals("phone-1", call.deviceId)
            assertEquals(7420, call.pairLink.port)
            cancelAndIgnoreRemainingEvents()
        }
    }

    @Test
    fun malformedPairLinkShowsFriendlyErrorWithoutCallingService() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service)

        controller.handlePairLinkOrQr("fabrik://pair?u=bad&fp=zz&c=wrong")
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Invalid pair link", error.title)
        assertTrue(error.detail.isNotBlank())
        assertFalse(error.canRetry)
        assertTrue(service.redeemPairLinkCalls.isEmpty())
    }

    @Test
    fun pairDiscoveredShowsSasThenPairsWhenApproved() = runTest {
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), vault)
        val service = FakePairingService()
        val deferred = CompletableDeferred<PairedCredentials>()
        service.approvalDeferred = deferred
        val controller = controller(repository = repository, service = service)

        controller.state.test {
            awaitItem()
            controller.pairDiscovered(discoveredServer())
            advanceUntilIdle()
            val awaiting = awaitMatching { it.pairingState is PairingUiState.AwaitingSasApproval }
            val sas = assertIs<PairingUiState.AwaitingSasApproval>(awaiting.pairingState)
            assertEquals("482913", sas.sasCode)
            assertEquals("Studio Mac", sas.serverName)
            assertEquals("192.168.1.20", sas.host)
            assertEquals(7443, sas.port)
            assertEquals("req-1", sas.pending.requestId)
            assertFalse(sas.shortCodeAvailable)

            val startCall = service.startApprovalCalls.single()
            assertEquals("192.168.1.20", startCall.host)
            assertEquals(7443, startCall.port)
            assertEquals(fingerprint, startCall.knownFingerprint)
            assertEquals("test-device-id", startCall.deviceId)
            assertEquals("Test Android", startCall.deviceName)

            deferred.complete(credentials(host = "192.168.1.20", port = 7443))
            advanceUntilIdle()
            val paired = awaitMatching { it.pairingState is PairingUiState.Paired }
            val environment = (paired.pairingState as PairingUiState.Paired).environment
            assertEquals("Studio Mac", environment.name)
            assertEquals("192.168.1.20", environment.host)
            assertEquals(7443, environment.port)
            assertEquals(environment.id, repository.activeEnvironmentId.value)
            assertEquals("tok-secret", vault.getToken(environment.id))
            cancelAndIgnoreRemainingEvents()
        }
    }

    @Test
    fun pairDiscoveredDeniedShowsDeniedError() = runTest {
        val service = FakePairingService().apply { approvalError = PairingException.Denied() }
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Pairing denied", error.title)
        assertTrue(error.detail.isNotBlank())
        assertTrue(error.canRetry)
    }

    @Test
    fun pairDiscoveredExpiredShowsExpiredError() = runTest {
        val service = FakePairingService().apply { approvalError = PairingException.Expired() }
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Pairing request expired", error.title)
        assertTrue(error.canRetry)
    }

    @Test
    fun cancelPairingCancelsAwaitApprovalAndReturnsToIdle() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val repository = EnvironmentRepository(
            InMemoryEnvironmentStore(),
            InMemoryEnvironmentTokenVault(),
        )
        val controller = controller(repository = repository, service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()
        assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)

        controller.cancelPairing()
        advanceUntilIdle()

        assertIs<PairingUiState.Idle>(controller.state.value.pairingState)
        assertTrue(service.awaitCancelled)
        assertTrue(repository.environments.value.isEmpty())
    }

    @Test
    fun conflictedDiscoveredServerIsRefusedWithSecurityMessage() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer(conflict = true))
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Server identity conflict", error.title)
        assertTrue(error.detail.contains("certificate"))
        assertFalse(error.canRetry)
        assertTrue(service.startApprovalCalls.isEmpty())
    }

    @Test
    fun headlessConsoleCodeFlowPairsWithKnownFingerprint() = runTest {
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), vault)
        val service = FakePairingService().apply {
            startApprovalResult = ApprovalStartResult.ConsoleCodeLogged(
                host = "10.0.0.5",
                port = 7443,
                fingerprint = fingerprint,
                wssUrl = "wss://10.0.0.5:7443",
            )
            consoleCodeResult = credentials(
                host = "10.0.0.5",
                port = 7443,
                token = "console-token",
            )
        }
        val controller = controller(repository = repository, service = service)

        controller.connectManual("10.0.0.5:7443")
        advanceUntilIdle()
        val awaiting = assertIs<PairingUiState.AwaitingConsoleCode>(controller.state.value.pairingState)
        assertEquals("10.0.0.5", awaiting.host)
        assertEquals(7443, awaiting.port)
        assertEquals(fingerprint, awaiting.fingerprint)
        assertEquals("10.0.0.5", awaiting.serverName)

        controller.submitConsoleCode("  fbk-console-code  ")
        advanceUntilIdle()

        val paired = assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        val environment = paired.environment
        assertEquals("console-token", vault.getToken(environment.id))
        assertEquals(environment.id, repository.activeEnvironmentId.value)
        val call = service.consoleCodeCalls.single()
        assertEquals("10.0.0.5", call.host)
        assertEquals(7443, call.port)
        assertEquals("fbk-console-code", call.code)
        assertEquals(fingerprint, call.knownFingerprint)
    }

    @Test
    fun manualInputVariantsCallStartApprovalWithParsedEndpoint() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val controller = controller(service = service)

        controller.connectManual("100.64.0.1:7420")
        advanceUntilIdle()
        controller.cancelPairing()
        advanceUntilIdle()

        controller.connectManual("wss://100.64.0.2:7443")
        advanceUntilIdle()
        controller.cancelPairing()
        advanceUntilIdle()

        controller.connectManual("https://tailnet-box:8443")
        advanceUntilIdle()
        controller.cancelPairing()
        advanceUntilIdle()

        controller.connectManual("100.64.0.3")
        advanceUntilIdle()
        controller.cancelPairing()
        advanceUntilIdle()

        val calls = service.startApprovalCalls
        assertEquals(4, calls.size)
        assertEquals("100.64.0.1", calls[0].host)
        assertEquals(7420, calls[0].port)
        assertNull(calls[0].knownFingerprint)
        assertEquals("100.64.0.2", calls[1].host)
        assertEquals(7443, calls[1].port)
        assertEquals("tailnet-box", calls[2].host)
        assertEquals(8443, calls[2].port)
        assertEquals("100.64.0.3", calls[3].host)
        assertEquals(7420, calls[3].port)
    }

    @Test
    fun manualPairLinkDelegatesToPairLinkFlow() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service)

        controller.connectManual(pairLink())
        advanceUntilIdle()

        assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        assertEquals(1, service.redeemPairLinkCalls.size)
        assertTrue(service.startApprovalCalls.isEmpty())
    }

    @Test
    fun invalidManualInputShowsErrorWithoutNetworkCall() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service)

        controller.connectManual("ws://100.64.0.1:7420")
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Invalid server address", error.title)
        assertTrue(error.canRetry)
        assertTrue(service.startApprovalCalls.isEmpty())
        assertTrue(service.redeemPairLinkCalls.isEmpty())
    }

    @Test
    fun unavailableApprovalShowsClearError() = runTest {
        val service = FakePairingService().apply {
            startApprovalResult = ApprovalStartResult.Unavailable("no_approval")
        }
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Pairing not available", error.title)
        assertFalse(error.canRetry)
    }

    @Test
    fun mapsEveryPairingExceptionToFriendlyError() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service)
        val cases = listOf(
            ErrorCase(PairingException.Unreachable(), "Can't reach the server", true),
            ErrorCase(PairingException.InvalidCode(), "Pair code not accepted", false),
            ErrorCase(PairingException.RateLimited(), "Too many attempts", true),
            ErrorCase(PairingException.Denied(), "Pairing denied", true),
            ErrorCase(PairingException.Expired(), "Pairing request expired", true),
            ErrorCase(PairingException.PinMismatch("aa", "bb"), "Server identity changed", false),
            ErrorCase(PairingException.ProtocolError("bad reply"), "Unexpected server reply", true),
        )

        for (case in cases) {
            service.redeemPairLinkError = case.exception
            controller.handlePairLinkOrQr(pairLink())
            advanceUntilIdle()
            val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
            assertEquals(case.title, error.title)
            assertTrue(error.detail.isNotBlank())
            assertEquals(case.canRetry, error.canRetry)
        }
    }

    @Test
    fun alreadyPairedServersAreHiddenFromNearbyAndMarkedOnline() = runTest {
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), InMemoryEnvironmentTokenVault())
        val discovery = FakeDiscoverySource()
        val controller = controller(repository = repository, discovery = discovery)

        controller.handlePairLinkOrQr(pairLink())
        advanceUntilIdle()
        val paired = assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        val environment = paired.environment
        controller.consumePaired()
        controller.startDiscovery()
        advanceUntilIdle()

        val sameServerId = discoveredServer(serverId = environment.serverId, host = "192.168.1.20")
        val sameFingerprint = discoveredServer(
            serverId = "srv-other",
            host = "192.168.1.21",
            fingerprint = fingerprint.uppercase(),
        )
        val unpaired = discoveredServer(
            serverId = "srv-new",
            host = "192.168.1.30",
            fingerprint = "cd".repeat(32),
        )
        discovery.servers.value = listOf(sameServerId, sameFingerprint, unpaired)
        advanceUntilIdle()

        val state = controller.state.value
        assertEquals(listOf(unpaired), state.unpairedDiscovered)
        assertEquals(setOf(environment.id), state.onlineSavedIds)
        assertEquals(3, state.discovered.size)
    }

    @Test
    fun bareHostnameProbesHostAndConnectsToDiscoveredRandomPort() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val randomFingerprint = "cd".repeat(32)
        val probe = FakeHostProbe(
            discoveredServer(
                serverId = "srv-probed",
                name = "Workstation",
                host = "100.64.1.2",
                port = 54_321,
                fingerprint = randomFingerprint,
            ),
        )
        val controller = controller(service = service, hostProbe = probe)

        controller.connectManual("my-pc")
        advanceUntilIdle()

        assertEquals(listOf("my-pc"), probe.calls)
        val call = service.startApprovalCalls.single()
        assertEquals("my-pc", call.host)
        assertEquals(54_321, call.port)
        assertEquals(randomFingerprint, call.knownFingerprint)
        val sas = assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)
        assertEquals("Workstation", sas.serverName)
        assertEquals(54_321, sas.port)
    }

    @Test
    fun bareIpWithoutPortProbesHostBeforeConnecting() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val probe = FakeHostProbe(discoveredServer(port = 51_234, fingerprint = "ef".repeat(32)))
        val controller = controller(service = service, hostProbe = probe)

        controller.connectManual("100.64.1.2")
        advanceUntilIdle()

        assertEquals(listOf("100.64.1.2"), probe.calls)
        val call = service.startApprovalCalls.single()
        assertEquals(51_234, call.port)
        assertEquals("ef".repeat(32), call.knownFingerprint)
    }

    @Test
    fun bareHostFallsBackTo7420WhenProbeReturnsNull() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val probe = FakeHostProbe(null)
        val controller = controller(service = service, hostProbe = probe)

        controller.connectManual("my-pc")
        advanceUntilIdle()

        assertEquals(listOf("my-pc"), probe.calls)
        val call = service.startApprovalCalls.single()
        assertEquals("my-pc", call.host)
        assertEquals(7420, call.port)
        assertNull(call.knownFingerprint)
    }

    @Test
    fun explicitPortSkipsHostProbe() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val probe = FakeHostProbe(null)
        val controller = controller(service = service, hostProbe = probe)

        controller.connectManual("my-pc:9001")
        advanceUntilIdle()

        assertTrue(probe.calls.isEmpty())
        assertEquals(9001, service.startApprovalCalls.single().port)
    }

    private data class ErrorCase(
        val exception: PairingException,
        val title: String,
        val canRetry: Boolean,
    )
}
