package io.w4y.fabrik.feature.environments.store

import kotlinx.serialization.Serializable

/**
 * Metadata for one paired Fabrik environment.
 *
 * This model is persisted as plain JSON, so it must never carry the device bearer token.
 * Tokens live only in [EnvironmentTokenVault] and are encrypted with the Android Keystore.
 */
@Serializable
data class SavedEnvironment(
    val id: String,
    val serverId: String,
    val name: String,
    val wssUrl: String,
    val host: String,
    val port: Int,
    val fingerprint: String,
    val deviceId: String,
    val deviceName: String,
    val addedAtEpochMs: Long,
    val lastConnectedEpochMs: Long? = null,
)
