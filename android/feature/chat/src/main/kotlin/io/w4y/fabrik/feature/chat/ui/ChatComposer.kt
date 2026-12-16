package io.w4y.fabrik.feature.chat.ui

import android.content.Context
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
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
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Bolt
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.DataUsage
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material.icons.rounded.Psychology
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.SmartToy
import androidx.compose.material.icons.rounded.Stop
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.TextFieldValue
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
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatAttachments
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.MentionTrigger
import io.w4y.fabrik.core.protocol.applyMention
import io.w4y.fabrik.core.protocol.filterSlashCommands
import io.w4y.fabrik.core.protocol.findActiveMention
import io.w4y.fabrik.feature.chat.attachments.AttachmentReadResult
import io.w4y.fabrik.feature.chat.attachments.AttachmentReader
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.MentionOption
import io.w4y.fabrik.feature.chat.viewmodel.accessModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.activeProviderModel
import io.w4y.fabrik.feature.chat.viewmodel.agentModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.appendMentionDraft
import io.w4y.fabrik.feature.chat.viewmodel.buildMentionOptions
import io.w4y.fabrik.feature.chat.viewmodel.composerCanQueue
import io.w4y.fabrik.feature.chat.viewmodel.composerCanSend
import io.w4y.fabrik.feature.chat.viewmodel.composerCanSteerDirect
import io.w4y.fabrik.feature.chat.viewmodel.composerPlaceholder
import io.w4y.fabrik.feature.chat.viewmodel.contextUsagePercent
import io.w4y.fabrik.feature.chat.viewmodel.contextUsageTone
import io.w4y.fabrik.feature.chat.viewmodel.contextWindowFor
import io.w4y.fabrik.feature.chat.viewmodel.draftTokenEstimateLabel
import io.w4y.fabrik.feature.chat.viewmodel.formatShortModelLabel
import io.w4y.fabrik.feature.chat.viewmodel.prependSlashDraft
import io.w4y.fabrik.feature.chat.viewmodel.resolveSlashPick
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelLabel
import java.util.Locale
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private const val MENTION_DEBOUNCE_MS = 150L
private const val ATTACHMENT_NOTICE_MS = 4_000L

private data class ComposerPickerCallbacks(
    val onOpenModelPicker: () -> Unit = {},
    val onOpenThinkingPicker: () -> Unit = {},
    val onOpenComposerOptions: () -> Unit = {},
    val onOpenAgentPicker: () -> Unit = {},
)

private data class ComposerActionCallbacks(
    val onSend: () -> Unit,
    val onQueue: () -> Unit,
    val onSteer: () -> Unit,
    val onStop: () -> Unit,
)

private data class ComposerCardUi(
    val state: ChatWorkspaceState,
    val thread: ThreadState,
    val actions: ChatWorkspaceActions,
    val fieldValue: TextFieldValue,
    val attachments: List<ChatAttachment> = emptyList(),
    val editingQueued: ChatQueueItem? = null,
    val attachmentNotice: String? = null,
    val isFocused: Boolean = false,
    val pickers: ComposerPickerCallbacks = ComposerPickerCallbacks(),
    val onFieldValueChange: (TextFieldValue) -> Unit = {},
    val onFocusChanged: (Boolean) -> Unit = {},
    val onOpenPlusMenu: () -> Unit = {},
)

private data class AttachmentImportHost(
    val notice: String?,
    val importUri: (Uri?) -> Unit,
)

/**
 * Floating composer dock with attachment tray, slash and mention popups, agent/options chips,
 * context meter, direct steering and Send/Queue/Stop actions.
 */
