package io.w4y.fabrik.core.network.discovery

import io.w4y.fabrik.core.protocol.DiscoveryProtocol
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.IOException
import java.security.SecureRandom

/**
 * Probes the local network for Fabrik servers on UDP port 7421.
 *
 * Every [probeIntervalMs] the scanner sends a fresh-nonce probe to the directed broadcast address
 * of each active private IPv4 subnet ([targets]) and to each Tailscale peer or saved Tailscale
 * host ([unicastTargets]). Replies are accepted only when their nonce was sent within
 * [nonceTtlMs]; a reply claiming an already-seen `server_id` from another source or with another
 * fingerprint flags that entry as [DiscoveredServer.conflict], and servers unseen for longer than
 * [entryTtlMs] expire.
 *
 * The transport and the clock are injectable so unit tests are fully deterministic and never
 * touch real Wi-Fi. [observeServers] runs one scan session per collector; when no transport was
 * injected it opens (and closes) a fresh UDP transport for each collection.
 */
class LanDiscoveryScanner(
    private val clock: DiscoveryClock = SystemDiscoveryClock,
    private val targets: suspend () -> List<String> = { PrivateBroadcastTargets.resolve() },
    private val transport: DiscoveryTransport? = null,
    private val transportFactory: () -> DiscoveryTransport = { UdpDiscoveryTransport() },
    private val probeIntervalMs: Long = DEFAULT_PROBE_INTERVAL_MS,
    private val entryTtlMs: Long = DEFAULT_TTL_MS,
    private val nonceTtlMs: Long = DEFAULT_TTL_MS,
    private val expiryTickMs: Long = DEFAULT_EXPIRY_TICK_MS,
    private val readPollTimeoutMs: Long = DEFAULT_READ_POLL_TIMEOUT_MS,
    private val ownServerId: String? = null,
    private val nonceSource: () -> ByteArray = { secureNonce() },
    private val unicastTargets: suspend () -> List<String> = { emptyList() },
) {
    private val state = DiscoveryState(entryTtlMs = entryTtlMs, nonceTtlMs = nonceTtlMs)

    /** Current non-expired server list, sorted by name then server id. */
    fun snapshot(): List<DiscoveredServer> = state.snapshot(clock.nowEpochMs())

    /**
     * Sends one probe round with a fresh nonce to every configured target and returns the probe
     * bytes. Requires an injected [DiscoveryTransport]; [observeServers] manages its own.
     */
    suspend fun probeOnce(): ByteArray {
        val active = checkNotNull(transport) {
            "probeOnce requires a DiscoveryTransport; collect observeServers() instead"
        }
        return sendProbe(active)
    }

    /**
     * Validates and records one reply datagram from [sourceHost]. Returns true when the reply was
     * accepted (including conflict flagging), false when it was rejected.
     */
    fun ingestReply(raw: ByteArray, sourceHost: String, nowMs: Long = clock.nowEpochMs()): Boolean =
        state.ingest(raw, sourceHost, nowMs, ownServerId)

    /**
     * Cold flow that probes and listens while collected, emitting the discovered server list on
     * every change and whenever a server expires.
     */
    fun observeServers(): Flow<List<DiscoveredServer>> = flow {
        val active = transport ?: transportFactory()
        val published = MutableStateFlow(snapshot())
        try {
            coroutineScope {
                launch { probeLoop(active, published) }
                launch { readLoop(active, published) }
                launch { expiryLoop(published) }
                published.collect { emit(it) }
            }
        } finally {
            if (transport == null) active.close()
        }
    }.distinctUntilChanged()

    private suspend fun probeLoop(
        active: DiscoveryTransport,
        published: MutableStateFlow<List<DiscoveredServer>>,
    ) {
        while (currentCoroutineContext().isActive) {
            sendProbe(active)
            published.value = snapshot()
            delay(probeIntervalMs)
        }
    }

    private suspend fun sendProbe(active: DiscoveryTransport): ByteArray {
        val nonce = nonceSource()
        require(nonce.size == DiscoveryProtocol.NONCE_BYTES) {
            "discovery nonce must be ${DiscoveryProtocol.NONCE_BYTES} bytes"
        }
        state.rememberNonce(nonce, clock.nowEpochMs())
        val probe = DiscoveryProtocol.encodeProbe(nonce)
        val lanHosts = resolveTargets(targets)
        sendTargets(active, probe, lanHosts, unicast = false)
        val lanSet = lanHosts.toSet()
        val unicastHosts = resolveTargets(unicastTargets).filterNot { it in lanSet }
        sendTargets(active, probe, unicastHosts, unicast = true)
        return probe
    }

    private suspend fun resolveTargets(source: suspend () -> List<String>): List<String> = try {
        withContext(Dispatchers.IO) { source() }
    } catch (_: IOException) {
        emptyList()
    }

    private suspend fun sendTargets(
        active: DiscoveryTransport,
        probe: ByteArray,
        hosts: List<String>,
        unicast: Boolean,
    ) {
        for (host in hosts) {
            try {
                if (unicast) {
                    active.sendUnicast(probe, host, DiscoveryProtocol.PORT)
                } else {
                    active.send(probe, host, DiscoveryProtocol.PORT)
                }
            } catch (_: IOException) {
                // One broken interface or transient Wi-Fi blip must not stop the probe loop.
            }
        }
    }

    private suspend fun readLoop(
        active: DiscoveryTransport,
        published: MutableStateFlow<List<DiscoveredServer>>,
    ) {
        while (currentCoroutineContext().isActive) {
            val startedMs = clock.nowEpochMs()
            val datagram = active.receive(readPollTimeoutMs)
            if (datagram == null) {
                if (clock.nowEpochMs() - startedMs < ERROR_BACKOFF_MS) delay(ERROR_BACKOFF_MS)
            } else if (ingestReply(datagram.data, datagram.sourceHost, clock.nowEpochMs())) {
                published.value = snapshot()
            }
        }
    }

    private suspend fun expiryLoop(published: MutableStateFlow<List<DiscoveredServer>>) {
        while (currentCoroutineContext().isActive) {
            delay(expiryTickMs)
            published.value = snapshot()
        }
    }

    private companion object {
        const val DEFAULT_PROBE_INTERVAL_MS = 5_000L
        const val DEFAULT_TTL_MS = 15_000L
        const val DEFAULT_EXPIRY_TICK_MS = 1_000L
        const val DEFAULT_READ_POLL_TIMEOUT_MS = 1_000L
        const val ERROR_BACKOFF_MS = 50L

        fun secureNonce(): ByteArray =
            ByteArray(DiscoveryProtocol.NONCE_BYTES).also { SecureRandom().nextBytes(it) }
    }
}
