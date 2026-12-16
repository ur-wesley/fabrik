package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.feature.environments.store.SavedEnvironment

/** State of the active pairing flow shown by the environments screen. */
sealed interface PairingUiState {
    /** No pairing flow is running. */
    data object Idle : PairingUiState

    /** A network step is in flight. */
    data class Connecting(val message: String) : PairingUiState

    /** A GUI host opened an interactive request and shows a six-digit SAS to compare. */
    data class AwaitingSasApproval(
        val host: String,
        val port: Int,
        val serverName: String,
        val sasCode: String,
        val pending: ApprovalStartResult.Interactive,
        /** True when the host also offers a six-digit short-code fallback. */
        val shortCodeAvailable: Boolean = false,
    ) : PairingUiState

    /** A headless host logged a one-time code to its console; the user must type it. */
    data class AwaitingConsoleCode(
        val host: String,
        val port: Int,
        val fingerprint: String,
        val serverName: String,
    ) : PairingUiState

    /** Pairing succeeded and the saved environment is active. */
    data class Paired(val environment: SavedEnvironment) : PairingUiState

    /** Pairing failed with a human-friendly title and detail. */
    data class Error(
        val title: String,
        val detail: String,
        val canRetry: Boolean,
        val retryManualAddress: Boolean = false,
    ) : PairingUiState
}