@Composable
fun ChatComposer(
    state: ChatWorkspaceState,
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    onOpenModelPicker: () -> Unit,
    onOpenThinkingPicker: () -> Unit,
    onOpenComposerOptions: () -> Unit,
    onOpenAgentPicker: () -> Unit = {},
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val canChat = state.canChat
    val draft = thread.draft
    val attachments = state.selectedAttachments
    val editingQueued = state.selectedEditingQueued
    val context = LocalContext.current
    var isFocused by remember { mutableStateOf(false) }
    var showPlusSheet by remember { mutableStateOf(false) }
    var fieldValue by remember(thread.session.id) {
        mutableStateOf(TextFieldValue(draft, TextRange(draft.length)))
    }
    LaunchedEffect(draft) {
        if (fieldValue.text != draft) fieldValue = TextFieldValue(draft, TextRange(draft.length))
    }
    val importHost = rememberAttachmentImport(context, attachments, actions)
    val photoPicker = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) {
        importHost.importUri(it)
    }
    val filePicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) {
        importHost.importUri(it)
    }
    val applyDraft: (String, Int) -> Unit = { text, caret ->
        fieldValue = TextFieldValue(text, TextRange(caret.coerceIn(0, text.length)))
        actions.onDraftChange(text)
    }
    val pickers = ComposerPickerCallbacks(
        onOpenModelPicker = onOpenModelPicker,
        onOpenThinkingPicker = onOpenThinkingPicker,
        onOpenComposerOptions = onOpenComposerOptions,
        onOpenAgentPicker = onOpenAgentPicker,
    )
    val borderColor by animateColorAsState(
        targetValue = if (isFocused) colors.accentBorder else colors.borderLine,
        animationSpec = tween(durationMillis = 120),
        label = "composerBorder",
    )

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
        ComposerPopupLayer(
            draft = draft,
            editingQueued = editingQueued,
            fieldValue = fieldValue,
            actions = actions,
            onApplyDraft = applyDraft,
        )
        ComposerCard(
            ui = ComposerCardUi(
                state = state,
                thread = thread,
                actions = actions,
                fieldValue = fieldValue,
                attachments = attachments,
                editingQueued = editingQueued,
                attachmentNotice = importHost.notice,
                isFocused = isFocused,
                pickers = pickers,
                onFieldValueChange = { updated ->
                    fieldValue = updated
                    if (updated.text != draft) actions.onDraftChange(updated.text)
                },
                onFocusChanged = { isFocused = it },
                onOpenPlusMenu = { showPlusSheet = true },
            ),
            borderColor = borderColor,
            cardColor = composerCardColor(colors),
        )
    }
    if (showPlusSheet) {
        ComposerPlusSheet(
            onDismiss = { showPlusSheet = false },
            onAttachPhoto = {
                showPlusSheet = false
                photoPicker.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly))
            },
            onAttachFile = { showPlusSheet = false; filePicker.launch(arrayOf("*/*")) },
            onSlashCommands = { showPlusSheet = false; applyDraft(prependSlashDraft(draft), 1) },
            onMention = {
                showPlusSheet = false
                val next = appendMentionDraft(draft)
                applyDraft(next, next.length)
            },
            onDiscussTangent = {
                showPlusSheet = false
                attachments.forEach { actions.onRemoveAttachment(it.id) }
                applyDraft("/tangent", "/tangent".length)
                actions.onSend()
            },
        )
    }
}

@Composable
private fun rememberAttachmentImport(
    context: Context,
    attachments: List<ChatAttachment>,
    actions: ChatWorkspaceActions,
): AttachmentImportHost {
    val scope = rememberCoroutineScope()
    var notice by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(notice) {
        if (notice != null) {
            delay(ATTACHMENT_NOTICE_MS)
            notice = null
        }
    }
    val importUri: (Uri?) -> Unit = { uri ->
        if (uri != null) {
            scope.launch {
                notice = importPickedAttachment(context, uri, attachments, actions)
            }
        }
    }
    return AttachmentImportHost(notice = notice, importUri = importUri)
}

