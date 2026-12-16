package io.w4y.fabrik.core.designsystem.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Notifications
import androidx.compose.material.icons.rounded.NotificationsOff
import androidx.compose.material.icons.rounded.NotificationsPaused
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.FabrikDesignTokens.TouchTarget
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Presentation state of the notification bell shown in Fabrik headers. */
enum class FabrikNotificationStatus {
    ACTIVE,
    SNOOZED,
    OFF,
}

/** Compact bell button tinted to communicate whether alerts are active, snoozed or off. */
@Composable
fun FabrikNotificationBellButton(
    status: FabrikNotificationStatus,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val icon: ImageVector = when (status) {
        FabrikNotificationStatus.ACTIVE -> Icons.Rounded.Notifications
        FabrikNotificationStatus.SNOOZED -> Icons.Rounded.NotificationsPaused
        FabrikNotificationStatus.OFF -> Icons.Rounded.NotificationsOff
    }
    val tint = when (status) {
        FabrikNotificationStatus.ACTIVE -> colors.textFg
        FabrikNotificationStatus.SNOOZED -> colors.warningStatus.fg
        FabrikNotificationStatus.OFF -> colors.textMuted
    }
    val description = when (status) {
        FabrikNotificationStatus.ACTIVE -> "Notifications on"
        FabrikNotificationStatus.SNOOZED -> "Notifications snoozed"
        FabrikNotificationStatus.OFF -> "Notifications off"
    }
    Box(
        modifier = modifier
            .size(TouchTarget)
            .clip(CircleShape)
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = tint,
            modifier = Modifier.size(22.dp),
        )
    }
}
