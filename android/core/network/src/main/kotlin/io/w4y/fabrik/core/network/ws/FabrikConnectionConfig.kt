package io.w4y.fabrik.core.network.ws

/** Everything needed to dial one paired Fabrik environment. */
data class FabrikConnectionConfig(
    /** Local identifier of the saved environment. */
    val envId: String,
    /** Server WebSocket base URL, `wss://host:port`. */
    val wssUrl: String,
    /** Lowercase 64-character hex SHA-256 of the server's leaf certificate. */
    val fingerprint: String,
    /** Paired device bearer token. */
    val token: String,
    /** Version reported in the mobile hello frame. */
    val appVersion: String = "1.0.0",
) {
    /** Masks the bearer token so it can never leak through logs or crash reports. */
    override fun toString(): String =
        "FabrikConnectionConfig(envId=$envId, wssUrl=$wssUrl, fingerprint=$fingerprint, " +
            "token=***, appVersion=$appVersion)"
}