@Composable
private fun ComposerCard(
    ui: ComposerCardUi,
    borderColor: Color,
    cardColor: Color,
) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(30.dp),
        color = cardColor,
        border = BorderStroke(1.dp, borderColor),
        tonalElevation = 0.dp,
        shadowElevation = if (ui.isFocused) 10.dp else 6.dp,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(
                    Brush.verticalGradient(
                        listOf(
                            colors.accent.copy(alpha = if (ui.isFocused) 0.065f else 0.025f),
                            cardColor,
                        ),
                    ),
                )
                .padding(start = 10.dp, end = 8.dp, top = 6.dp, bottom = 8.dp),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            if (ui.attachments.isNotEmpty()) {
                ComposerAttachmentTray(
                    attachments = ui.attachments,
                    onRemove = ui.actions.onRemoveAttachment,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (ui.editingQueued != null) EditingQueuedBanner(onCancel = ui.actions.onCancelEditingQueued)
            ui.attachmentNotice?.let { notice -> ComposerNotice(notice) }
            ComposerInput(
                value = ui.fieldValue,
                onValueChange = ui.onFieldValueChange,
                placeholder = composerInputPlaceholder(ui.state, ui.thread),
                onFocusChanged = ui.onFocusChanged,
            )
            ComposerControlBar(
                state = ui.state,
                thread = ui.thread,
                attachments = ui.attachments,
                editingQueued = ui.editingQueued,
                actions = ui.actions,
                pickers = ui.pickers,
                onOpenPlusMenu = ui.onOpenPlusMenu,
            )
        }
    }
}

private fun composerInputPlaceholder(state: ChatWorkspaceState, thread: ThreadState): String = when {
    !state.isConnected -> "Draft while offline…"
    thread.liveTurn?.isDone == false -> "Queue a follow-up…"
    else -> composerPlaceholder(thread.session)
}

private suspend fun importPickedAttachment(
    context: Context,
    uri: Uri,
    attachments: List<ChatAttachment>,
    actions: ChatWorkspaceActions,
): String? = when (val result = AttachmentReader.read(context, uri)) {
    is AttachmentReadResult.Success ->
        ChatAttachments.validateAddition(attachments, result.attachment)
            ?: actions.onAddAttachment(result.attachment)

    is AttachmentReadResult.Failure -> result.message
}

@Composable
private fun ComposerPopupLayer(
    draft: String,
    editingQueued: ChatQueueItem?,
    fieldValue: TextFieldValue,
    actions: ChatWorkspaceActions,
    onApplyDraft: (String, Int) -> Unit,
) {
    val slashMatches = if (editingQueued == null) filterSlashCommands(draft) else emptyList()
    val mention = rememberMentionPopupState(fieldValue, actions)
    if (slashMatches.isNotEmpty()) {
        SlashCommandPopup(
            commands = slashMatches,
            onPick = { command ->
                val pick = resolveSlashPick(command)
                if (pick.runImmediately) {
                    onApplyDraft("/clear", 6)
                    actions.onSend()
                } else {
                    val next = pick.draft.orEmpty()
                    onApplyDraft(next, next.length)
                }
            },
            modifier = Modifier.padding(bottom = 6.dp),
        )
    } else if (mention.trigger != null) {
        MentionPopup(
            options = mention.options,
            loading = mention.loading,
            onPick = { option -> applyMentionPick(fieldValue.text, mention.trigger, option, onApplyDraft) },
            modifier = Modifier.padding(bottom = 6.dp),
        )
    }
}

private fun applyMentionPick(
    text: String,
    trigger: MentionTrigger,
    option: MentionOption,
    onApplyDraft: (String, Int) -> Unit,
) {
    val (nextText, nextCaret) = applyMention(text, trigger, option.handle)
    onApplyDraft(nextText, nextCaret)
}

private data class MentionPopupState(
    val trigger: MentionTrigger?,
    val options: List<MentionOption>,
    val loading: Boolean,
)

@Composable
private fun rememberMentionPopupState(
    fieldValue: TextFieldValue,
    actions: ChatWorkspaceActions,
): MentionPopupState {
    val selection = fieldValue.selection
    val trigger = if (selection.collapsed) findActiveMention(fieldValue.text, selection.start) else null
    val query = trigger?.query
    var files by remember { mutableStateOf<List<CanvasProjectFile>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }
    var tools by remember { mutableStateOf<ChatSessionToolsState?>(null) }
    var toolsRequested by remember { mutableStateOf(false) }
    LaunchedEffect(query) {
        if (query == null) {
            files = emptyList()
            loading = false
        } else {
            loading = true
            delay(MENTION_DEBOUNCE_MS)
            files = actions.onListProjectFiles(query)
            loading = false
        }
    }
    LaunchedEffect(trigger != null) {
        if (trigger != null && !toolsRequested) {
            toolsRequested = true
            tools = actions.onGetSessionTools()
        }
    }
    val options = remember(query, files, tools) { buildMentionOptions(query.orEmpty(), files, tools) }
    return MentionPopupState(trigger = trigger, options = options, loading = loading)
}

