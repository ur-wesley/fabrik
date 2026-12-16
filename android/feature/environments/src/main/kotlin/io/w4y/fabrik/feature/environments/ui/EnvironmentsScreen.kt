package io.w4y.fabrik.feature.environments.ui

import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.compose.foundation.background
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.DesktopWindows
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Wifi
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikWeave
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDropdownMenu
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.discovery.DiscoveredServer
import io.w4y.fabrik.feature.environments.store.SavedEnvironment
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsController
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsUiState
import io.w4y.fabrik.feature.environments.viewmodel.PairingUiState

/** Callbacks emitted by [EnvironmentsScreen]; wire directly to [EnvironmentsController]. */
data class EnvironmentsCallbacks(
    val onOpenQrScanner: () -> Unit = {},
    val onCloseQrScanner: () -> Unit = {},
    val onQrCodeScanned: (String) -> Unit = {},
    val onManualInputChange: (String) -> Unit = {},
    val onConnectManual: () -> Unit = {},
    val onPairDiscovered: (DiscoveredServer) -> Unit = {},
    val onSelectEnvironment: (String) -> Unit = {},
    val onRenameEnvironment: (String, String) -> Unit = { _, _ -> },
    val onRemoveEnvironment: (String) -> Unit = {},
    val onSubmitConsoleCode: (String) -> Unit = {},
    val onEnterCode: () -> Unit = {},
    val onScanQr: () -> Unit = {},
    val onCancelPairing: () -> Unit = {},
    val onDismissPairingError: () -> Unit = {},
    val onConsumePaired: () -> Unit = {},
    val onStartDiscovery: () -> Unit = {},
    val onStopDiscovery: () -> Unit = {},
    val onSaveTailscaleApiKey: (String) -> Unit = {},
    val onClearTailscaleApiKey: () -> Unit = {},
) {
    companion object {
        /** Builds a callback bundle backed by [controller]. */
        fun from(controller: EnvironmentsController): EnvironmentsCallbacks = EnvironmentsCallbacks(
            onOpenQrScanner = controller::openQrFromPairingDialog,
            onCloseQrScanner = controller::closeQrScanner,
            onQrCodeScanned = { raw ->
                if (controller.state.value.showQrScanner) controller.handlePairLinkOrQr(raw)
            },
            onManualInputChange = controller::updateManualInput,
            onConnectManual = { controller.connectManual(controller.state.value.manualInput) },
            onPairDiscovered = controller::pairDiscovered,
            onSelectEnvironment = controller::selectEnvironment,
            onRenameEnvironment = controller::renameEnvironment,
            onRemoveEnvironment = controller::removeEnvironment,
            onSubmitConsoleCode = controller::submitConsoleCode,
            onEnterCode = controller::switchSasToCodeEntry,
            onScanQr = controller::openQrFromPairingDialog,
            onCancelPairing = controller::cancelPairing,
            onDismissPairingError = controller::dismissPairingError,
            onConsumePaired = controller::consumePaired,
            onStartDiscovery = controller::startDiscovery,
            onStopDiscovery = controller::stopDiscovery,
            onSaveTailscaleApiKey = controller::saveTailscaleApiKey,
            onClearTailscaleApiKey = controller::clearTailscaleApiKey,
        )
    }
}

/**
 * Main environments screen: easy QR/manual setup, nearby LAN hosts, saved environments and the
 * pairing dialogs. Call [onConnected] after a pairing or environment selection succeeds.
 */
@Composable
fun EnvironmentsScreen(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
    onConnected: (SavedEnvironment) -> Unit,
    onOpenDebugMock: (() -> Unit)? = null,
    modifier: Modifier = Modifier,
    topContentPadding: Dp = 16.dp,
) {
    val colors = LocalFabrikColors.current
    LifecycleStartEffect(callbacks.onStartDiscovery, callbacks.onStopDiscovery) {
        callbacks.onStartDiscovery()
        onStopOrDispose { callbacks.onStopDiscovery() }
    }
    val paired = state.pairingState as? PairingUiState.Paired
    LaunchedEffect(paired?.environment?.id) {
        if (paired != null) {
            onConnected(paired.environment)
            callbacks.onConsumePaired()
        }
    }
    Box(modifier = modifier.fillMaxSize().background(colors.bgBase)) {
        if (state.showQrScanner) {
            QrScannerScreen(
                onScanned = callbacks.onQrCodeScanned,
                onClose = callbacks.onCloseQrScanner,
                modifier = Modifier.fillMaxSize(),
            )
        } else {
            Box(modifier = Modifier.fillMaxSize()) {
                EnvironmentsList(
                    state = state,
                    callbacks = callbacks,
                    onConnected = onConnected,
                    onOpenDebugMock = onOpenDebugMock,
                    topContentPadding = topContentPadding,
                )
                PairingDialogs(state = state, callbacks = callbacks)
            }
        }
    }
}

