package io.w4y.fabrik.core.network.discovery

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.IOException
import java.net.InetAddress
import java.util.concurrent.TimeUnit

/**
 * Optional Tailscale API peer discovery.
 *
 * Android apps are sandboxed from the `tailscale` CLI, so an account API key (read-only
 * `tskey-api-…`) can list tailnet devices instead. The API key is only sent in the
 * `Authorization` header and is never logged, included in errors or stored by this class.
 */
class TailscalePeerClient internal constructor(
    private val baseUrl: String,
    private val client: OkHttpClient,
    private val nowMs: () -> Long,
    private val ownIpv4sProvider: () -> Set<InetAddress>,
) {
    constructor() : this(
        baseUrl = DEFAULT_BASE_URL,
        client = defaultClient(),
        nowMs = { System.currentTimeMillis() },
        ownIpv4sProvider = { TailscaleNetwork.localTailscaleIpv4s() },
    )

    private val cacheLock = Any()
    private var cache: CacheEntry? = null

    /**
     * Fetches tailnet devices and returns their online-looking Tailscale IPv4 addresses.
     *
     * Results are cached per API key for [CACHE_TTL_MS]. HTTP errors, malformed JSON and
     * network failures return an empty list instead of throwing.
     */
    suspend fun fetchOnlinePeerIpv4s(apiKey: String): List<InetAddress> = withContext(Dispatchers.IO) {
        val trimmed = apiKey.trim()
        if (trimmed.isEmpty()) return@withContext emptyList()
        cachedPeers(trimmed)?.let { return@withContext it }
        val peers = requestPeers(trimmed) ?: return@withContext emptyList()
        synchronized(cacheLock) {
            cache = CacheEntry(apiKey = trimmed, atMs = nowMs(), peers = peers)
        }
        peers
    }

    private fun cachedPeers(apiKey: String): List<InetAddress>? {
        val entry = synchronized(cacheLock) { cache } ?: return null
        if (entry.apiKey != apiKey) return null
        val age = nowMs() - entry.atMs
        return entry.peers.takeIf { age in 0 until CACHE_TTL_MS }
    }

    private fun requestPeers(apiKey: String): List<InetAddress>? {
        val url = "${baseUrl.trimEnd('/')}/api/v2/tailnet/-/devices"
        val request = Request.Builder()
            .url(url)
            .header("Authorization", "Bearer $apiKey")
            .header("Accept", "application/json")
            .get()
            .build()
        return try {
            client.newCall(request).execute().use { response ->
                if (!response.isSuccessful) return null
                val body = response.body?.string() ?: return null
                parseDevices(body)
            }
        } catch (_: IOException) {
            null
        }
    }

    private fun parseDevices(body: String): List<InetAddress>? {
        val root = try {
            Json.parseToJsonElement(body)
        } catch (_: SerializationException) {
            return null
        } catch (_: IllegalArgumentException) {
            return null
        }
        val devices = (root as? JsonObject)?.get("devices") as? JsonArray ?: return emptyList()
        val own = ownIpv4sProvider()
        val result = LinkedHashSet<InetAddress>()
        for (element in devices) {
            val address = deviceTailscaleIpv4(element)
            if (address != null && address !in own) result.add(address)
        }
        return result.take(MAX_PEERS)
    }

    private fun deviceTailscaleIpv4(element: JsonElement): InetAddress? {
        val addresses = (element as? JsonObject)?.get("addresses") as? JsonArray ?: return null
        return firstTailscaleIpv4(addresses)
    }

    private fun firstTailscaleIpv4(addresses: JsonArray): InetAddress? {
        for (element in addresses) {
            val text = (element as? JsonPrimitive)?.contentOrNull
            val parsed = text?.let { TailscaleNetwork.parseTailscaleIpv4(it) }
            if (parsed != null) return parsed
        }
        return null
    }

    private data class CacheEntry(
        val apiKey: String,
        val atMs: Long,
        val peers: List<InetAddress>,
    )

    private companion object {
        const val DEFAULT_BASE_URL = "https://api.tailscale.com"
        const val CACHE_TTL_MS = 30_000L
        const val MAX_PEERS = 100
        const val CONNECT_TIMEOUT_SECONDS = 5L
        const val READ_TIMEOUT_SECONDS = 8L
        const val CALL_TIMEOUT_SECONDS = 10L

        fun defaultClient(): OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(CONNECT_TIMEOUT_SECONDS, TimeUnit.SECONDS)
            .readTimeout(READ_TIMEOUT_SECONDS, TimeUnit.SECONDS)
            .callTimeout(CALL_TIMEOUT_SECONDS, TimeUnit.SECONDS)
            .build()
    }
}
