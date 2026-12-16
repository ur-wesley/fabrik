package io.w4y.fabrik.feature.environments.viewmodel

import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.core.network.pairing.FabrikPairingClient
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.protocol.PairLink

/** Thin, testable seam over [FabrikPairingClient] used by [EnvironmentsController]. */
interface PairingService {
    /** Redeems a parsed `fabrik://pair` link. */
    suspend fun redeemPairLink(
        pairLink: PairLink,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials

    /** Redeems a one-time console code printed by a headless host. */
    suspend fun redeemConsoleCode(
        host: String,
        port: Int,
        code: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String? = null,
    ): PairedCredentials

    /** Opens an approval request or reports that the host uses a console code. */
    suspend fun startApproval(
        host: String,
        port: Int,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String? = null,
    ): ApprovalStartResult

    /** Long-polls an interactive approval request until it is decided or cancelled. */
    suspend fun awaitApproval(pending: ApprovalStartResult.Interactive): PairedCredentials
}

/** Production [PairingService] delegating directly to [FabrikPairingClient]. */
class DefaultPairingService(
    private val client: FabrikPairingClient,
) : PairingService {
    override suspend fun redeemPairLink(
        pairLink: PairLink,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials = client.redeemPairLink(pairLink, deviceName, deviceId)

    override suspend fun redeemConsoleCode(
        host: String,
        port: Int,
        code: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String?,
    ): PairedCredentials = client.redeemConsoleCode(
        host = host,
        port = port,
        code = code,
        deviceName = deviceName,
        deviceId = deviceId,
        knownFingerprint = knownFingerprint,
    )

    override suspend fun startApproval(
        host: String,
        port: Int,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String?,
    ): ApprovalStartResult = client.startApproval(
        host = host,
        port = port,
        deviceName = deviceName,
        deviceId = deviceId,
        knownFingerprint = knownFingerprint,
    )

    override suspend fun awaitApproval(pending: ApprovalStartResult.Interactive): PairedCredentials =
        client.awaitApproval(pending)
}