@Composable
private fun EditingQueuedBanner(onCancel: () -> Unit) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.Edit,
            contentDescription = null,
            tint = colors.accentText,
            modifier = Modifier.size(14.dp),
        )
        Text(
            text = "Editing queued message",
            style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
            color = colors.accentText,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Surface(
            onClick = onCancel,
            modifier = Modifier.heightIn(min = 40.dp),
            shape = RoundedCornerShape(percent = 50),
            color = colors.bgSunken,
            border = BorderStroke(1.dp, colors.borderLineSubtle),
            tonalElevation = 0.dp,
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "Cancel",
                    style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
                    color = colors.textFg,
                )
            }
        }
    }
}

@Composable
private fun ComposerNotice(message: String) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.ErrorOutline,
            contentDescription = null,
            tint = colors.dangerStatus.fg,
            modifier = Modifier.size(14.dp),
        )
        Text(
            text = message,
            style = FabrikTextStyles.Meta,
            color = colors.dangerStatus.fg,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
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
    value: TextFieldValue,
    onValueChange: (TextFieldValue) -> Unit,
    placeholder: String,
    onFocusChanged: (Boolean) -> Unit,
) {
    val colors = LocalFabrikColors.current
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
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
                if (value.text.isEmpty()) {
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
    attachments: List<ChatAttachment>,
    editingQueued: ChatQueueItem?,
    actions: ChatWorkspaceActions,
    pickers: ComposerPickerCallbacks,
    onOpenPlusMenu: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val session = thread.session
    val canChat = state.canChat && state.isConnected
    val draft = thread.draft
    val editing = editingQueued != null
    val canSend = composerCanSend(canChat, draft, attachments.size, editing, thread)
    val canQueue = composerCanQueue(canChat, draft, attachments.size, editing, thread)
    val canSteer = composerCanSteerDirect(canChat, draft, attachments.size, editing, thread)
    val haptics = rememberFabrikHaptics()
    val actionCallbacks = ComposerActionCallbacks(
        onSend = {
            haptics.confirm()
            actions.onSend()
        },
        onQueue = {
            haptics.tap()
            actions.onQueue(draft)
        },
        onSteer = {
            haptics.tap()
            actions.onSteer(draft)
        },
        onStop = {
            haptics.reject()
            actions.onStop()
        },
    )
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        PlusButton(enabled = state.canChat, onClick = onOpenPlusMenu)
        ComposerMetaChips(
            state = state,
            session = session,
            canChat = canChat,
            surfaceColor = composerCardColor(colors),
            pickers = pickers,
            modifier = Modifier.weight(1f),
        )
        draftTokenEstimateLabel(draft)?.let { estimate ->
            Text(
                text = estimate,
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                maxLines = 1,
            )
        }
        ComposerActions(
            thread = thread,
            editingQueued = editingQueued,
            canStop = canChat,
            canSend = canSend,
            canQueue = canQueue,
            canSteer = canSteer,
            callbacks = actionCallbacks,
        )
    }
}

@Composable
private fun PlusButton(enabled: Boolean, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Box(
        modifier = Modifier
            .size(44.dp)
            .clip(CircleShape)
            .border(1.dp, colors.borderLine, CircleShape)
            .clickable(enabled = enabled, role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .semantics { contentDescription = "Add attachment or command" },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = Icons.Rounded.Add,
            contentDescription = null,
            tint = if (enabled) colors.textFg else colors.textPlaceholder,
            modifier = Modifier.size(20.dp),
        )
    }
}

