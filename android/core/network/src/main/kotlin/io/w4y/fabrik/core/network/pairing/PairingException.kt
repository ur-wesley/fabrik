package io.w4y.fabrik.core.network.pairing

/** Typed failures of the pairing HTTP flows. */
sealed class PairingException(message: String, cause: Throwable? = null) : Exception(message, cause) {
    /** The server could not be reached (network failure or TLS handshake failure). */
    class Unreachable(
        message: String = "server unreachable",
        cause: Throwable? = null,
    ) : PairingException(message, cause)

    /** The pair code was rejected (HTTP 403) or is malformed. */
    class InvalidCode(
        message: String = "pairing code invalid or expired",
    ) : PairingException(message)

    /** Too many attempts from this IP (HTTP 429). */
    class RateLimited(
        message: String = "too many pairing attempts; wait and try again",
    ) : PairingException(message)

    /** The user denied the approval request on the server. */
    class Denied(
        message: String = "pairing request was denied",
    ) : PairingException(message)

    /** The approval request expired or is no longer known to the server. */
    class Expired(
        message: String = "pairing request expired",
    ) : PairingException(message)

    /** The server presented a certificate other than the pinned fingerprint. */
    class PinMismatch(
        val expected: String,
        val actual: String,
    ) : PairingException(
        "server certificate does not match pinned fingerprint: " +
            "expected $expected, got ${actual.ifEmpty { "<missing>" }}",
    )

    /** The server answered with an unexpected status or an invalid body. */
    class ProtocolError(
        message: String,
        cause: Throwable? = null,
    ) : PairingException(message, cause)
}
