package io.w4y.fabrik.feature.environments.viewmodel

import app.cash.turbine.ReceiveTurbine
import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import io.w4y.fabrik.core.network.discovery.HostProbe
import io.w4y.fabrik.core.network.pairing.ApprovalStartResult
import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.pairing.PairingException
import io.w4y.fabrik.core.protocol.PairLink
import io.w4y.fabrik.core.protocol.PairLinkParser
import io.w4y.fabrik.core.protocol.PublicDevice
import io.w4y.fabrik.feature.environments.discovery.EnvironmentDiscoverySource
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentStore
import io.w4y.fabrik.feature.environments.store.InMemoryEnvironmentTokenVault
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope

internal val testFingerprint: String = "ab".repeat(32)
internal val fingerprint: String = testFingerprint
internal val pairCode: String = "fbk-" + "a".repeat(26)
internal const val PAIR_LINK_URL: String = "wss://100.64.0.10:7420"

internal var activeControllerScope: CoroutineScope? = null

internal fun cancelActiveControllerScope() {
    activeControllerScope?.cancel()
    activeControllerScope = null
}

internal fun pairLink(wssUrl: String = PAIR_LINK_URL): String =
    PairLinkParser.format(wssUrl, fingerprint, pairCode)

internal fun credentials(
    serverId: String = "srv-1",
    token: String = "tok-secret",
    host: String = "100.64.0.10",
    port: Int = 7420,
    fingerprint: String = testFingerprint,
    deviceId: String = "device-1",
    deviceName: String = "Pixel 9",
): PairedCredentials = PairedCredentials(
    wssUrl = "wss://$host:$port",
    host = host,
    port = port,
    fingerprint = fingerprint,
    token = token,
    device = PublicDevice(id = deviceId, name = deviceName),
    serverId = serverId,
)

internal fun discoveredServer(
    serverId: String = "srv-lan",
    name: String = "Studio Mac",
    host: String = "192.168.1.20",
    port: Int = 7443,
    conflict: Boolean = false,
    fingerprint: String = testFingerprint,
): DiscoveredServer = DiscoveredServer(
    serverId = serverId,
    name = name,
    host = host,
    port = port,
    fingerprint = fingerprint,
    appVersion = "0.4.0",
    approval = true,
    lastSeenEpochMs = 1_000L,
    conflict = conflict,
)

internal suspend fun ReceiveTurbine<EnvironmentsUiState>.awaitMatching(
    predicate: (EnvironmentsUiState) -> Boolean,
): EnvironmentsUiState {
    while (true) {
        val item = awaitItem()
        if (predicate(item)) return item
    }
}

internal fun TestScope.controller(
    repository: EnvironmentRepository = EnvironmentRepository(
        InMemoryEnvironmentStore(),
        InMemoryEnvironmentTokenVault(),
    ),
    service: PairingService = FakePairingService(),
    discovery: EnvironmentDiscoverySource = FakeDiscoverySource(),
    hostProbe: HostProbe = FakeHostProbe(),
    tailscaleActive: () -> Boolean = { false },
): EnvironmentsController {
    val scope = CoroutineScope(SupervisorJob() + StandardTestDispatcher(testScheduler))
    activeControllerScope = scope
    return EnvironmentsController(
        repository = repository,
        pairingService = service,
        discoverySource = discovery,
        scope = scope,
        hostProbe = hostProbe,
        tailscaleActive = tailscaleActive,
    )
}

internal data class PairLinkCall(
    val pairLink: PairLink,
    val deviceName: String,
    val deviceId: String,
)

internal data class ConsoleCodeCall(
    val host: String,
    val port: Int,
    val code: String,
    val deviceName: String,
    val deviceId: String,
    val knownFingerprint: String?,
)

internal data class StartApprovalCall(
    val host: String,
    val port: Int,
    val deviceName: String,
    val deviceId: String,
    val knownFingerprint: String?,
)

internal class FakePairingService : PairingService {
    val redeemPairLinkCalls = mutableListOf<PairLinkCall>()
    val consoleCodeCalls = mutableListOf<ConsoleCodeCall>()
    val startApprovalCalls = mutableListOf<StartApprovalCall>()
    var awaitCancelled = false

    var redeemPairLinkError: Throwable? = null
    var redeemPairLinkResult: PairedCredentials = PairedCredentials(
        wssUrl = "wss://100.64.0.10:7420",
        host = "100.64.0.10",
        port = 7420,
        fingerprint = "ab".repeat(32),
        token = "tok-secret",
        device = PublicDevice(id = "device-1", name = "Pixel 9"),
        serverId = "srv-1",
    )
    var consoleCodeError: PairingException? = null
    var consoleCodeResult: PairedCredentials = redeemPairLinkResult
    var startApprovalError: PairingException? = null
    var startApprovalResult: ApprovalStartResult = ApprovalStartResult.Interactive(
        requestId = "req-1",
        sasCode = "482913",
        fingerprint = "ab".repeat(32),
        wssUrl = "wss://192.168.1.20:7443",
    )
    var approvalDeferred: CompletableDeferred<PairedCredentials>? = null
    var approvalResult: PairedCredentials = redeemPairLinkResult
    var approvalError: PairingException? = null

    override suspend fun redeemPairLink(
        pairLink: PairLink,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials {
        redeemPairLinkCalls += PairLinkCall(pairLink, deviceName, deviceId)
        redeemPairLinkError?.let { throw it }
        return redeemPairLinkResult.copy(
            wssUrl = pairLink.wssUrl,
            host = pairLink.host,
            port = pairLink.port,
            fingerprint = pairLink.fingerprint,
        )
    }

    override suspend fun redeemConsoleCode(
        host: String,
        port: Int,
        code: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String?,
    ): PairedCredentials {
        consoleCodeCalls += ConsoleCodeCall(host, port, code, deviceName, deviceId, knownFingerprint)
        consoleCodeError?.let { throw it }
        return consoleCodeResult
    }

    override suspend fun startApproval(
        host: String,
        port: Int,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String?,
    ): ApprovalStartResult {
        startApprovalCalls += StartApprovalCall(host, port, deviceName, deviceId, knownFingerprint)
        startApprovalError?.let { throw it }
        return startApprovalResult
    }

    override suspend fun awaitApproval(
        pending: ApprovalStartResult.Interactive,
    ): PairedCredentials {
        approvalError?.let { throw it }
        val deferred = approvalDeferred
        return if (deferred == null) {
            approvalResult
        } else {
            try {
                deferred.await()
            } catch (e: CancellationException) {
                awaitCancelled = true
                throw e
            }
        }
    }
}

internal class FakeHostProbe(
    private val result: DiscoveredServer? = null,
) : HostProbe {
    val calls = mutableListOf<String>()

    override suspend fun probeHost(host: String, timeoutMs: Long): DiscoveredServer? {
        calls += host
        return result
    }
}

internal class FakeDiscoverySource : EnvironmentDiscoverySource {
    val servers = MutableStateFlow<List<DiscoveredServer>>(emptyList())
    var activeCollections = 0
    var starts = 0

    override fun observeServers(): Flow<List<DiscoveredServer>> = flow {
        starts++
        activeCollections++
        try {
            servers.collect { emit(it) }
        } finally {
            activeCollections--
        }
    }
}
