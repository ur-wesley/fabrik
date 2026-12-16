package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** UDP discovery protocol shared by the Fabrik server responder and the Android client. */
object DiscoveryProtocol {
    const val PORT = 7421
    const val MAGIC = "FBKD1"
    const val NONCE_BYTES = 16
    const val PACKET_LENGTH = 512

    /** Builds the 512-byte probe: magic, 16-byte nonce, then zero padding. */
    fun encodeProbe(nonce: ByteArray): ByteArray {
        require(nonce.size == NONCE_BYTES) {
            "discovery nonce must be $NONCE_BYTES bytes, got ${nonce.size}"
        }
        val probe = ByteArray(PACKET_LENGTH)
        val magic = MAGIC.toByteArray(Charsets.US_ASCII)
        magic.copyInto(probe, 0)
        nonce.copyInto(probe, magic.size)
        return probe
    }

    /** Decodes a JSON discovery reply payload. */
    fun decodeReply(bytes: ByteArray): DiscoveryReply =
        FabrikJson.decodeFromString(DiscoveryReply.serializer(), bytes.toString(Charsets.UTF_8))
}

/** JSON reply a Fabrik host sends in response to a discovery probe. */
@Serializable
data class DiscoveryReply(
    @SerialName("v") val version: Int = 1,
    @SerialName("server_id") val serverId: String = "",
    val name: String = "",
    val host: String = "",
    val port: Int = 0,
    @SerialName("fp") val fingerprint: String = "",
    @SerialName("app_version") val appVersion: String = "",
    val nonce: String = "",
    val approval: Boolean = false,
) {
    /** Alias matching the wire field name. */
    val v: Int get() = version
}
