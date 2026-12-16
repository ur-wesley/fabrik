package io.w4y.fabrik.core.network.pairing

/** Outcome of starting an approval-based pairing request (`POST /v1/pair/request`). */
sealed interface ApprovalStartResult {
    /**
     * A GUI host opened an interactive request. Show [sasCode] to the user (compare with the
     * server's screen), then call [FabrikPairingClient.awaitApproval] to long-poll until decided.
     */
    data class Interactive(
        val requestId: String,
        val sasCode: String,
        val fingerprint: String,
        val wssUrl: String,
        /** True when the host also accepts a six-digit short code as a fallback. */
        val shortCodeAvailable: Boolean = false,
    ) : ApprovalStartResult

    /**
     * A headless host logged a one-time pair code to its console instead of opening an approval.
     * Show the fingerprint, then let the user enter the code via
     * [FabrikPairingClient.redeemConsoleCode].
     */
    data class ConsoleCodeLogged(
        val host: String,
        val port: Int,
        val fingerprint: String,
        val wssUrl: String,
    ) : ApprovalStartResult

    /** The host has no interactive approval and no console pairing available. */
    data class Unavailable(val reason: String = "approval_unavailable") : ApprovalStartResult
}
