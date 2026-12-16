package io.w4y.fabrik.core.network.discovery

import io.w4y.fabrik.core.protocol.DiscoveryProtocol
import io.w4y.fabrik.core.protocol.DiscoveryReply
import io.w4y.fabrik.core.protocol.HexCodec
import kotlinx.serialization.SerializationException
import java.util.Locale
import kotlin.text.CharCategory

/**
 * Validated, in-memory state of the LAN discovery scan: nonce bookkeeping, server entries and
 * conflict tracking. All access is synchronized so the probe, read and expiry loops can share it.
 */
internal class DiscoveryState(
    private val entryTtlMs: Long,
    private val nonceTtlMs: Long,
    private val maxEntries: Int = DEFAULT_MAX_ENTRIES,
) {
    private data class ValidatedReply(
        val serverId: String,
        val name: String,
        val host: String,
        val port: Int,
        val fingerprint: String,
        val appVersion: String,
        val approval: Boolean,
        val nonceKey: String,
    )

    private data class Sighting(
        val sourceHost: String,
        val host: String,
        val port: Int,
        val fingerprint: String,
        val wildcard: Boolean,
    )

    private val lock = Any()
    private val nonces = HashMap<String, Long>()
    private val entries = HashMap<String, DiscoveredServer>()
    private val sightings = HashMap<String, Sighting>()

    fun rememberNonce(nonce: ByteArray, nowMs: Long) {
        val key = HexCodec.encode(nonce)
        synchronized(lock) {
            nonces[key] = nowMs
            val iterator = nonces.entries.iterator()
            while (iterator.hasNext()) {
                if (nowMs - iterator.next().value > nonceTtlMs) iterator.remove()
            }
        }
    }

    fun ingest(raw: ByteArray, sourceHost: String, nowMs: Long, ownServerId: String?): Boolean {
        val reply = validate(raw, sourceHost, ownServerId) ?: return false
        return synchronized(lock) { acceptLocked(reply, sourceHost, nowMs) }
    }

    fun snapshot(nowMs: Long): List<DiscoveredServer> = synchronized(lock) {
        pruneLocked(nowMs)
        entries.values.sortedWith(compareBy<DiscoveredServer> { it.name }.thenBy { it.serverId })
    }

    @Suppress("ReturnCount")
    private fun validate(raw: ByteArray, sourceHost: String, ownServerId: String?): ValidatedReply? {
        val reply = decodeReply(raw) ?: return null
        if (reply.version != EXPECTED_VERSION) return null
        if (reply.serverId.isEmpty()) return null
        if (reply.port !in MIN_PORT..MAX_PORT) return null
        if (ownServerId != null && reply.serverId == ownServerId) return null
        if (!DiscoveryAddressPolicy.isAllowedSource(sourceHost)) return null
        val host = reply.host.trim()
        if (host.isNotEmpty() && !DiscoveryAddressPolicy.isIpLiteral(host)) return null
        val nonceKey = reply.nonce.trim().lowercase(Locale.ROOT)
        val nonceBytes = try {
            HexCodec.decode(nonceKey)
        } catch (_: IllegalArgumentException) {
            return null
        }
        if (nonceBytes.size != DiscoveryProtocol.NONCE_BYTES) return null
        return ValidatedReply(
            serverId = reply.serverId,
            name = reply.name,
            host = host,
            port = reply.port,
            fingerprint = reply.fingerprint,
            appVersion = reply.appVersion,
            approval = reply.approval,
            nonceKey = nonceKey,
        )
    }

    private fun decodeReply(raw: ByteArray): DiscoveryReply? = try {
        DiscoveryProtocol.decodeReply(raw)
    } catch (_: SerializationException) {
        null
    } catch (_: IllegalArgumentException) {
        null
    }

    private fun acceptLocked(reply: ValidatedReply, sourceHost: String, nowMs: Long): Boolean {
        val sentAt = nonces[reply.nonceKey]
        if (sentAt == null || nowMs - sentAt > nonceTtlMs) {
            nonces.remove(reply.nonceKey)
            return false
        }
        pruneLocked(nowMs)
        return applyLocked(reply, sourceHost, nowMs)
    }

    private fun applyLocked(reply: ValidatedReply, sourceHost: String, nowMs: Long): Boolean {
        val effectiveHost = reply.host.ifEmpty { sourceHost }
        val entry = DiscoveredServer(
            serverId = reply.serverId,
            name = displayName(reply.name, effectiveHost, reply.port),
            host = effectiveHost,
            port = reply.port,
            fingerprint = reply.fingerprint,
            appVersion = reply.appVersion,
            approval = reply.approval,
            lastSeenEpochMs = nowMs,
            conflict = false,
        )
        val sighting = Sighting(
            sourceHost = sourceHost,
            host = effectiveHost,
            port = reply.port,
            fingerprint = reply.fingerprint,
            wildcard = reply.host.isEmpty(),
        )
        val previous = entries[reply.serverId]
        val first = sightings[reply.serverId]
        if (previous == null || first == null) {
            if (entries.size >= maxEntries) return false
            entries[reply.serverId] = entry
            sightings[reply.serverId] = sighting
            return true
        }
        val updated = when {
            hasConflict(sighting, first) -> previous.copy(conflict = true)
            sighting.sourceHost == first.sourceHost -> entry.copy(conflict = previous.conflict)
            else -> previous.copy(lastSeenEpochMs = nowMs)
        }
        entries[reply.serverId] = updated
        return true
    }

    private fun hasConflict(incoming: Sighting, first: Sighting): Boolean =
        if (incoming.wildcard || first.wildcard) {
            incoming.sourceHost != first.sourceHost
        } else {
            incoming.host != first.host || incoming.port != first.port || incoming.fingerprint != first.fingerprint
        }

    private fun pruneLocked(nowMs: Long) {
        val iterator = entries.entries.iterator()
        while (iterator.hasNext()) {
            val item = iterator.next()
            if (nowMs - item.value.lastSeenEpochMs > entryTtlMs) {
                sightings.remove(item.key)
                iterator.remove()
            }
        }
    }

    private fun displayName(raw: String, host: String, port: Int): String {
        val builder = StringBuilder()
        for (character in raw) {
            if (builder.length >= MAX_NAME_LENGTH) break
            if (!character.isISOControl() && character.category != CharCategory.FORMAT) {
                builder.append(character)
            }
        }
        val trimmed = builder.toString().trim()
        return if (trimmed.isEmpty()) "$host:$port" else trimmed
    }

    private companion object {
        const val EXPECTED_VERSION = 1
        const val MIN_PORT = 1
        const val MAX_PORT = 65535
        const val MAX_NAME_LENGTH = 64
        const val DEFAULT_MAX_ENTRIES = 256
    }
}
