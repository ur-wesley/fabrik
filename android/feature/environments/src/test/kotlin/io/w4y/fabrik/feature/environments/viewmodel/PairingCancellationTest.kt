package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext

@OptIn(ExperimentalCoroutinesApi::class)
class PairingCancellationTest {
    @AfterTest
    fun cleanup() = cancelActiveControllerScope()

    @Test
    fun cancelledApprovalCannotStoreCredentialsOrReplaceNewInput() = runTest {
        val response = CompletableDeferred<PairedCredentials>()
        val service = object : PairingService by FakePairingService() {
            override suspend fun awaitApproval(
                pending: ApprovalStartResult.Interactive,
            ): PairedCredentials = withContext(NonCancellable) { response.await() }
        }
        val controller = controller(service = service)
        controller.connectManual("old-host:7420")
        runCurrent()
        assertIs<PairingUiState.AwaitingSasApproval>(controller.state.value.pairingState)
        controller.cancelPairing()
        controller.updateManualInput("new-host")
        response.complete(credentials())
        runCurrent()

        val state = controller.state.value
        assertTrue(state.saved.isEmpty())
        assertEquals("new-host", state.manualInput)
        assertIs<PairingUiState.Idle>(state.pairingState)
    }

    @Test
    fun editingBeforeProbeRunsCancelsPendingConnection() = runTest {
        val probe = FakeHostProbe()
        val controller = controller(hostProbe = probe)
        controller.connectManual("old-host")
        assertIs<PairingUiState.Connecting>(controller.state.value.pairingState)
        controller.updateManualInput("new-host")
        runCurrent()
        assertTrue(probe.calls.isEmpty())
        assertIs<PairingUiState.Idle>(controller.state.value.pairingState)
    }

    @Test
    fun manualProbeConflictCannotFallBackToUnverifiedApproval() = runTest {
        val service = FakePairingService()
        val controller = controller(service = service, hostProbe = FakeHostProbe(discoveredServer(conflict = true)))
        controller.connectManual("studio")
        runCurrent()
        val error = assertIs<PairingUiState.Error>(controller.state.value.pairingState)
        assertEquals("Server identity conflict", error.title)
        assertTrue(service.startApprovalCalls.isEmpty())
    }
}
