package io.w4y.fabrik.core.network.tls

import java.io.IOException

/**
 * Thrown when the server's leaf certificate does not match the pinned SHA-256 fingerprint.
 *
 * Both [expected] and [actual] are lowercase 64-character hex SHA-256 digests of the DER-encoded
 * leaf certificate. [actual] is empty when the server presented no certificate at all.
 */
class TlsPinMismatchException(
    val expected: String,
    val actual: String,
) : IOException(buildMessage(expected, actual)) {
    private companion object {
        fun buildMessage(expected: String, actual: String): String {
            val shownActual = actual.ifEmpty { "<missing>" }
            return "TLS leaf pin mismatch: expected $expected, got $shownActual"
        }
    }
}
