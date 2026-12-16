package io.w4y.fabrik.core.network.discovery

/**
 * One Fabrik server that answered a UDP discovery probe on the local network.
 *
 * [name], [fingerprint] and [appVersion] come from the reply and are for display only; pairing
 * still binds through the SAS or the code proof.
 *
 * [conflict] is set when a reply claiming the same [serverId] came from another source or with a
 * different fingerprint. The first sighting keeps the entry and pairing must be refused for it.
 */
data class DiscoveredServer(
    val serverId: String,
    val name: String,
    val host: String,
    val port: Int,
    val fingerprint: String,
    val appVersion: String,
    val approval: Boolean,
    val lastSeenEpochMs: Long,
    val conflict: Boolean = false,
)
