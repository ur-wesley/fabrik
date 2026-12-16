package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import io.w4y.fabrik.feature.environments.store.SavedEnvironment

/** Everything the environments screen renders. */
data class EnvironmentsUiState(
    val saved: List<SavedEnvironment> = emptyList(),
    val activeEnvironmentId: String? = null,
    val discovered: List<DiscoveredServer> = emptyList(),
    /** Discovered servers that are not already saved (matched by server id or fingerprint). */
    val unpairedDiscovered: List<DiscoveredServer> = emptyList(),
    /** Saved environment ids currently seen in [discovered]. */
    val onlineSavedIds: Set<String> = emptySet(),
    val isScanningLan: Boolean = false,
    /** True when a local interface has a Tailscale CGNAT address. */
    val tailscaleActive: Boolean = false,
    val hasTailscaleApiKey: Boolean = false,
    val pairingState: PairingUiState = PairingUiState.Idle,
    val showQrScanner: Boolean = false,
    val manualInput: String = "",
)