@Composable
private fun ComposerMetaChips(
    state: ChatWorkspaceState,
    session: ACPSession,
    canChat: Boolean,
    surfaceColor: Color,
    pickers: ComposerPickerCallbacks,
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
                pickers.onOpenModelPicker()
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
                pickers.onOpenThinkingPicker()
            },
        )
        ComposerMetaChip(
            label = agentModeLabel(session.agent),
            leadingIcon = Icons.Rounded.SmartToy,
            description = "Agent mode",
            enabled = canChat,
            onClick = {
                haptics.tap()
                pickers.onOpenAgentPicker()
            },
        )
        ComposerMetaChip(
            label = accessModeLabel(session.accessMode),
            leadingIcon = Icons.Rounded.Shield,
            description = "Access mode and composer options",
            leadingTint = accessModeTint(colors, session.accessMode),
            enabled = canChat,
            onClick = {
                haptics.tap()
                pickers.onOpenComposerOptions()
            },
        )
        if (session.lastContextTokens > 0) {
            ContextBadgeChip(
                state = state,
                session = session,
                enabled = canChat,
                onClick = {
                    haptics.tap()
                    pickers.onOpenComposerOptions()
                },
            )
        }
    }
}

@Composable
private fun ContextBadgeChip(
    state: ChatWorkspaceState,
    session: ACPSession,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val activeModel = activeProviderModel(state, session.provider, session.model)
    val percent = contextUsagePercent(session.lastContextTokens, contextWindowFor(activeModel))
    val tint = when (contextUsageTone(percent)) {
        StatusTone.WARNING -> colors.warningStatus.fg
        StatusTone.DANGER -> colors.dangerStatus.fg
        else -> colors.textMuted
    }
    ComposerMetaChip(
        label = "$percent%",
        leadingIcon = Icons.Rounded.DataUsage,
        leadingTint = tint,
        labelTint = if (contextUsageTone(percent) == StatusTone.NEUTRAL) colors.textFg else tint,
        description = "Context window usage",
        enabled = enabled,
        onClick = onClick,
    )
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
    labelTint: Color? = null,
    trailingIcon: ImageVector? = null,
    enabled: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(percent = 50)
    val contentColor = labelTint ?: if (enabled) colors.textFg else colors.textPlaceholder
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
    editingQueued: ChatQueueItem?,
    canStop: Boolean,
    canSend: Boolean,
    canQueue: Boolean,
    canSteer: Boolean,
    callbacks: ComposerActionCallbacks,
) {
    val colors = LocalFabrikColors.current
    val running = thread.liveTurn?.isDone == false
    Row(
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        when {
            editingQueued != null -> {
                CircleActionButton(
                    icon = Icons.Rounded.Check,
                    contentDescription = "Save queued message",
                    onClick = callbacks.onSend,
                    enabled = canSend,
                    containerColor = if (canSend) colors.btnPrimary else colors.bgSunken,
                    contentColor = if (canSend) colors.btnPrimaryFg else colors.textPlaceholder,
                    iconSize = 20.dp,
                )
                if (running) StopActionButton(canStop = canStop, onStop = callbacks.onStop)
            }
            running -> {
                if (canSteer) {
                    CircleActionButton(
                        icon = Icons.Rounded.Bolt,
                        contentDescription = "Steer into current turn",
                        onClick = callbacks.onSteer,
                        enabled = canSteer,
                        containerColor = colors.accentSubtle,
                        contentColor = colors.accentText,
                        border = BorderStroke(1.dp, colors.accentBorder),
                        iconSize = 20.dp,
                    )
                }
                AnimatedVisibility(visible = canQueue) {
                    CircleActionButton(
                        icon = Icons.AutoMirrored.Rounded.PlaylistAdd,
                        contentDescription = "Queue message",
                        onClick = callbacks.onQueue,
                        enabled = canQueue,
                        containerColor = colors.btnPrimary,
                        contentColor = colors.btnPrimaryFg,
                        iconSize = 18.dp,
                    )
                }
                StopActionButton(canStop = canStop, onStop = callbacks.onStop)
            }
            thread.sendState is SendState.Sending -> SendingIndicator()
            else -> {
                CircleActionButton(
                    icon = Icons.Rounded.ArrowUpward,
                    contentDescription = "Send message",
                    onClick = callbacks.onSend,
                    containerColor = if (canSend) colors.btnPrimary else colors.bgSunken,
                    contentColor = if (canSend) colors.btnPrimaryFg else colors.textPlaceholder,
                    enabled = canSend,
                    iconSize = 23.dp,
                )
            }
        }
    }
}

@Composable
private fun StopActionButton(canStop: Boolean, onStop: () -> Unit) {
    val colors = LocalFabrikColors.current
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
