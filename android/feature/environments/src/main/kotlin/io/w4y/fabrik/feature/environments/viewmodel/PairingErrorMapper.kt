package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.pairing.PairingException

/** Maps typed pairing failures to human-friendly titles, explanations and retry hints. */
internal fun PairingException.toPairingError(): PairingUiState.Error = when (this) {
    is PairingException.Unreachable -> PairingUiState.Error(
        title = "Can't reach the server",
        detail = "Check that Fabrik is running on that machine and that this phone can reach it " +
            "over Wi-Fi or Tailscale. Then try again.",
        canRetry = true,
    )

    is PairingException.InvalidCode -> PairingUiState.Error(
        title = "Pair code not accepted",
        detail = "The pair link or code is invalid, already used, or expired. Create a fresh one " +
            "on the Fabrik host and try again.",
        canRetry = false,
    )

    is PairingException.RateLimited -> PairingUiState.Error(
        title = "Too many attempts",
        detail = "The server is rate-limiting pairing from this address. Wait a minute, then try again.",
        canRetry = true,
    )

    is PairingException.Denied -> PairingUiState.Error(
        title = "Pairing denied",
        detail = "The request was denied on the Fabrik host. Start pairing again when you are ready " +
            "to approve it there.",
        canRetry = true,
    )

    is PairingException.Expired -> PairingUiState.Error(
        title = "Pairing request expired",
        detail = "The approval request timed out or was closed on the host. Start pairing again to " +
            "get a fresh code.",
        canRetry = true,
    )

    is PairingException.PinMismatch -> PairingUiState.Error(
        title = "Server identity changed",
        detail = "The server's certificate does not match the expected fingerprint, so the " +
            "connection was stopped. Only continue if you recently reinstalled or changed the server.",
        canRetry = false,
    )

    is PairingException.ProtocolError -> PairingUiState.Error(
        title = "Unexpected server reply",
        detail = "The server did not answer like a Fabrik remote host. Check the address and make " +
            "sure Fabrik is up to date, then try again.",
        canRetry = true,
    )
}
