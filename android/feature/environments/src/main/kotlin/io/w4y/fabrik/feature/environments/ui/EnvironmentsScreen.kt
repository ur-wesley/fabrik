package io.w4y.fabrik.feature.environments.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.SizeTransform
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Wifi
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDropdownMenu
import io.w4y.fabrik.core.designsystem.components.FabrikPillBadge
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
            onQrCodeScanned = controller::handlePairLinkOrQr,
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
    LaunchedEffect(Unit) { callbacks.onStartDiscovery() }
    DisposableEffect(Unit) {
        onDispose { callbacks.onStopDiscovery() }
    }
    val paired = state.pairingState as? PairingUiState.Paired
    LaunchedEffect(paired?.environment?.id) {
        if (paired != null) {
            onConnected(paired.environment)
            callbacks.onConsumePaired()
        }
    }
    AnimatedContent(
        targetState = state.showQrScanner,
        transitionSpec = {
            if (targetState) {
                (slideInVertically(animationSpec = tween(220)) { height -> height } + fadeIn(tween(180))) togetherWith
                    fadeOut(tween(140))
            } else {
                val enter = slideInVertically(animationSpec = tween(220)) { height -> height / 3 } +
                    fadeIn(tween(180))
                val exit = slideOutVertically(animationSpec = tween(200)) { height -> height } +
                    fadeOut(tween(140))
                enter togetherWith exit
            }.using(SizeTransform(clip = false))
        },
        label = "environments-qr-transition",
        modifier = modifier.fillMaxSize().background(colors.bgBase),
    ) { showScanner ->
        if (showScanner) {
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
    Box(modifier = Modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = statusTop + topContentPadding,
                bottom = navBottom + 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            item(key = "header") { ScreenHeader() }
            item(key = "hero") { EasySetupCard(state, callbacks, onOpenDebugMock) }
            val pairing = state.pairingState
            if (pairing is PairingUiState.Connecting) {
                item(key = "connecting") { ConnectingCard(pairing.message) }
            }
            if (pairing is PairingUiState.Error) {
                item(key = "error") { PairingErrorCard(pairing, callbacks.onDismissPairingError) }
            }
            if (pairing is PairingUiState.Paired) {
                item(key = "paired") { PairedCard(pairing.environment) }
            }
            item(key = "nearby-header") {
                SectionHeader(
                    title = if (state.tailscaleActive) "NEARBY & TAILSCALE" else "NEARBY ON WI-FI",
                    isScanning = state.isScanningLan,
                    tailscaleConfigured = state.hasTailscaleApiKey,
                    onTailscaleScanClick = { showTailscaleDialog = true },
                )
            }
            if (state.tailscaleActive && !state.hasTailscaleApiKey) {
                item(key = "tailscale-helper") {
                    Text(
                        text = "On Tailscale? Enter a MagicDNS name (no port needed), scan QR, or tap " +
                            "Tailscale scan to auto-discover peers.",
                        style = FabrikTextStyles.Meta,
                        color = LocalFabrikColors.current.textMuted,
                    )
                }
            }
            if (state.unpairedDiscovered.isEmpty()) {
                item(key = "nearby-empty") {
                    EmptyHint(
                        if (state.isScanningLan) {
                            "Looking for Fabrik hosts on your network…"
                        } else {
                            "No Fabrik hosts found yet. Make sure this phone is on the same Wi-Fi or " +
                                "Tailscale network."
                        },
                    )
                }
            }
            items(state.unpairedDiscovered, key = { "server-${it.serverId}" }) { server ->
                DiscoveredServerCard(server = server, onPair = { callbacks.onPairDiscovered(server) })
            }
            item(key = "saved-header") { SectionHeader("SAVED ENVIRONMENTS") }
            if (state.saved.isEmpty()) {
                item(key = "saved-empty") {
                    EmptyHint("No environments yet. Scan a QR code or pair a host to get started.")
                }
            }
            items(state.saved, key = { "env-${it.id}" }) { environment ->
                SavedEnvironmentCard(
                    environment = environment,
                    isActive = environment.id == state.activeEnvironmentId,
                    isOnline = environment.id in state.onlineSavedIds,
                    callbacks = callbacks,
                    onConnected = onConnected,
                )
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
private fun ScreenHeader() {
    val colors = LocalFabrikColors.current
    Column {
        Text(text = "Environments", style = FabrikTextStyles.Heading, color = colors.textFg)
        Spacer(Modifier.height(4.dp))
        Text(
            text = "Pair with a Fabrik host to chat with agents on your computer.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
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
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = title.uppercase(),
            style = FabrikTextStyles.Label.copy(fontSize = 11.sp, letterSpacing = 0.9.sp),
            color = colors.textMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        if (isScanning) {
            FabrikConnectionDot(
                tone = StatusTone.INFO,
                pulsing = true,
                size = 8.dp,
                contentDescription = "Scanning for hosts",
            )
            Text(text = "Scanning…", style = FabrikTextStyles.Meta, color = colors.textMuted)
        }
        if (onTailscaleScanClick != null) {
            TailscaleScanPill(configured = tailscaleConfigured, onClick = onTailscaleScanClick)
        }
    }
}

@Composable
private fun TailscaleScanPill(
    configured: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(percent = 50)
    Row(
        modifier = Modifier
            .heightIn(min = 36.dp)
            .clip(shape)
            .background(colors.bgSunken)
            .border(1.dp, colors.borderLineSubtle, shape)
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
            maxLines = 1,
        )
    }
}

@Composable
private fun EmptyHint(text: String) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(colors.bgSunken)
            .border(1.dp, colors.borderLineSubtle, shape)
            .padding(horizontal = 12.dp, vertical = 12.dp),
    ) {
        Text(text = text, style = FabrikTextStyles.Body, color = colors.textMuted)
    }
}

@Composable
private fun ConnectingCard(message: String) {
    val colors = LocalFabrikColors.current
    FabrikCard {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            FabrikConnectionDot(
                tone = StatusTone.INFO,
                pulsing = true,
                size = 10.dp,
                contentDescription = "Connecting",
            )
            Text(
                text = message,
                style = FabrikTextStyles.Body,
                color = colors.textFg,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun PairingErrorCard(
    error: PairingUiState.Error,
    onDismiss: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikCard {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                text = error.title,
                style = FabrikTextStyles.Title,
                color = colors.dangerStatus.fg,
            )
            Text(text = error.detail, style = FabrikTextStyles.Body, color = colors.textFg)
            Spacer(Modifier.height(2.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
            ) {
                EnvironmentActionButton(
                    text = if (error.canRetry) "Dismiss and retry" else "Dismiss",
                    onClick = onDismiss,
                    primary = false,
                )
            }
        }
    }
}

@Composable
private fun PairedCard(environment: SavedEnvironment) {
    val colors = LocalFabrikColors.current
    FabrikCard {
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
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

@Composable
private fun DiscoveredServerCard(
    server: DiscoveredServer,
    onPair: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikCard {
        Row(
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
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = "${server.host}:${server.port}",
                    style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (server.conflict) {
                    Spacer(Modifier.height(4.dp))
                    FabrikPillBadge(
                        text = "Identity conflict — pairing blocked",
                        tone = StatusTone.DANGER,
                    )
                }
            }
            EnvironmentActionButton(
                text = if (server.conflict) "Blocked" else "Pair",
                onClick = onPair,
                enabled = !server.conflict,
            )
        }
    }
}

@Composable
private fun SavedEnvironmentCard(
    environment: SavedEnvironment,
    isActive: Boolean,
    isOnline: Boolean,
    callbacks: EnvironmentsCallbacks,
    onConnected: (SavedEnvironment) -> Unit,
) {
    val colors = LocalFabrikColors.current
    var showRename by remember { mutableStateOf(false) }
    var showRemove by remember { mutableStateOf(false) }
    FabrikCard(
        onClick = {
            callbacks.onSelectEnvironment(environment.id)
            onConnected(environment)
        },
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Text(
                        text = environment.name.ifBlank { environment.host },
                        style = FabrikTextStyles.Title,
                        color = colors.textFg,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (isOnline) {
                        FabrikPillBadge(text = "Online", tone = StatusTone.SUCCESS, showDot = true)
                    }
                    if (isActive) {
                        FabrikPillBadge(text = "Active", tone = StatusTone.SUCCESS, showDot = true)
                    }
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${environment.host}:${environment.port}",
                    style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Icon(
                imageVector = Icons.Rounded.ChevronRight,
                contentDescription = null,
                tint = colors.textPlaceholder,
                modifier = Modifier.size(18.dp),
            )
            SavedEnvironmentMenu(
                environment = environment,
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
    onRename: () -> Unit,
    onRemove: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    var showMenu by remember { mutableStateOf(false) }
    Box {
        IconButton(onClick = { showMenu = true }, modifier = Modifier.size(48.dp)) {
            Icon(
                imageVector = Icons.Rounded.MoreVert,
                contentDescription = "Environment actions for ${environment.name}",
                tint = colors.textMuted,
            )
        }
        FabrikGlassDropdownMenu(
            expanded = showMenu,
            onDismissRequest = { showMenu = false },
        ) {
            DropdownMenuItem(
                text = { Text("Rename", style = FabrikTextStyles.Body) },
                onClick = {
                    showMenu = false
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
                    showMenu = false
                    onRemove()
                },
            )
        }
    }
}
