package io.w4y.fabrik.android.notifications

import android.Manifest
import android.annotation.SuppressLint
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.NotificationsPaused
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.FabrikHaptics
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.delay

/**
 * Frosted bottom sheet with the master notification switch, Android 13+ runtime permission
 * handling, a one-tap test alert, snooze chips and per-kind toggles.
 */
@SuppressLint("InlinedApi")
@Composable
fun NotificationsSettingsSheet(
    store: NotificationPreferencesStore,
    preferences: NotificationPreferences,
    nowMs: Long,
    notificationManager: FabrikNotificationManager,
    onDismissRequest: () -> Unit,
    onPermissionStateChanged: () -> Unit = {},
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val haptics = rememberFabrikHaptics()
    var permissionSnapshot by remember { mutableStateOf(readNotificationPermissionSnapshot(context)) }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        permissionSnapshot = readNotificationPermissionSnapshot(context)
        if (granted) store.setEnabled(true)
        onPermissionStateChanged()
    }
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                permissionSnapshot = readNotificationPermissionSnapshot(context)
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }
    val permissionAction = notificationPermissionAction(
        snapshot = permissionSnapshot,
        hasRequestedOsPermission = preferences.hasRequestedOsPermission,
    )
    val requestRuntimePermission = {
        store.setHasRequestedOsPermission(true)
        launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
    }
    val onMasterToggle: (Boolean) -> Unit = { enabled ->
        haptics.toggle()
        if (!enabled) {
            store.setEnabled(false)
        } else {
            when (permissionAction) {
                NotificationPermissionAction.REQUEST_PERMISSION -> requestRuntimePermission()
                NotificationPermissionAction.OPEN_SYSTEM_SETTINGS -> {
                    store.setEnabled(true)
                    openAppNotificationSettings(context)
                }

                NotificationPermissionAction.NONE -> store.setEnabled(true)
            }
        }
    }
    val onAllowPermission = {
        when (permissionAction) {
            NotificationPermissionAction.REQUEST_PERMISSION -> requestRuntimePermission()
            NotificationPermissionAction.OPEN_SYSTEM_SETTINGS -> openAppNotificationSettings(context)
            NotificationPermissionAction.NONE -> Unit
        }
    }
    val snoozeActions = notificationSnoozeActions(store)
    val kindActions = notificationKindActions(store, haptics)
    FabrikGlassBottomSheet(onDismissRequest = onDismissRequest) {
        NotificationsSheetContent(
            ui = NotificationSheetUi(
                preferences = preferences,
                nowMs = nowMs,
                systemReady = permissionSnapshot.systemReady,
                needsRuntimePermission = permissionSnapshot.needsRuntimePermission,
                permissionAction = permissionAction,
            ),
            permissionActions = NotificationPermissionActions(
                onMasterToggle = onMasterToggle,
                onAllowPermission = onAllowPermission,
                onOpenSettings = { openAppNotificationSettings(context) },
                onSendTestNotification = { notificationManager.postTestNotification() },
            ),
            snoozeActions = snoozeActions,
            kindActions = kindActions,
        )
    }
}

private data class NotificationSheetUi(
    val preferences: NotificationPreferences,
    val nowMs: Long,
    val systemReady: Boolean,
    val needsRuntimePermission: Boolean,
    val permissionAction: NotificationPermissionAction,
)

private class NotificationPermissionActions(
    val onMasterToggle: (Boolean) -> Unit,
    val onAllowPermission: () -> Unit,
    val onOpenSettings: () -> Unit,
    val onSendTestNotification: () -> Unit,
)

private class NotificationSnoozeActions(
    val onSnoozeFor: (Long) -> Unit,
    val onSnoozeUntilMorning: () -> Unit,
    val onResumeNow: () -> Unit,
)

private class NotificationKindActions(
    val onToggleReplyDone: (Boolean) -> Unit,
    val onToggleNeedsAttention: (Boolean) -> Unit,
    val onToggleTurnError: (Boolean) -> Unit,
)

private fun notificationSnoozeActions(
    store: NotificationPreferencesStore,
): NotificationSnoozeActions = NotificationSnoozeActions(
    onSnoozeFor = { durationMs ->
        val now = System.currentTimeMillis()
        store.snoozeFor(durationMs, now)
    },
    onSnoozeUntilMorning = {
        val now = System.currentTimeMillis()
        store.snoozeUntil(computeUntilTomorrowMorningEpochMs(now, ZoneId.systemDefault()))
    },
    onResumeNow = store::clearSnooze,
)

