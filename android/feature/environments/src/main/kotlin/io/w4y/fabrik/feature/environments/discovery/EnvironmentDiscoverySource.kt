package io.w4y.fabrik.feature.environments.discovery

import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import kotlinx.coroutines.flow.Flow

/** Streams Fabrik servers found on the local network. */
interface EnvironmentDiscoverySource {
    /** Cold flow of currently discovered servers; collection starts and stops the scan. */
    fun observeServers(): Flow<List<DiscoveredServer>>
}