@Composable
private fun EnvironmentsList(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
    onConnected: (SavedEnvironment) -> Unit,
    onOpenDebugMock: (() -> Unit)?,
    topContentPadding: Dp,
) {
    val statusTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val navBottom = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    var showTailscaleDialog by remember { mutableStateOf(false) }
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        LazyColumn(
            modifier = Modifier.widthIn(max = 680.dp).fillMaxSize().imePadding(),
            contentPadding = PaddingValues(
                top = statusTop + topContentPadding,
                bottom = navBottom + 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            item(key = "header") { ScreenHeader(state.saved.isEmpty()) }
            if (state.saved.isNotEmpty()) {
                item(key = "saved-header") { SectionHeader("Saved hosts") }
            }
            val saved = state.saved.sortedByDescending { it.id == state.activeEnvironmentId }
            items(saved, key = { "env-${it.id}" }) { environment ->
                SavedEnvironmentRow(
                    environment = environment,
                    isActive = environment.id == state.activeEnvironmentId,
                    isOnline = environment.id in state.onlineSavedIds,
                    callbacks = callbacks,
                    onConnected = onConnected,
                )
            }
            item(key = "hero") { PairingActions(state, callbacks, onOpenDebugMock) }
            val pairing = state.pairingState
            if (pairing is PairingUiState.Paired) {
                item(key = "paired") { PairedStatus(pairing.environment) }
            }
            item(key = "nearby-header") {
                SectionHeader(
                    title = if (state.tailscaleActive) "Nearby & Tailscale" else "Nearby on Wi-Fi",
                    isScanning = state.isScanningLan,
                    tailscaleConfigured = state.hasTailscaleApiKey,
                    onTailscaleScanClick = { showTailscaleDialog = true },
                )
            }
            if (state.tailscaleActive && !state.hasTailscaleApiKey) {
                item(key = "tailscale-helper") {
                    Text(
                        text = "Use a MagicDNS name without a port, or scan your tailnet.",
                        modifier = Modifier.padding(horizontal = 24.dp),
                        style = FabrikTextStyles.Meta,
                        color = LocalFabrikColors.current.textMuted,
                    )
                }
            }
            if (state.unpairedDiscovered.isEmpty()) {
                item(key = "nearby-empty") {
                    EmptyHint("Open Fabrik on a computer on this Wi-Fi network or your tailnet.")
                    if (!state.isScanningLan) {
                        EnvironmentActionButton(
                            "Scan again", callbacks.onStartDiscovery, primary = false,
                            modifier = Modifier.padding(start = 24.dp, top = 12.dp),
                        )
                    }
                }
            }
            items(state.unpairedDiscovered, key = { "server-${it.serverId}" }) { server ->
                DiscoveredServerRow(server = server, onPair = { callbacks.onPairDiscovered(server) })
            }
        }
        if (showTailscaleDialog) {
            TailscaleScanDialog(
                hasKey = state.hasTailscaleApiKey,
                onDismiss = { showTailscaleDialog = false },
                onSave = { key ->
                    callbacks.onSaveTailscaleApiKey(key)
                    showTailscaleDialog = false
                },
                onRemove = {
                    callbacks.onClearTailscaleApiKey()
                    showTailscaleDialog = false
                },
            )
        }
    }
}

