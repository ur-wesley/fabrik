package io.w4y.fabrik.feature.environments.store

import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.ws.FabrikConnectionConfig
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.Locale
import java.util.UUID

/**
 * Owns saved environment metadata and keeps bearer tokens isolated in [EnvironmentTokenVault].
 *
 * Re-pairing the same server (same `serverId`) updates the existing entry in place and replaces
 * its vault token, so a phone never accumulates duplicate entries for one host.
 */
class EnvironmentRepository(
    private val store: EnvironmentStore,
    private val tokenVault: EnvironmentTokenVault,
    private val nowMs: () -> Long = { System.currentTimeMillis() },
) {
    private val _environments = MutableStateFlow(store.getAll())
    private val _activeEnvironmentId = MutableStateFlow(validActiveId(store.getActiveId()))

    /** All saved environments, metadata only. */
    val environments: StateFlow<List<SavedEnvironment>> = _environments.asStateFlow()

    /** The id of the selected environment, or null when none is selected. */
    val activeEnvironmentId: StateFlow<String?> = _activeEnvironmentId.asStateFlow()

    /** Stable client device id sent in pairing requests. */
    fun deviceId(): String = store.getOrCreateDeviceId()

    /** Friendly device name sent in pairing requests. */
    fun deviceName(): String = store.getDeviceName()

    /**
     * Saves a successful pairing. When an environment with the same `serverId` already exists its
     * id and custom name are kept while URL, fingerprint and token are updated cleanly.
     */
    fun savePaired(creds: PairedCredentials, friendlyName: String): SavedEnvironment {
        val current = _environments.value
        val existing = current.firstOrNull { it.serverId == creds.serverId }
        val normalizedFingerprint = creds.fingerprint.trim().lowercase(Locale.ROOT)
        val deviceId = creds.device.id.ifBlank { store.getOrCreateDeviceId() }
        val deviceName = creds.device.name.ifBlank { store.getDeviceName() }
        val env = if (existing != null) {
            existing.copy(
                wssUrl = creds.wssUrl,
                host = creds.host,
                port = creds.port,
                fingerprint = normalizedFingerprint,
                deviceId = deviceId,
                deviceName = deviceName,
            )
        } else {
            SavedEnvironment(
                id = UUID.randomUUID().toString(),
                serverId = creds.serverId,
                name = friendlyName.trim().ifBlank { creds.host },
                wssUrl = creds.wssUrl,
                host = creds.host,
                port = creds.port,
                fingerprint = normalizedFingerprint,
                deviceId = deviceId,
                deviceName = deviceName,
                addedAtEpochMs = nowMs(),
                lastConnectedEpochMs = null,
            )
        }
        tokenVault.saveToken(env.id, creds.token)
        val updated = if (existing != null) {
            current.map { if (it.id == env.id) env else it }
        } else {
            current + env
        }
        store.saveAll(updated)
        _environments.value = updated
        return env
    }

    /** Selects an existing environment as active; null clears the selection. */
    fun select(envId: String?) {
        if (envId != null && _environments.value.none { it.id == envId }) return
        postActiveId(envId)
    }

    /** Renames an existing environment; blank names are ignored. */
    fun rename(envId: String, newName: String) {
        val trimmed = newName.trim()
        val current = _environments.value
        if (trimmed.isEmpty() || current.none { it.id == envId }) return
        val updated = current.map { if (it.id == envId) it.copy(name = trimmed) else it }
        store.saveAll(updated)
        _environments.value = updated
    }

    /** Removes an environment and deletes its vault token. */
    fun remove(envId: String) {
        val current = _environments.value
        val updated = current.filterNot { it.id == envId }
        if (updated.size == current.size) return
        tokenVault.deleteToken(envId)
        store.saveAll(updated)
        _environments.value = updated
        if (_activeEnvironmentId.value == envId) {
            postActiveId(null)
        }
    }

    /** Saves the optional read-only Tailscale API key in the encrypted vault. */
    fun saveTailscaleApiKey(apiKey: String) {
        val trimmed = apiKey.trim()
        if (trimmed.isEmpty()) return
        tokenVault.saveToken(TAILSCALE_API_KEY_ID, trimmed)
    }

    /** Returns the decrypted Tailscale API key, or null when none is configured. */
    fun tailscaleApiKey(): String? =
        tokenVault.getToken(TAILSCALE_API_KEY_ID)?.trim()?.takeIf { it.isNotEmpty() }

    /** Reports whether a Tailscale API key is configured. */
    fun hasTailscaleApiKey(): Boolean = tailscaleApiKey() != null

    /** Deletes the saved Tailscale API key from the encrypted vault. */
    fun clearTailscaleApiKey() {
        tokenVault.deleteToken(TAILSCALE_API_KEY_ID)
    }

    /** Builds the connection config for [envId], or null when the environment or token is missing. */
    fun loadConnectionConfig(envId: String, appVersion: String): FabrikConnectionConfig? {
        val env = _environments.value.firstOrNull { it.id == envId } ?: return null
        val token = tokenVault.getToken(env.id)?.takeIf { it.isNotBlank() } ?: return null
        return FabrikConnectionConfig(
            envId = env.id,
            wssUrl = env.wssUrl,
            fingerprint = env.fingerprint,
            token = token,
            appVersion = appVersion,
        )
    }

    private fun validActiveId(id: String?): String? =
        id?.takeIf { candidate -> _environments.value.any { it.id == candidate } }

    private fun postActiveId(envId: String?) {
        if (_activeEnvironmentId.value == envId) return
        store.setActiveId(envId)
        _activeEnvironmentId.value = envId
    }

    private companion object {
        const val TAILSCALE_API_KEY_ID = "__tailscale_api_key__"
    }
}