private fun notificationKindActions(
    store: NotificationPreferencesStore,
    haptics: FabrikHaptics,
): NotificationKindActions = NotificationKindActions(
    onToggleReplyDone = { checked ->
        haptics.toggle()
        store.setNotifyReplyDone(checked)
    },
    onToggleNeedsAttention = { checked ->
        haptics.toggle()
        store.setNotifyNeedsAttention(checked)
    },
    onToggleTurnError = { checked ->
        haptics.toggle()
        store.setNotifyTurnError(checked)
    },
)

@Composable
private fun NotificationsSheetContent(
    ui: NotificationSheetUi,
    permissionActions: NotificationPermissionActions,
    snoozeActions: NotificationSnoozeActions,
    kindActions: NotificationKindActions,
) {
    val colors = LocalFabrikColors.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .verticalScroll(rememberScrollState())
            .padding(start = 20.dp, end = 20.dp, top = 2.dp, bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(
            text = "Notifications",
            modifier = Modifier.semantics { heading() },
            style = FabrikTextStyles.Display.copy(fontSize = 30.sp, lineHeight = 38.sp),
            color = colors.textFg,
        )
        if (ui.permissionAction != NotificationPermissionAction.NONE) {
            SystemPermissionCard(
                needsRuntimePermission = ui.needsRuntimePermission,
                permissionAction = ui.permissionAction,
                onAllow = permissionActions.onAllowPermission,
                onOpenSettings = permissionActions.onOpenSettings,
            )
        }
        NotificationToggleRow(
            title = "Background notifications",
            subtitle = "Alerts when Fabrik is not open",
            checked = ui.preferences.enabled,
            onCheckedChange = permissionActions.onMasterToggle,
        )
        TestNotificationCard(
            enabled = ui.systemReady,
            onSend = permissionActions.onSendTestNotification,
        )
        SnoozeSection(
            preferences = ui.preferences,
            nowMs = ui.nowMs,
            onSnoozeFor = snoozeActions.onSnoozeFor,
            onSnoozeUntilMorning = snoozeActions.onSnoozeUntilMorning,
            onResumeNow = snoozeActions.onResumeNow,
        )
        NotifyAboutSection(
            preferences = ui.preferences,
            onToggleReplyDone = kindActions.onToggleReplyDone,
            onToggleNeedsAttention = kindActions.onToggleNeedsAttention,
            onToggleTurnError = kindActions.onToggleTurnError,
        )
    }
}

@Composable
private fun SystemPermissionCard(
    needsRuntimePermission: Boolean,
    permissionAction: NotificationPermissionAction,
    onAllow: () -> Unit,
    onOpenSettings: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val requestsRuntime = permissionAction == NotificationPermissionAction.REQUEST_PERMISSION
    val message = when {
        requestsRuntime ->
            "Allow notifications so Fabrik can alert you when a reply is ready or a prompt needs you."

        needsRuntimePermission ->
            "Notifications are blocked for Fabrik in system settings. Enable them there to get alerts."

        else -> "Notifications are turned off for Fabrik in system settings."
    }
    val actionLabel = if (requestsRuntime) "Allow notifications" else "Open system settings"
    val onAction = if (requestsRuntime) onAllow else onOpenSettings
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.warningStatus.bg,
        border = BorderStroke(1.dp, colors.warningStatus.border),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = message,
                style = FabrikTextStyles.Meta,
                color = colors.textFg,
            )
            NotificationPillChip(
                label = actionLabel,
                onClick = onAction,
                emphasized = true,
            )
        }
    }
}

@Composable
private fun TestNotificationCard(
    enabled: Boolean,
    onSend: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgSunken.copy(alpha = 0.5f),
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(text = "Test notifications", style = FabrikTextStyles.BodyStrong, color = colors.textFg)
            Text(
                text = if (enabled) {
                    "Check the sound, banner and actions with a sample alert."
                } else {
                    "Allow notifications first, then send a sample alert."
                },
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
            )
            NotificationPillChip(
                label = "Send test notification",
                onClick = onSend,
                emphasized = true,
                enabled = enabled,
            )
        }
    }
}

@Composable
private fun SettingsHeading(label: String) {
    Text(
        text = label.uppercase(),
        style = FabrikTextStyles.Eyebrow,
        color = LocalFabrikColors.current.textFg,
        modifier = Modifier.semantics { heading() },
    )
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SnoozeSection(
    preferences: NotificationPreferences,
    nowMs: Long,
    onSnoozeFor: (Long) -> Unit,
    onSnoozeUntilMorning: () -> Unit,
    onResumeNow: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        SettingsHeading("Snooze")
        val snoozedUntil = preferences.snoozedUntilEpochMs
        if (snoozedUntil != null && nowMs < snoozedUntil) {
            SnoozedBanner(snoozedUntil = snoozedUntil, onResumeNow = onResumeNow)
        }
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            NotificationPillChip(label = "30m", onClick = { onSnoozeFor(MINUTE_MS * 30L) })
            NotificationPillChip(label = "1h", onClick = { onSnoozeFor(MINUTE_MS * 60L) })
            NotificationPillChip(label = "4h", onClick = { onSnoozeFor(MINUTE_MS * 240L) })
            NotificationPillChip(label = "Until 8:00 AM", onClick = onSnoozeUntilMorning)
        }
    }
}

