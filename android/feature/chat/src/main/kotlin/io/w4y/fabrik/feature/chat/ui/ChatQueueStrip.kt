package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions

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
            is SendState.BusyPromptQueue -> BusyQueuePrompt(send.submittedText, actions)
            is SendState.DeliveryUnknown -> DeliveryUnknownBanner(send, actions)
            else -> Unit
        }
        if (thread.queuePaused) {
            ChatBanner(
                title = "Queue paused",
                message = "Queued messages are waiting. Resume the queue to keep sending.",
                tone = StatusTone.WARNING,
                actionLabel = "Resume queue",
                onAction = actions.onResumeQueue,
                icon = Icons.Rounded.Description,
            )
        }
        if (thread.queue.isNotEmpty()) {
            QueuedItemsList(items = thread.queue, onRemove = actions.onRemoveQueued)
        }
    }
}

@Composable
private fun BusyQueuePrompt(submittedText: String, actions: ChatWorkspaceActions) {
    PromptCard(
        title = "Session is busy",
        message = "Another turn is still running. Queue your message for the next turn " +
            "or steer it into the active turn.",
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
            ChatActionButton(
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
    content: @Composable ColumnScope.() -> Unit,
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
private fun QueuedItemsList(items: List<ChatQueueItem>, onRemove: (String) -> Unit) {
    val colors = LocalFabrikColors.current
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        ChatSectionLabel("Queued (${items.size})")
        items.forEach { item ->
            key(item.id) {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(FabrikRadius.Card),
                    color = colors.bgCard,
                    border = BorderStroke(1.dp, colors.borderLine),
                    tonalElevation = 0.dp,
                ) {
                    Row(
                        modifier = Modifier.padding(start = 12.dp, end = 2.dp, top = 4.dp, bottom = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = item.body,
                            style = FabrikTextStyles.Body,
                            color = colors.textFg,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        ChatIconButton(
                            icon = Icons.Rounded.Close,
                            contentDescription = "Remove queued message",
                            onClick = { onRemove(item.id) },
                        )
                    }
                }
            }
        }
    }
}