@Composable
private fun PairingDialogs(
    state: EnvironmentsUiState,
    callbacks: EnvironmentsCallbacks,
) {
    when (val pairing = state.pairingState) {
        is PairingUiState.Connecting -> EnvironmentDialog("Connecting", callbacks.onCancelPairing) {
            LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
            Text(
                pairing.message,
                color = LocalFabrikColors.current.textFg,
                modifier = Modifier.padding(vertical = 16.dp).semantics { liveRegion = LiveRegionMode.Polite },
            )
            EnvironmentActionButton("Cancel", callbacks.onCancelPairing, primary = false)
        }
        is PairingUiState.Error -> EnvironmentDialog(pairing.title, callbacks.onDismissPairingError) {
            Text(
                pairing.detail,
                color = LocalFabrikColors.current.textFg,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
            Spacer(Modifier.height(16.dp))
            DialogButtonRow {
                EnvironmentActionButton("Dismiss", callbacks.onDismissPairingError, primary = false)
                if (pairing.retryManualAddress) {
                    EnvironmentActionButton("Try again", callbacks.onConnectManual)
                } else {
                    EnvironmentActionButton("Scan new QR", callbacks.onOpenQrScanner)
                }
            }
        }
        is PairingUiState.AwaitingSasApproval -> SasApprovalDialog(
            state = pairing,
            onCancel = callbacks.onCancelPairing,
            onEnterCode = callbacks.onEnterCode,
            onScanQr = callbacks.onScanQr,
        )

        is PairingUiState.AwaitingConsoleCode -> ConsoleCodeDialog(
            state = pairing,
            onSubmit = callbacks.onSubmitConsoleCode,
            onCancel = callbacks.onCancelPairing,
            onScanQr = callbacks.onScanQr,
        )

        else -> Unit
    }
}

@Composable
private fun ScreenHeader(firstPair: Boolean) {
    val colors = LocalFabrikColors.current
    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
        FabrikWeave(Modifier.fillMaxWidth().height(196.dp))
        Column(Modifier.padding(horizontal = 24.dp, vertical = 20.dp)) {
            Text("ENVIRONMENTS", style = FabrikTextStyles.Eyebrow, color = colors.accentText)
            Spacer(Modifier.height(14.dp))
            Text(
                text = if (firstPair) "Pair your\ncomputer" else "Your hosts",
                style = FabrikTextStyles.Display,
                color = colors.textFg,
                modifier = Modifier.semantics { heading() },
            )
        }
    }
}

@Composable
private fun SectionHeader(
    title: String,
    isScanning: Boolean = false,
    tailscaleConfigured: Boolean = false,
    onTailscaleScanClick: (() -> Unit)? = null,
) {
    val colors = LocalFabrikColors.current
    FlowRow(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = title.uppercase(),
            style = FabrikTextStyles.Eyebrow,
            color = colors.textFg,
            modifier = Modifier.semantics { heading() },
        )
        if (isScanning) {
            Text(
                text = "Scanning…",
                style = FabrikTextStyles.Meta,
                color = colors.accentText,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
        if (onTailscaleScanClick != null) {
            TailscaleScanAction(configured = tailscaleConfigured, onClick = onTailscaleScanClick)
        }
    }
}

@Composable
private fun TailscaleScanAction(
    configured: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(percent = 50)
    Row(
        modifier = Modifier
            .heightIn(min = 48.dp)
            .clip(shape)
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .padding(horizontal = 10.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        FabrikConnectionDot(
            tone = if (configured) StatusTone.SUCCESS else StatusTone.NEUTRAL,
            size = 7.dp,
            contentDescription = if (configured) {
                "Tailscale scan configured"
            } else {
                "Tailscale scan not configured"
            },
        )
        Text(
            text = "Tailscale scan",
            style = FabrikTextStyles.Meta,
            color = colors.textMuted,
        )
    }
}

@Composable
private fun EmptyHint(text: String) {
    val colors = LocalFabrikColors.current
    Text(
        text = text,
        modifier = Modifier.padding(horizontal = 24.dp),
        style = FabrikTextStyles.Body,
        color = colors.textMuted,
    )
}

@Composable
private fun PairedStatus(environment: SavedEnvironment) {
    val colors = LocalFabrikColors.current
    Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp)) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.CheckCircle,
                contentDescription = null,
                tint = colors.successStatus.fg,
                modifier = Modifier.size(20.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "Paired with ${environment.name}",
                    style = FabrikTextStyles.Title,
                    color = colors.textFg,
                )
                Text(
                    text = "Opening ${environment.host}:${environment.port}…",
                    style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                    color = colors.textMuted,
                )
            }
        }
    }
}