@Composable
private fun SnoozedBanner(
    snoozedUntil: Long,
    onResumeNow: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgSunken.copy(alpha = 0.72f),
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(
                    imageVector = Icons.Rounded.NotificationsPaused,
                    contentDescription = null,
                    tint = colors.warningStatus.fg,
                    modifier = Modifier.size(20.dp),
                )
                Text(
                    text = "Snoozed until ${formatSnoozeTime(snoozedUntil)}",
                    style = FabrikTextStyles.BodyStrong,
                    color = colors.textFg,
                )
            }
            NotificationPillChip(
                label = "Resume now",
                onClick = onResumeNow,
                emphasized = true,
            )
        }
    }
}

@Composable
private fun NotifyAboutSection(
    preferences: NotificationPreferences,
    onToggleReplyDone: (Boolean) -> Unit,
    onToggleNeedsAttention: (Boolean) -> Unit,
    onToggleTurnError: (Boolean) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        SettingsHeading("Notify me about")
        NotificationToggleRow(
            title = "Reply finished",
            subtitle = "An agent has finished replying",
            checked = preferences.notifyReplyDone,
            onCheckedChange = onToggleReplyDone,
        )
        NotificationToggleRow(
            title = "Approval or question",
            subtitle = "An agent needs your input",
            checked = preferences.notifyNeedsAttention,
            onCheckedChange = onToggleNeedsAttention,
        )
        NotificationToggleRow(
            title = "Turn errors",
            subtitle = "A turn failed to complete",
            checked = preferences.notifyTurnError,
            onCheckedChange = onToggleTurnError,
        )
    }
}

@Composable
private fun NotificationToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(FabrikRadius.Control))
            .toggleable(value = checked, role = Role.Switch, onValueChange = onCheckedChange)
            .heightIn(min = 60.dp)
            .padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(text = title, style = FabrikTextStyles.BodyStrong, color = colors.textFg)
            Text(text = subtitle, style = FabrikTextStyles.Meta, color = colors.textMuted)
        }
        Switch(
            checked = checked,
            onCheckedChange = null,
            colors = SwitchDefaults.colors(
                checkedThumbColor = colors.onAccent,
                checkedTrackColor = colors.accent,
                checkedBorderColor = colors.accentBorder,
                uncheckedThumbColor = colors.textMuted,
                uncheckedTrackColor = colors.bgSunken,
                uncheckedBorderColor = colors.textMuted,
            ),
        )
    }
}

@Composable
private fun NotificationPillChip(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    emphasized: Boolean = false,
    enabled: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(FabrikRadius.Control)
    val containerColor = when {
        !enabled -> colors.bgSunken.copy(alpha = 0.6f)
        emphasized -> colors.accentSubtle
        else -> colors.bgCard
    }
    val contentColor = when {
        !enabled -> colors.textMuted
        emphasized -> colors.accentText
        else -> colors.textFg
    }
    val borderColor = when {
        !enabled -> colors.borderLineSubtle
        emphasized -> colors.accentBorder
        else -> colors.borderLine
    }
    Surface(
        onClick = {
            haptics.tap()
            onClick()
        },
        enabled = enabled,
        modifier = modifier.sizeIn(minWidth = TouchTarget, minHeight = TouchTarget),
        shape = shape,
        color = containerColor,
        contentColor = contentColor,
        border = BorderStroke(1.dp, borderColor),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            Text(
                text = label,
                style = FabrikTextStyles.Button,
            )
        }
    }
}

/** Formats a snooze deadline as local 24-hour `HH:mm`. */
internal fun formatSnoozeTime(epochMs: Long, zoneId: ZoneId = ZoneId.systemDefault()): String =
    DateTimeFormatter.ofPattern("HH:mm").withZone(zoneId).format(Instant.ofEpochMilli(epochMs))

private const val MINUTE_MS = 60_000L

@Composable
internal fun rememberSnoozeTime(untilEpochMs: Long?): Long {
    var nowMs by remember(untilEpochMs) { mutableLongStateOf(System.currentTimeMillis()) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle, untilEpochMs) {
        if (untilEpochMs == null) return@LaunchedEffect
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            nowMs = System.currentTimeMillis()
            while (nowMs < untilEpochMs) {
                delay(untilEpochMs - nowMs)
                nowMs = System.currentTimeMillis()
            }
        }
    }
    return nowMs
}
