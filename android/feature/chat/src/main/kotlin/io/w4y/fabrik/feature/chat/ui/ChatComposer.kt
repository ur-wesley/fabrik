package io.w4y.fabrik.feature.chat.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.PlaylistAdd
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material.icons.rounded.Psychology
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Stop
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.accessModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.composerPlaceholder
import io.w4y.fabrik.feature.chat.viewmodel.formatShortModelLabel
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelLabel
import java.util.Locale

/**
 * Floating composer dock: a single rounded card with a borderless text field and compact
 * model/thinking/access pills plus Send/Queue/Stop actions.
 */
@Composable
fun ChatComposer(
    state: ChatWorkspaceState,
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    onOpenModelPicker: () -> Unit,
    onOpenThinkingPicker: () -> Unit,
    onOpenAccessModePicker: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val canChat = state.canChat
    val draft = thread.draft
    var isFocused by remember { mutableStateOf(false) }
    val borderColor by animateColorAsState(
        targetValue = if (isFocused) colors.accentBorder else colors.borderLine,
        animationSpec = tween(durationMillis = 120),
        label = "composerBorder",
    )
    val cardColor = composerCardColor(colors)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .windowInsetsPadding(WindowInsets.ime.union(WindowInsets.navigationBars))
            .padding(start = 12.dp, end = 12.dp, top = 4.dp, bottom = 8.dp),
    ) {
        if (!canChat) {
            AccessPill(connected = state.isConnected)
            return@Column
        }
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(30.dp),
            color = cardColor,
            border = BorderStroke(1.dp, borderColor),
            tonalElevation = 0.dp,
            shadowElevation = if (isFocused) 10.dp else 6.dp,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(
                        Brush.verticalGradient(
                            listOf(colors.accent.copy(alpha = if (isFocused) 0.065f else 0.025f), cardColor),
                        ),
                    )
                    .padding(start = 10.dp, end = 8.dp, top = 6.dp, bottom = 8.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
            ) {
                ComposerInput(
                    draft = draft,
                    onDraftChange = actions.onDraftChange,
                    placeholder = when {
                        !state.isConnected -> "Draft while offline…"
                        thread.liveTurn?.isDone == false -> "Queue a follow-up…"
                        else -> composerPlaceholder(thread.session)
                    },
                    onFocusChanged = { isFocused = it },
                )
                ComposerControlBar(
                    state = state,
                    thread = thread,
                    actions = actions,
                    onOpenModelPicker = onOpenModelPicker,
                    onOpenThinkingPicker = onOpenThinkingPicker,
                    onOpenAccessModePicker = onOpenAccessModePicker,
                )
            }
        }
    }
}

@Composable
private fun AccessPill(connected: Boolean) {
    val colors = LocalFabrikColors.current
    Surface(
        shape = RoundedCornerShape(percent = 50),
        color = colors.bgSunken,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
        shadowElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.Lock,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp),
            )
            Text(
                text = if (connected) "Read-only access" else "Waiting for connection",
                style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
                color = colors.textMuted,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun ComposerInput(
    draft: String,
    onDraftChange: (String) -> Unit,
    placeholder: String,
    onFocusChanged: (Boolean) -> Unit,
) {
    val colors = LocalFabrikColors.current
    BasicTextField(
        value = draft,
        onValueChange = onDraftChange,
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp, max = 144.dp)
            .semantics { contentDescription = "Message" }
            .padding(horizontal = 10.dp)
            .onFocusChanged { onFocusChanged(it.isFocused) },
        textStyle = FabrikTextStyles.Composer.copy(color = colors.textFg),
        cursorBrush = SolidColor(colors.accent),
        minLines = 1,
        maxLines = 6,
        keyboardOptions = KeyboardOptions(
            capitalization = KeyboardCapitalization.Sentences,
            imeAction = ImeAction.Default,
        ),
        decorationBox = { innerTextField ->
            Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
                if (draft.isEmpty()) {
                    Text(
                        text = placeholder,
                        style = FabrikTextStyles.Composer,
                        color = colors.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                innerTextField()
            }
        },
    )
}

@Composable
private fun ComposerControlBar(
    state: ChatWorkspaceState,
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    onOpenModelPicker: () -> Unit,
    onOpenThinkingPicker: () -> Unit,
    onOpenAccessModePicker: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val session = thread.session
    val canChat = state.canChat && state.isConnected
    val draft = thread.draft
    val canSend = canChat && draft.isNotBlank() && thread.canSubmitPrompt()
    val canQueue = canChat && draft.isNotBlank() && thread.canQueueDraft()
    val haptics = rememberFabrikHaptics()

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        ComposerMetaChips(
            session = session,
            canChat = canChat,
            surfaceColor = composerCardColor(colors),
            onOpenModelPicker = onOpenModelPicker,
            onOpenThinkingPicker = onOpenThinkingPicker,
            onOpenAccessModePicker = onOpenAccessModePicker,
            modifier = Modifier.weight(1f),
        )
        ComposerActions(
            thread = thread,
            canStop = canChat,
            canSend = canSend,
            canQueue = canQueue,
            onSend = {
                haptics.confirm()
                actions.onSend()
            },
            onQueue = {
                haptics.tap()
                actions.onQueue(draft)
            },
            onStop = {
                haptics.reject()
                actions.onStop()
            },
        )
    }
}

