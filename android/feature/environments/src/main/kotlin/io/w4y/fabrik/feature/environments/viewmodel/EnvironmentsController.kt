package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import io.w4y.fabrik.core.network.discovery.HostDiscoveryProbe
import io.w4y.fabrik.core.network.discovery.HostProbe
import io.w4y.fabrik.core.network.discovery.TailscaleNetwork
import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.pairing.PairingException
import io.w4y.fabrik.core.protocol.HexCodec
import io.w4y.fabrik.core.protocol.PairLinkParseResult
import io.w4y.fabrik.core.protocol.PairLinkParser
import io.w4y.fabrik.feature.environments.discovery.EnvironmentDiscoverySource
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import java.security.GeneralSecurityException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.onCompletion
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Pure-Kotlin state holder for the environments screen: LAN / Tailscale discovery, QR / pair-link
 * pairing, interactive SAS approval, headless console-code pairing and manual host entry.
 *
 * All asynchronous work runs in [scope]; UI wrappers can simply collect [state] and forward
 * events to the methods below. Every pairing operation is cancellable via [cancelPairing].
 */
class EnvironmentsController(
    private val repository: EnvironmentRepository,
    private val pairingService: PairingService,
    private val discoverySource: EnvironmentDiscoverySource,
    private val scope: CoroutineScope,
    private val hostProbe: HostProbe = HostDiscoveryProbe(),
    private val tailscaleActive: () -> Boolean = TailscaleNetwork::isTailscaleActive,
) {
    private val _state = MutableStateFlow(
        deriveEnvironmentsState(
            EnvironmentsUiState(
                saved = repository.environments.value,
                activeEnvironmentId = repository.activeEnvironmentId.value,
                tailscaleActive = tailscaleActive(),
                hasTailscaleApiKey = repository.hasTailscaleApiKey(),
            ),
        ),
    )

    /** Current screen state. */
    val state: StateFlow<EnvironmentsUiState> = _state.asStateFlow()

    private var pairingJob: Job? = null
    private var discoveryJob: Job? = null
    private var discoveryGeneration: Long = 0

    init {
        scope.launch {
            repository.environments.collect { saved ->
                updateState { it.copy(saved = saved) }
            }
        }
        scope.launch {
            repository.activeEnvironmentId.collect { activeId ->
                updateState { it.copy(activeEnvironmentId = activeId) }
            }
        }
    }

    /** Starts listening for Fabrik servers on the local network and Tailscale network. */
    fun startDiscovery() {
        if (discoveryJob?.isActive == true) return
        val generation = ++discoveryGeneration
        updateState {
            it.copy(
                isScanningLan = true,
                tailscaleActive = tailscaleActive(),
                hasTailscaleApiKey = repository.hasTailscaleApiKey(),
            )
        }
        discoveryJob = scope.launch {
            discoverySource.observeServers()
                .catch { _ ->
                    if (generation == discoveryGeneration) {
                        updateState { it.copy(discovered = emptyList(), isScanningLan = false) }
                    }
                }
                .onCompletion {
                    if (generation == discoveryGeneration) {
                        updateState { it.copy(isScanningLan = false) }
                    }
                }
                .collect { servers ->
                    if (generation == discoveryGeneration) {
                        updateState { it.copy(discovered = servers) }
                    }
                }
        }
    }

    /** Stops LAN discovery and clears the nearby list. */
    fun stopDiscovery() {
        ++discoveryGeneration
        discoveryJob?.cancel()
        discoveryJob = null
        updateState { it.copy(isScanningLan = false, discovered = emptyList()) }
    }

    /** Closes the in-app QR scanner. */
    fun closeQrScanner() {
        updateState { it.copy(showQrScanner = false) }
    }

    /** Updates the manual address / pasted-link field. */
    fun updateManualInput(value: String) {
        if (value == state.value.manualInput) return
        if (state.value.pairingState is PairingUiState.Connecting) cancelPairing()
        dismissPairingError()
        updateState { it.copy(manualInput = value) }
    }

    /** Saves the optional Tailscale API key and refreshes discovery when it is running. */
    fun saveTailscaleApiKey(apiKey: String) {
        val trimmed = apiKey.trim()
        if (trimmed.isEmpty()) return
        repository.saveTailscaleApiKey(trimmed)
        refreshDiscovery()
    }

    /** Removes the stored Tailscale API key and refreshes discovery when it is running. */
    fun clearTailscaleApiKey() {
        repository.clearTailscaleApiKey()
        refreshDiscovery()
    }

    /**
     * Handles a scanned QR payload, a `fabrik://pair` deep link or a pasted pair link: parses it,
     * redeems it with the pairing service, then saves and selects the environment.
     */
    fun handlePairLinkOrQr(raw: String) {
        updateState { it.copy(showQrScanner = false) }
        when (val parsed = PairLinkParser.parseResult(raw.trim())) {
            is PairLinkParseResult.Failure -> {
                cancelPairingJob()
                setPairingState(
                    PairingUiState.Error(
                        title = "Invalid pair link",
                        detail = parsed.message,
                        canRetry = false,
                    ),
                )
            }

            is PairLinkParseResult.Success -> {
                val link = parsed.link
                launchPairing {
                    setPairingState(PairingUiState.Connecting("Pairing with ${link.host}…"))
                    val credentials = pairingService.redeemPairLink(
                        pairLink = link,
                        deviceName = repository.deviceName(),
                        deviceId = repository.deviceId(),
                    )
                    finishPairing(credentials, link.host)
                }
            }
        }
    }

    /** Pairs with a server found by LAN discovery after showing its SAS or console-code step. */
    fun pairDiscovered(server: DiscoveredServer) {
        if (server.conflict) {
            cancelPairingJob()
            setPairingState(identityConflict())
            return
        }
        val serverName = server.name.ifBlank { server.host }
        val knownFingerprint = server.fingerprint.ifBlank { null }
        launchPairing {
            startApprovalFlow(server.host, server.port, serverName, knownFingerprint)
        }
    }

    /**
     * Connects manually: pasted `fabrik://pair` links delegate to the pair-link flow. A bare
     * hostname or IP without `:port` first probes UDP 7421 to learn the host's actual TCP port.
     */
    fun connectManual(input: String) {
        updateState { it.copy(manualInput = input) }
        when (val parsed = ManualInputParser.parse(input)) {
            is ManualInputParseResult.PairLink -> handlePairLinkOrQr(parsed.raw)
            is ManualInputParseResult.Endpoint -> launchPairing(manualAddress = true) {
                setPairingState(PairingUiState.Connecting("Finding ${parsed.host}…"))
                val probed = if (parsed.explicitPort) null else hostProbe.probeHost(parsed.host)
                currentCoroutineContext().ensureActive()
                if (probed?.conflict == true) {
                    setPairingState(identityConflict())
                } else if (probed != null) {
                    startApprovalFlow(
                        host = parsed.host,
                        port = probed.port,
                        serverName = probed.name.ifBlank { parsed.host },
                        knownFingerprint = probed.fingerprint.ifBlank { null },
                    )
                } else {
                    startApprovalFlow(
                        host = parsed.host,
                        port = parsed.port,
                        serverName = parsed.host,
                        knownFingerprint = null,
                    )
                }
            }

            is ManualInputParseResult.Failure -> {
                cancelPairingJob()
                setPairingState(
                    PairingUiState.Error(
                        title = "Invalid server address",
                        detail = parsed.detail,
                        canRetry = true,
                    ),
                )
            }
        }
    }

    /**
     * Switches an active SAS approval prompt to the console-code entry dialog, cancelling the
     * approval poll while keeping the host, port and fingerprint of the running request.
     */
    fun switchSasToCodeEntry() {
        val awaiting = _state.value.pairingState as? PairingUiState.AwaitingSasApproval ?: return
        cancelPairingJob()
        setPairingState(
            PairingUiState.AwaitingConsoleCode(
                host = awaiting.host,
                port = awaiting.port,
                fingerprint = awaiting.pending.fingerprint,
                serverName = awaiting.serverName,
            ),
        )
    }

    /**
     * Cancels any active pairing dialog or approval poll and opens the in-app QR scanner so the
     * user can switch to scanning a fresh QR code.
     */
    fun openQrFromPairingDialog() {
        cancelPairingJob()
        updateState {
            it.copy(
                showQrScanner = true,
                pairingState = PairingUiState.Idle,
            )
        }
    }

    /** Redeems the one-time console code entered for a headless host. */
    fun submitConsoleCode(code: String) {
        val awaiting = _state.value.pairingState as? PairingUiState.AwaitingConsoleCode ?: return
        val trimmed = code.trim()
        if (trimmed.isEmpty()) {
            setPairingState(
                PairingUiState.Error(
                    title = "Pair code required",
                    detail = "Enter the 6-digit code from the remote console, an fbk-… code, " +
                        "or a fabrik://pair link.",
                    canRetry = true,
                ),
            )
            return
        }
        if (trimmed.startsWith(PAIR_LINK_PREFIX, ignoreCase = true)) {
            handlePairLinkOrQr(trimmed)
            return
        }
        launchPairing {
            setPairingState(PairingUiState.Connecting("Pairing with ${awaiting.serverName}…"))
            val credentials = pairingService.redeemConsoleCode(
                host = awaiting.host,
                port = awaiting.port,
                code = trimmed,
                deviceName = repository.deviceName(),
                deviceId = repository.deviceId(),
                knownFingerprint = awaiting.fingerprint,
            )
            finishPairing(credentials, awaiting.serverName)
        }
    }

    /** Cancels any running approval request or pairing attempt and returns to idle. */
    fun cancelPairing() {
        cancelPairingJob()
        setPairingState(PairingUiState.Idle)
    }

    /** Shows a connection or credential error on the environments screen. */
    fun showConnectionError(title: String, detail: String, canRetry: Boolean = true) {
        cancelPairingJob()
        setPairingState(PairingUiState.Error(title = title, detail = detail, canRetry = canRetry))
    }

    /** Clears a pairing error shown on the screen. */
    fun dismissPairingError() {
        if (_state.value.pairingState is PairingUiState.Error) {
            setPairingState(PairingUiState.Idle)
        }
    }

    /** Clears the transient [PairingUiState.Paired] state after the app has handled navigation. */
    fun consumePaired() {
        if (_state.value.pairingState is PairingUiState.Paired) {
            setPairingState(PairingUiState.Idle)
        }
    }

    /** Selects a saved environment as active. */
    fun selectEnvironment(envId: String) {
        cancelPairing()
        repository.select(envId)
        syncRepositoryState()
    }

    /** Renames a saved environment; blank names are ignored by the repository. */
    fun renameEnvironment(envId: String, newName: String) {
        repository.rename(envId, newName)
        syncRepositoryState()
    }

    /** Removes a saved environment and its stored token. */
    fun removeEnvironment(envId: String) {
        repository.remove(envId)
        syncRepositoryState()
    }

    private fun refreshDiscovery() {
        syncRepositoryState()
        if (discoveryJob?.isActive != true) return
        ++discoveryGeneration
        discoveryJob?.cancel()
        discoveryJob = null
        updateState { it.copy(isScanningLan = false, discovered = emptyList()) }
        startDiscovery()
    }

    private suspend fun startApprovalFlow(
        host: String,
        port: Int,
        serverName: String,
        knownFingerprint: String?,
    ) {
        setPairingState(PairingUiState.Connecting("Contacting $serverName…"))
        val result = pairingService.startApproval(
            host = host,
            port = port,
            deviceName = repository.deviceName(),
            deviceId = repository.deviceId(),
            knownFingerprint = knownFingerprint,
        )
        currentCoroutineContext().ensureActive()
        when (result) {
            is ApprovalStartResult.Interactive -> awaitInteractiveApproval(host, port, serverName, result)
            is ApprovalStartResult.ConsoleCodeLogged -> setPairingState(
                PairingUiState.AwaitingConsoleCode(
                    host = result.host,
                    port = result.port,
                    fingerprint = result.fingerprint,
                    serverName = serverName,
                ),
            )

            is ApprovalStartResult.Unavailable -> setPairingState(
                PairingUiState.Error(
                    title = "Pairing not available",
                    detail = "This Fabrik host does not offer interactive approval or console-code " +
                        "pairing. Enable remote pairing on the host, then try again.",
                    canRetry = false,
                ),
            )
        }
    }

    private suspend fun awaitInteractiveApproval(
        host: String,
        port: Int,
        serverName: String,
        pending: ApprovalStartResult.Interactive,
    ) {
        setPairingState(
            PairingUiState.AwaitingSasApproval(
                host = host,
                port = port,
                serverName = serverName,
                sasCode = pending.sasCode,
                pending = pending,
                shortCodeAvailable = pending.shortCodeAvailable,
            ),
        )
        val credentials = pairingService.awaitApproval(pending)
        finishPairing(credentials, serverName)
    }

    private suspend fun finishPairing(credentials: PairedCredentials, friendlyName: String) {
        currentCoroutineContext().ensureActive()
        val environment = repository.savePaired(credentials, friendlyName)
        repository.select(environment.id)
        updateState {
            it.copy(
                saved = repository.environments.value,
                activeEnvironmentId = repository.activeEnvironmentId.value,
                pairingState = PairingUiState.Paired(environment),
                manualInput = "",
                showQrScanner = false,
            )
        }
    }

    private fun launchPairing(manualAddress: Boolean = false, block: suspend () -> Unit) {
        cancelPairingJob()
        setPairingState(PairingUiState.Connecting("Connecting…"))
        pairingJob = scope.launch {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: PairingException) {
                currentCoroutineContext().ensureActive()
                val error = e.toPairingError()
                setPairingState(error.copy(retryManualAddress = manualAddress && error.canRetry))
            } catch (e: IllegalArgumentException) {
                currentCoroutineContext().ensureActive()
                setPairingState(
                    PairingUiState.Error(
                        title = "Invalid pairing request",
                        detail = e.message ?: "The server address or pair link could not be used.",
                        canRetry = true,
                    ),
                )
            } catch (e: IllegalStateException) {
                currentCoroutineContext().ensureActive()
                setPairingState(secureStorageError(e))
            } catch (e: GeneralSecurityException) {
                currentCoroutineContext().ensureActive()
                setPairingState(secureStorageError(e))
            }
        }
    }

    private fun identityConflict() = PairingUiState.Error(
        title = "Server identity conflict",
        detail = "Different certificates were advertised for the same server ID. " +
            "Check the host identity before pairing.",
        canRetry = false,
    )

    private fun secureStorageError(e: Exception): PairingUiState.Error = PairingUiState.Error(
        title = "Secure storage unavailable",
        detail = e.message?.takeIf { it.isNotBlank() }
            ?: "Credentials could not be stored securely on this device. Please try again.",
        canRetry = true,
    )

    private fun cancelPairingJob() {
        pairingJob?.cancel()
        pairingJob = null
    }

    private fun setPairingState(pairingState: PairingUiState) {
        updateState { it.copy(pairingState = pairingState) }
    }

    private fun syncRepositoryState() {
        updateState {
            it.copy(
                saved = repository.environments.value,
                activeEnvironmentId = repository.activeEnvironmentId.value,
                hasTailscaleApiKey = repository.hasTailscaleApiKey(),
                tailscaleActive = tailscaleActive(),
            )
        }
    }

    private fun updateState(transform: (EnvironmentsUiState) -> EnvironmentsUiState) {
        _state.update { current -> deriveEnvironmentsState(transform(current)) }
    }

    private companion object {
        const val PAIR_LINK_PREFIX = "fabrik://"
    }
}

private fun deriveEnvironmentsState(state: EnvironmentsUiState): EnvironmentsUiState {
    val savedIds = state.saved.map { it.serverId }.toSet()
    val savedFingerprints = state.saved
        .map { HexCodec.normalizeFingerprint(it.fingerprint) }
        .filter { it.isNotEmpty() }
        .toSet()
    val unpaired = state.discovered.filterNot { server ->
        server.serverId in savedIds ||
            HexCodec.normalizeFingerprint(server.fingerprint).let { it.isNotEmpty() && it in savedFingerprints }
    }
    val onlineIds = state.saved.filter { environment ->
        val fingerprint = HexCodec.normalizeFingerprint(environment.fingerprint)
        state.discovered.any { server ->
            server.serverId == environment.serverId ||
                (fingerprint.isNotEmpty() && HexCodec.normalizeFingerprint(server.fingerprint) == fingerprint)
        }
    }.map { it.id }.toSet()
    return state.copy(unpairedDiscovered = unpaired, onlineSavedIds = onlineIds)
}
