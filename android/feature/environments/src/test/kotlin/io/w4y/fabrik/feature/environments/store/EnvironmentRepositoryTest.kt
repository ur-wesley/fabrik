package io.w4y.fabrik.feature.environments.store

import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.PublicDevice
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class EnvironmentRepositoryTest {
    private fun credentials(
        serverId: String = "srv-1",
        token: String = "tok-secret-1",
        host: String = "100.64.0.1",
        port: Int = 7420,
        fingerprint: String = "AB".repeat(32),
        deviceId: String = "device-1",
        deviceName: String = "Pixel 9",
    ): PairedCredentials = PairedCredentials(
        wssUrl = "wss://$host:$port",
        host = host,
        port = port,
        fingerprint = fingerprint,
        token = token,
        device = PublicDevice(id = deviceId, name = deviceName),
        serverId = serverId,
    )

    @Test
    fun savePairedStoresMetadataAndTokenSeparately() {
        val store = InMemoryEnvironmentStore(deviceId = "client-uuid", deviceName = "Test Phone")
        val vault = InMemoryEnvironmentTokenVault()
        val now = 1_700_000_000_000L
        val repository = EnvironmentRepository(store, vault, nowMs = { now })

        val saved = repository.savePaired(credentials(), "Studio PC")

        assertEquals("srv-1", saved.serverId)
        assertEquals("Studio PC", saved.name)
        assertEquals("wss://100.64.0.1:7420", saved.wssUrl)
        assertEquals("100.64.0.1", saved.host)
        assertEquals(7420, saved.port)
        assertEquals("ab".repeat(32), saved.fingerprint)
        assertEquals("device-1", saved.deviceId)
        assertEquals("Pixel 9", saved.deviceName)
        assertEquals(now, saved.addedAtEpochMs)
        assertNull(saved.lastConnectedEpochMs)
        assertEquals(listOf(saved), repository.environments.value)
        assertEquals(listOf(saved), store.getAll())
        assertEquals("tok-secret-1", vault.getToken(saved.id))

        val metadataJson = FabrikJson.encodeToString(SavedEnvironment.serializer(), saved)
        assertFalse(metadataJson.contains("tok-secret-1"))
        assertFalse(metadataJson.contains("token"))
        assertTrue(saved.id.isNotBlank())
    }

    @Test
    fun savePairedFallsBackToStoreIdentityAndHostName() {
        val store = InMemoryEnvironmentStore(deviceId = "client-uuid", deviceName = "Test Phone")
        val repository = EnvironmentRepository(store, InMemoryEnvironmentTokenVault())
        val creds = credentials(deviceId = "", deviceName = "", host = "192.168.1.7").copy(
            device = PublicDevice(),
        )

        val saved = repository.savePaired(creds, "   ")

        assertEquals("client-uuid", saved.deviceId)
        assertEquals("Test Phone", saved.deviceName)
        assertEquals("192.168.1.7", saved.name)
    }

    @Test
    fun savePairedDeduplicatesByServerIdAndReplacesToken() {
        val store = InMemoryEnvironmentStore()
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(store, vault, nowMs = { 100L })
        val first = repository.savePaired(credentials(token = "tok-old"), "Studio PC")
        repository.rename(first.id, "My Studio")

        val second = repository.savePaired(
            credentials(
                serverId = "srv-1",
                token = "tok-new",
                host = "100.64.0.2",
                port = 7443,
                fingerprint = "CD".repeat(32),
                deviceId = "device-2",
                deviceName = "Pixel 10",
            ),
            "Ignored Name",
        )

        assertEquals(first.id, second.id)
        assertEquals("My Studio", second.name)
        assertEquals("wss://100.64.0.2:7443", second.wssUrl)
        assertEquals("100.64.0.2", second.host)
        assertEquals(7443, second.port)
        assertEquals("cd".repeat(32), second.fingerprint)
        assertEquals("device-2", second.deviceId)
        assertEquals("Pixel 10", second.deviceName)
        assertEquals(100L, second.addedAtEpochMs)
        assertEquals(1, repository.environments.value.size)
        assertEquals(1, store.getAll().size)
        assertEquals("tok-new", vault.getToken(first.id))
    }

    @Test
    fun selectRenameAndRemoveUpdateFlowsAndStorage() {
        val store = InMemoryEnvironmentStore()
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(store, vault)
        val saved = repository.savePaired(credentials(), "Studio PC")

        repository.select(saved.id)
        assertEquals(saved.id, repository.activeEnvironmentId.value)
        assertEquals(saved.id, store.getActiveId())

        repository.select("missing-id")
        assertEquals(saved.id, repository.activeEnvironmentId.value)

        repository.rename(saved.id, "  Renamed  ")
        assertEquals("Renamed", repository.environments.value.single().name)
        assertEquals("Renamed", store.getAll().single().name)

        repository.rename(saved.id, "   ")
        assertEquals("Renamed", repository.environments.value.single().name)

        repository.remove(saved.id)
        assertTrue(repository.environments.value.isEmpty())
        assertTrue(store.getAll().isEmpty())
        assertNull(repository.activeEnvironmentId.value)
        assertNull(store.getActiveId())
        assertNull(vault.getToken(saved.id))
    }

    @Test
    fun loadConnectionConfigCombinesMetadataWithVaultToken() {
        val store = InMemoryEnvironmentStore()
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(store, vault)
        val saved = repository.savePaired(credentials(token = "tok-abc"), "Studio PC")

        val config = repository.loadConnectionConfig(saved.id, "0.1.0")
        assertNotNull(config)
        assertEquals(saved.id, config.envId)
        assertEquals(saved.wssUrl, config.wssUrl)
        assertEquals(saved.fingerprint, config.fingerprint)
        assertEquals("tok-abc", config.token)
        assertEquals("0.1.0", config.appVersion)

        vault.deleteToken(saved.id)
        assertNull(repository.loadConnectionConfig(saved.id, "0.1.0"))
        assertNull(repository.loadConnectionConfig("missing-id", "0.1.0"))
    }

    @Test
    fun tailscaleApiKeyIsStoredInVaultAndCleared() {
        val store = InMemoryEnvironmentStore()
        val vault = InMemoryEnvironmentTokenVault()
        val repository = EnvironmentRepository(store, vault)

        assertFalse(repository.hasTailscaleApiKey())
        assertNull(repository.tailscaleApiKey())

        repository.saveTailscaleApiKey("  tskey-api-secret  ")
        assertTrue(repository.hasTailscaleApiKey())
        assertEquals("tskey-api-secret", repository.tailscaleApiKey())
        assertEquals("tskey-api-secret", vault.getToken("__tailscale_api_key__"))
        assertTrue(store.getAll().isEmpty())

        repository.clearTailscaleApiKey()
        assertFalse(repository.hasTailscaleApiKey())
        assertNull(repository.tailscaleApiKey())
        assertNull(vault.getToken("__tailscale_api_key__"))
    }

    @Test
    fun staleStoredActiveIdIsIgnoredOnStartup() {
        val saved = SavedEnvironment(
            id = "env-1",
            serverId = "srv-1",
            name = "Studio",
            wssUrl = "wss://100.64.0.1:7420",
            host = "100.64.0.1",
            port = 7420,
            fingerprint = "ab".repeat(32),
            deviceId = "device-1",
            deviceName = "Pixel",
            addedAtEpochMs = 10L,
        )
        val store = InMemoryEnvironmentStore(initial = listOf(saved), activeId = "stale-id")
        val repository = EnvironmentRepository(store, InMemoryEnvironmentTokenVault())

        assertNull(repository.activeEnvironmentId.value)
        assertEquals(listOf(saved), repository.environments.value)
    }
}
