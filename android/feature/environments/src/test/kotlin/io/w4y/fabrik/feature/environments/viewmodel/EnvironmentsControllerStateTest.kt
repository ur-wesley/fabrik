package io.w4y.fabrik.feature.environments.viewmodel

import app.cash.turbine.test
import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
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
class EnvironmentsControllerStateTest {
    @After
    fun tearDown() {
        cancelActiveControllerScope()
    }

    @Test
    fun tailscaleApiKeySaveAndClearRefreshDiscovery() = runTest {
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), InMemoryEnvironmentTokenVault())
        val discovery = FakeDiscoverySource()
        val controller = controller(repository = repository, discovery = discovery)

        controller.startDiscovery()
        advanceUntilIdle()
        assertEquals(1, discovery.activeCollections)
        val initialStarts = discovery.starts

        controller.saveTailscaleApiKey("  tskey-api-abc  ")
        advanceUntilIdle()
        assertTrue(repository.hasTailscaleApiKey())
        assertEquals("tskey-api-abc", repository.tailscaleApiKey())
        assertTrue(controller.state.value.hasTailscaleApiKey)
        assertEquals(initialStarts + 1, discovery.starts)
        assertEquals(1, discovery.activeCollections)

        controller.clearTailscaleApiKey()
        advanceUntilIdle()
        assertFalse(repository.hasTailscaleApiKey())
        assertFalse(controller.state.value.hasTailscaleApiKey)
        assertEquals(initialStarts + 2, discovery.starts)
        assertEquals(1, discovery.activeCollections)
    }

    @Test
    fun discoveryPublishesServersAndStopClearsThem() = runTest {
        val discovery = FakeDiscoverySource()
        val controller = controller(discovery = discovery)
        val server = discoveredServer()

        controller.state.test {
            awaitItem()
            controller.startDiscovery()
            advanceUntilIdle()
            val scanning = awaitMatching { it.isScanningLan }
            assertTrue(scanning.isScanningLan)
            assertEquals(1, discovery.activeCollections)

            discovery.servers.value = listOf(server)
            advanceUntilIdle()
            val withServer = awaitMatching { it.discovered == listOf(server) }
            assertEquals(listOf(server), withServer.discovered)

            controller.stopDiscovery()
            advanceUntilIdle()
            val stopped = awaitMatching { !it.isScanningLan && it.discovered.isEmpty() }
            assertFalse(stopped.isScanningLan)
            assertEquals(0, discovery.activeCollections)
            cancelAndIgnoreRemainingEvents()
        }
    }

    @Test
    fun dismissErrorConsumePairedAndSavedEnvironmentActions() = runTest {
        val repository = EnvironmentRepository(
            InMemoryEnvironmentStore(),
            InMemoryEnvironmentTokenVault(),
        )
        val service = FakePairingService()
        val controller = controller(repository = repository, service = service)

        controller.handlePairLinkOrQr("not a pair link")
        advanceUntilIdle()
        assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        controller.dismissPairingError()
        advanceUntilIdle()
        assertIs<PairingUiState.Idle>(controller.state.value.pairingState)

        controller.handlePairLinkOrQr(pairLink())
        advanceUntilIdle()
        val paired = assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        val envId = paired.environment.id
        controller.consumePaired()
        advanceUntilIdle()
        assertIs<PairingUiState.Idle>(controller.state.value.pairingState)

        controller.renameEnvironment(envId, "Renamed Studio")
        advanceUntilIdle()
        val renamed = controller.state.value
        assertEquals("Renamed Studio", renamed.saved.single().name)
        assertEquals(envId, renamed.activeEnvironmentId)

        controller.removeEnvironment(envId)
        advanceUntilIdle()
        val removed = controller.state.value
        assertTrue(removed.saved.isEmpty())
        assertNull(removed.activeEnvironmentId)
    }

    @Test
    fun pairDiscoveredPropagatesShortCodeAvailableToAwaitingSas() = runTest {
        val service = FakePairingService().apply {
            startApprovalResult = ApprovalStartResult.Interactive(
                requestId = "req-1",
                sasCode = "482913",
                fingerprint = fingerprint,
                wssUrl = "wss://192.168.1.20:7443",
                shortCodeAvailable = true,
            )
            approvalDeferred = CompletableDeferred()
        }
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()

        val sas = assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)
        assertTrue(sas.shortCodeAvailable)
    }

    @Test
    fun switchSasToCodeEntryCancelsPollingAndKeepsHostDetails() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(InMemoryEnvironmentStore(), vault)
        val controller = controller(repository = repository, service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()
        assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)

        controller.switchSasToCodeEntry()
        advanceUntilIdle()

        val awaiting = assertIs<PairingUiState.AwaitingConsoleCode>(controller.state.value.pairingState)
        assertEquals("192.168.1.20", awaiting.host)
        assertEquals(7443, awaiting.port)
        assertEquals(fingerprint, awaiting.fingerprint)
        assertEquals("Studio Mac", awaiting.serverName)
        assertTrue(service.awaitCancelled)
        assertTrue(repository.environments.value.isEmpty())

        service.consoleCodeResult = credentials(
            host = "192.168.1.20",
            port = 7443,
            token = "short-token",
        )
        controller.submitConsoleCode("739-418")
        advanceUntilIdle()

        val call = service.consoleCodeCalls.single()
        assertEquals("739-418", call.code)
        assertEquals("192.168.1.20", call.host)
        assertEquals(7443, call.port)
        assertEquals(fingerprint, call.knownFingerprint)
        val paired = assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        assertEquals("short-token", vault.getToken(paired.environment.id))
    }

    @Test
    fun openQrFromPairingDialogCancelsPollingAndShowsScanner() = runTest {
        val service = FakePairingService().apply { approvalDeferred = CompletableDeferred() }
        val controller = controller(service = service)

        controller.pairDiscovered(discoveredServer())
        advanceUntilIdle()
        assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)

        controller.openQrFromPairingDialog()
        advanceUntilIdle()

        val state = controller.state.value
        assertTrue(state.showQrScanner)
        assertIs<PairingUiState.Idle>(state.pairingState)
        assertTrue(service.awaitCancelled)
    }

    @Test
    fun submitConsoleCodeWithPairLinkDelegatesToPairLinkFlow() = runTest {
        val service = FakePairingService().apply {
            startApprovalResult = ApprovalStartResult.ConsoleCodeLogged(
                host = "10.0.0.5",
                port = 7443,
                fingerprint = fingerprint,
                wssUrl = "wss://10.0.0.5:7443",
            )
        }
        val controller = controller(service = service)

        controller.connectManual("10.0.0.5:7443")
        advanceUntilIdle()
        assertIs<PairingUiState.AwaitingConsoleCode>(controller.state.value.pairingState)

        controller.submitConsoleCode("  ${pairLink()}  ")
        advanceUntilIdle()

        assertIs<PairingUiState.Paired>(controller.state.value.pairingState)
        assertEquals(1, service.redeemPairLinkCalls.size)
        assertTrue(service.consoleCodeCalls.isEmpty())
    }

    @Test
    fun secureStorageFailureDuringPairingShowsErrorInsteadOfCrashing() = runTest {
        val service = FakePairingService().apply {
            redeemPairLinkError = IllegalStateException("keystore wiped")
        }
        val controller = controller(service = service)

        controller.handlePairLinkOrQr(pairLink())
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Secure storage unavailable", error.title)
        assertTrue(error.detail.contains("keystore wiped"))
        assertTrue(error.canRetry)
    }

    @Test
    fun showConnectionErrorSurfacesCredentialsMissingMessage() = runTest {
        val controller = controller()

        controller.showConnectionError(
            title = "Credentials missing",
            detail = "Saved token for this environment is unavailable. Please pair again.",
        )
        advanceUntilIdle()

        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Credentials missing", error.title)
        assertEquals(
            "Saved token for this environment is unavailable. Please pair again.",
            error.detail,
        )
        assertTrue(error.canRetry)
    }

    @Test
    fun dismissalOfConnectionErrorReturnsToIdle() = runTest {
        val controller = controller()
        controller.showConnectionError("Credentials missing", "Please pair again.")
        advanceUntilIdle()
        controller.dismissPairingError()
        advanceUntilIdle()
        assertIs<PairingUiState.Idle>(controller.state.value.pairingState)
    }
}