@Composable
private fun ComposerMetaChips(
    session: ACPSession,
    canChat: Boolean,
    surfaceColor: Color,
    onOpenModelPicker: () -> Unit,
    onOpenThinkingPicker: () -> Unit,
    onOpenAccessModePicker: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val scrollState = rememberScrollState()
    Row(
        modifier = modifier
            .drawWithContent {
                drawContent()
                if (scrollState.maxValue > 0 && scrollState.value < scrollState.maxValue) {
                    drawRightEdgeFade(surfaceColor)
                }
            }
            .horizontalScroll(scrollState),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ComposerMetaChip(
            label = formatShortModelLabel(session.model),
            leadingIcon = Icons.Rounded.AutoAwesome,
            leadingTint = colors.accentText,
            description = "Model",
            trailingIcon = Icons.Rounded.ExpandMore,
            enabled = canChat,
            onClick = {
                haptics.tap()
                onOpenModelPicker()
            },
            labelModifier = Modifier.widthIn(max = 150.dp),
        )
        ComposerMetaChip(
            label = thinkingLevelLabel(session.thinkingLevel),
            leadingIcon = Icons.Rounded.Psychology,
            description = "Thinking level",
            enabled = canChat,
            onClick = {
                haptics.tap()
                onOpenThinkingPicker()
            },
        )
        ComposerMetaChip(
            label = accessModeLabel(session.accessMode),
            leadingIcon = Icons.Rounded.Shield,
            description = "Access mode",
            leadingTint = accessModeTint(colors, session.accessMode),
            enabled = canChat,
            onClick = {
                haptics.tap()
                onOpenAccessModePicker()
            },
        )
    }
}

