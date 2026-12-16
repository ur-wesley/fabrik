package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.reorderBeforeIdForDirection

/** Busy-send, uncertain-delivery and queued-message controls shown above the composer. */
@Composable
fun ChatQueueStrip(
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    modifier: Modifier = Modifier,
) {
    val send = thread.sendState
    val hasBusy = send is SendState.BusyPromptQueue
    val hasUnknown = send is SendState.DeliveryUnknown
    val hasSendPrompt = hasBusy || hasUnknown
    val hasQueueContent = thread.queue.isNotEmpty() || thread.queuePaused
    if (!hasSendPrompt && !hasQueueContent) return
    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        when (send) {
            is SendState.BusyPromptQueue -> BusyQueuePrompt(send.submittedText, thread.canSteer, actions)
            is SendState.DeliveryUnknown -> DeliveryUnknownBanner(send, actions)
            else -> Unit
        }
        if (thread.queuePaused) {
            ChatBanner(
                title = "Queue paused",
                message = "Resume to send waiting messages.",
                tone = StatusTone.WARNING,
                actionLabel = "Resume queue",
                onAction = actions.onResumeQueue,
                icon = Icons.Rounded.Description,
            )
        }
        if (thread.queue.isNotEmpty()) {
            QueuedItemsList(
                items = thread.queue,
                canSteer = thread.canSteer,
                actions = actions,
            )
        }
    }
}

@Composable
private fun BusyQueuePrompt(submittedText: String, canSteer: Boolean, actions: ChatWorkspaceActions) {
    PromptCard(
        title = "Session is busy",
        message = if (canSteer) "Queue this message or add it to the current turn." else "Queue for the next turn?",
        tone = StatusTone.INFO,
    ) {
        if (submittedText.isNotBlank()) {
            QuoteBlock(submittedText)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ChatActionButton(
                label = "Queue next",
                onClick = { actions.onQueue(submittedText) },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.PRIMARY,
            )
            if (canSteer) ChatActionButton(
                label = "Steer now",
                onClick = { actions.onSteer(submittedText) },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.SECONDARY,
            )
        }
        ChatActionButton(
            label = "Dismiss",
            onClick = actions.onDismissSendState,
            style = ChatButtonStyle.GHOST,
            modifier = Modifier.align(Alignment.End),
        )
    }
}

@Composable
private fun DeliveryUnknownBanner(state: SendState.DeliveryUnknown, actions: ChatWorkspaceActions) {
    val detail = state.error.takeIf { it.isNotBlank() }?.let { " ($it)" }.orEmpty()
    PromptCard(
        title = "Delivery unknown",
        message = "We couldn't confirm whether your message was sent. Refresh to check the thread, " +
            "or resend it explicitly.$detail",
        tone = StatusTone.WARNING,
    ) {
        if (state.submittedText.isNotBlank()) {
            QuoteBlock(state.submittedText)
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ChatActionButton(
                label = "Refresh",
                onClick = actions.onRefresh,
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.SECONDARY,
            )
            ChatActionButton(
                label = "Resend",
                onClick = { actions.onResend(state.submittedText) },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.PRIMARY,
            )
        }
        ChatActionButton(
            label = "Dismiss",
            onClick = actions.onDismissSendState,
            style = ChatButtonStyle.GHOST,
            modifier = Modifier.align(Alignment.End),
        )
    }
}

@Composable
private fun PromptCard(
    title: String,
    message: String,
    tone: StatusTone,
    content: @Composable androidx.compose.foundation.layout.ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(tone)
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgCard,
        border = BorderStroke(1.dp, toneColors.border),
        tonalElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(text = title, style = FabrikTextStyles.BodyStrong, color = toneColors.fg)
            Text(text = message, style = FabrikTextStyles.Body, color = colors.textFg)
            content()
        }
    }
}

@Composable
private fun QuoteBlock(text: String) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Control),
        color = colors.bgSunken,
        tonalElevation = 0.dp,
    ) {
        Text(
            text = text,
            style = FabrikTextStyles.Body,
            color = colors.textFg,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
        )
    }
}

@Composable
private fun QueuedItemsList(
    items: List<ChatQueueItem>,
    canSteer: Boolean,
    actions: ChatWorkspaceActions,
) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = colors.bgCard,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
    ) {
        Column(Modifier.padding(start = 16.dp, end = 4.dp, top = 12.dp, bottom = 6.dp)) {
            Text(
                text = "QUEUED  ·  ${items.size}",
                style = FabrikTextStyles.Eyebrow,
                color = colors.textMuted,
            )
            items.forEachIndexed { index, item ->
                key(item.id) {
                    if (index > 0) HorizontalDivider(
                        modifier = Modifier.padding(end = 12.dp),
                        color = colors.borderLineSubtle,
                    )
                    QueuedItemRow(
                        item = item,
                        index = index,
                        items = items,
                        canSteer = canSteer,
                        actions = actions,
                    )
                }
            }
        }
    }
}

@Composable
private fun QueuedItemRow(
    item: ChatQueueItem,
    index: Int,
    items: List<ChatQueueItem>,
    canSteer: Boolean,
    actions: ChatWorkspaceActions,
) {
    val colors = LocalFabrikColors.current
    val upBeforeId = reorderBeforeIdForDirection(items, item.id, -1)
    val downBeforeId = reorderBeforeIdForDirection(items, item.id, 1)
    Column(modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = (index + 1).toString().padStart(2, '0'),
                style = FabrikTextStyles.CodeTabular,
                color = colors.accentText,
            )
            Text(
                text = item.body,
                style = FabrikTextStyles.Body,
                color = colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            QueueIconAction(
                icon = Icons.Rounded.Close,
                description = "Remove queued message ${index + 1}",
                onClick = { actions.onRemoveQueued(item.id) },
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth().padding(end = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(2.dp, Alignment.End),
        ) {
            QueueIconAction(
                icon = Icons.Rounded.Edit,
                description = "Edit queued message ${index + 1}",
                onClick = { actions.onStartEditingQueued(item) },
            )
            if (canSteer) {
                QueueIconAction(
                    icon = Icons.Rounded.Bolt,
                    description = "Steer queued message ${index + 1} now",
                    onClick = { actions.onSteerQueued(item.id) },
                )
            }
            if (items.size > 1) {
                QueueIconAction(
                    icon = Icons.Rounded.ArrowUpward,
                    description = "Move queued message ${index + 1} up",
                    enabled = upBeforeId != null,
                    onClick = { upBeforeId?.let { actions.onReorderQueued(item.id, it) } },
                )
                QueueIconAction(
                    icon = Icons.Rounded.ArrowDownward,
                    description = "Move queued message ${index + 1} down",
                    enabled = downBeforeId != null,
                    onClick = { downBeforeId?.let { actions.onReorderQueued(item.id, it) } },
                )
            }
        }
    }
}

@Composable
private fun QueueIconAction(
    icon: ImageVector,
    description: String,
    onClick: () -> Unit,
    enabled: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(CircleShape)
            .clickable(enabled = enabled, role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (enabled) colors.textMuted else colors.textPlaceholder,
            modifier = Modifier.size(18.dp),
        )
    }
}
