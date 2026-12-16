package io.w4y.fabrik.core.network.pairing

import io.w4y.fabrik.core.protocol.PublicDevice

/** Everything the app needs to store after a successful pairing. */
data class PairedCredentials(
    /** WebSocket base URL, `wss://host:port`. */
    val wssUrl: String,
    val host: String,
    val port: Int,
    /** Lowercase 64-character hex SHA-256 of the server's leaf certificate. */
    val fingerprint: String,
    /** Device bearer token, shown once by the server. */
    val token: String,
    /** The paired device as the server reports it. */
    val device: PublicDevice = PublicDevice(),
    val serverId: String = "",
) {
    /** Masks the bearer token so it can never leak through logs or crash reports. */
    override fun toString(): String =
        "PairedCredentials(wssUrl=$wssUrl, host=$host, port=$port, fingerprint=$fingerprint, " +
            "token=***, device=$device, serverId=$serverId)"
}