@Composable
private fun ComposerMetaChip(
    label: String,
    leadingIcon: ImageVector,
    description: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    labelModifier: Modifier = Modifier,
    leadingTint: Color? = null,
    trailingIcon: ImageVector? = null,
    enabled: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(percent = 50)
    val contentColor = if (enabled) colors.textFg else colors.textPlaceholder
    val iconTint = leadingTint ?: if (enabled) colors.textMuted else colors.textPlaceholder
    Row(
        modifier = modifier
            .heightIn(min = 48.dp)
            .clip(shape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(vertical = 5.dp)
            .clip(shape)
            .background(if (trailingIcon != null) colors.accentSubtle else Color.Transparent)
            .padding(horizontal = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Icon(
            imageVector = leadingIcon,
            contentDescription = description,
            tint = iconTint,
            modifier = Modifier.size(14.dp),
        )
        Text(
            text = label,
            style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
            color = contentColor,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = labelModifier,
        )
        if (trailingIcon != null) {
            Icon(
                imageVector = trailingIcon,
                contentDescription = null,
                tint = if (enabled) colors.textMuted else colors.textPlaceholder,
                modifier = Modifier.size(14.dp),
            )
        }
    }
}

@Composable
private fun ComposerActions(
    thread: ThreadState,
    canStop: Boolean,
    canSend: Boolean,
    canQueue: Boolean,
    onSend: () -> Unit,
    onQueue: () -> Unit,
    onStop: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Row(
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (thread.liveTurn?.isDone == false) {
            AnimatedVisibility(visible = canQueue) {
                CircleActionButton(
                    icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                    contentDescription = "Queue message",
                    onClick = onQueue,
                    enabled = canQueue,
                    containerColor = colors.btnPrimary,
                    contentColor = colors.btnPrimaryFg,
                    iconSize = 18.dp,
                )
            }
            CircleActionButton(
                icon = Icons.Rounded.Stop,
                contentDescription = "Stop generating",
                onClick = onStop,
                enabled = canStop,
                containerColor = colors.dangerStatus.bg,
                contentColor = colors.dangerStatus.fg,
                border = BorderStroke(1.dp, colors.dangerStatus.border),
                iconSize = 18.dp,
            )
        } else if (thread.sendState is SendState.Sending) {
            SendingIndicator()
        } else {
            CircleActionButton(
                icon = Icons.Rounded.ArrowUpward,
                contentDescription = "Send message",
                onClick = onSend,
                containerColor = if (canSend) colors.btnPrimary else colors.bgSunken,
                contentColor = if (canSend) colors.btnPrimaryFg else colors.textPlaceholder,
                enabled = canSend,
                iconSize = 23.dp,
            )
        }
    }
}

@Composable
private fun SendingIndicator() {
    val colors = LocalFabrikColors.current
    Box(
        modifier = Modifier
            .size(48.dp)
            .semantics { this.contentDescription = "Sending message" },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .size(44.dp)
                .clip(CircleShape)
                .background(colors.bgSunken),
            contentAlignment = Alignment.Center,
        ) {
            CircularProgressIndicator(
                modifier = Modifier.size(16.dp),
                color = colors.accent,
                strokeWidth = 2.dp,
                trackColor = Color.Transparent,
            )
        }
    }
}

@Composable
private fun CircleActionButton(
    icon: ImageVector,
    contentDescription: String,
    onClick: () -> Unit,
    containerColor: Color,
    contentColor: Color,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    border: BorderStroke? = null,
    iconSize: Dp = 20.dp,
) {
    Box(
        modifier = modifier
            .size(48.dp)
            .clip(CircleShape)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .semantics { this.contentDescription = contentDescription },
        contentAlignment = Alignment.Center,
    ) {
        val circleModifier = Modifier
            .size(44.dp)
            .clip(CircleShape)
            .background(containerColor)
            .then(if (border != null) Modifier.border(border, CircleShape) else Modifier)
        Box(modifier = circleModifier, contentAlignment = Alignment.Center) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = contentColor,
                modifier = Modifier.size(iconSize),
            )
        }
    }
}

private fun composerCardColor(colors: FabrikColors): Color =
    if (colors.isDark) colors.bgElevated else colors.bgCard

private fun accessModeTint(colors: FabrikColors, accessMode: String): Color {
    val normalized = accessMode.trim().lowercase(Locale.ROOT).ifEmpty { "ask" }
    return when (normalized) {
        "read-only" -> colors.warningStatus.fg
        "full" -> colors.textMuted
        else -> colors.accentText
    }
}

private fun DrawScope.drawRightEdgeFade(color: Color) {
    val fadeWidth = 20.dp.toPx().coerceAtMost(size.width)
    if (fadeWidth <= 0f) return
    drawRect(
        brush = Brush.horizontalGradient(
            colors = listOf(Color.Transparent, color),
            startX = size.width - fadeWidth,
            endX = size.width,
        ),
        topLeft = Offset(size.width - fadeWidth, 0f),
        size = Size(fadeWidth, size.height),
    )
}

internal fun ThreadState.canSubmitPrompt(): Boolean =
    sendState == SendState.Idle && liveTurn?.isDone != false

internal fun ThreadState.canQueueDraft(): Boolean =
    liveTurn?.isDone == false && (sendState == SendState.Idle || sendState is SendState.Sending)