@Composable
private fun DiscoveredServerRow(
    server: DiscoveredServer,
    onPair: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.Wifi,
            contentDescription = null,
            tint = if (server.conflict) colors.dangerStatus.fg else colors.textMuted,
            modifier = Modifier.size(20.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = server.name.ifBlank { server.host },
                style = FabrikTextStyles.Title,
                color = colors.textFg,
            )
            Text(
                text = "${server.host}:${server.port}",
                style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                color = colors.textMuted,
            )
            if (server.conflict) {
                Spacer(Modifier.height(4.dp))
                Text("Identity conflict. Pairing blocked.", color = colors.dangerStatus.fg)
            }
        }
        if (!server.conflict) EnvironmentActionButton("Pair", onPair, primary = false)
    }
}

@Composable
private fun SavedEnvironmentRow(
    environment: SavedEnvironment,
    isActive: Boolean,
    isOnline: Boolean,
    callbacks: EnvironmentsCallbacks,
    onConnected: (SavedEnvironment) -> Unit,
) {
    val colors = LocalFabrikColors.current
    var showRename by remember { mutableStateOf(false) }
    var showRemove by remember { mutableStateOf(false) }
    var showMenu by remember { mutableStateOf(false) }
    Column(Modifier.padding(horizontal = 12.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth()
                .clip(RoundedCornerShape(FabrikRadius.Control))
                .combinedClickable(
                    role = Role.Button,
                    onLongClickLabel = "Environment actions",
                    onLongClick = { showMenu = true },
                    onClick = {
                        callbacks.onSelectEnvironment(environment.id)
                        onConnected(environment)
                    },
                )
                .padding(start = 12.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.DesktopWindows,
                contentDescription = null,
                tint = if (isActive) colors.accentText else colors.textMuted,
                modifier = Modifier.size(26.dp),
            )
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = environment.name.ifBlank { environment.host },
                    style = FabrikTextStyles.Title,
                    color = colors.textFg,
                )
                if (isActive || isOnline) {
                    Text(
                        text = listOfNotNull(
                            "Active".takeIf { isActive },
                            "Online".takeIf { isOnline },
                        ).joinToString("  ·  "),
                        color = if (isOnline) colors.successStatus.fg else colors.accentText,
                        style = FabrikTextStyles.Meta,
                    )
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${environment.host}:${environment.port}",
                    style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                    color = colors.textMuted,
                )
            }
            SavedEnvironmentMenu(
                environment = environment,
                showMenu = showMenu,
                onShowMenu = { showMenu = it },
                onRename = { showRename = true },
                onRemove = { showRemove = true },
            )
        }
    }
    if (showRename) {
        RenameEnvironmentDialog(
            initialName = environment.name,
            onDismiss = { showRename = false },
            onConfirm = { newName ->
                callbacks.onRenameEnvironment(environment.id, newName)
                showRename = false
            },
        )
    }
    if (showRemove) {
        RemoveEnvironmentDialog(
            environmentName = environment.name.ifBlank { environment.host },
            onDismiss = { showRemove = false },
            onConfirm = {
                callbacks.onRemoveEnvironment(environment.id)
                showRemove = false
            },
        )
    }
}

@Composable
private fun SavedEnvironmentMenu(
    environment: SavedEnvironment,
    showMenu: Boolean,
    onShowMenu: (Boolean) -> Unit,
    onRename: () -> Unit,
    onRemove: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Box {
        IconButton(onClick = { onShowMenu(true) }, modifier = Modifier.size(48.dp)) {
            Icon(
                imageVector = Icons.Rounded.MoreVert,
                contentDescription = "Environment actions for ${environment.name.ifBlank { environment.host }}",
                tint = colors.textMuted,
            )
        }
        FabrikGlassDropdownMenu(
            expanded = showMenu,
            onDismissRequest = { onShowMenu(false) },
        ) {
            DropdownMenuItem(
                text = { Text("Rename", style = FabrikTextStyles.Body) },
                onClick = {
                    onShowMenu(false)
                    onRename()
                },
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "Remove",
                        style = FabrikTextStyles.Body,
                        color = colors.dangerStatus.fg,
                    )
                },
                onClick = {
                    onShowMenu(false)
                    onRemove()
                },
            )
        }
    }
}
