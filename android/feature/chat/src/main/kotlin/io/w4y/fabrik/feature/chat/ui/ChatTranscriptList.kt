package io.w4y.fabrik.feature.chat.ui

import android.content.ClipData
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.DragInteraction
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.Cancel
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.Psychology
import androidx.compose.material.icons.rounded.RadioButtonUnchecked
import androidx.compose.material.icons.rounded.TaskAlt
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.hazeSource
import dev.chrisbanes.haze.rememberHazeState
import io.w4y.fabrik.core.chat.model.CompactionNotice
import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.chat.model.ToolStepState
import io.w4y.fabrik.core.designsystem.components.FabrikCollapsibleRow
import io.w4y.fabrik.core.designsystem.components.FabrikConnectionDot
import io.w4y.fabrik.core.designsystem.components.fabrikGlass
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.markdown.FabrikMarkdownText
import io.w4y.fabrik.core.designsystem.markdown.stripSuggestedActionFences
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.SuggestedAction
import io.w4y.fabrik.core.protocol.TodoItem
import io.w4y.fabrik.feature.chat.ui.renderings.ArtifactViewerSheet
import io.w4y.fabrik.feature.chat.ui.renderings.CompactionDivider
import io.w4y.fabrik.feature.chat.ui.renderings.HtmlRenderCard
import io.w4y.fabrik.feature.chat.ui.renderings.MermaidWebViewCard
import io.w4y.fabrik.feature.chat.ui.renderings.SuggestedActionChips
import io.w4y.fabrik.feature.chat.ui.renderings.TurnArtifactsCard
import io.w4y.fabrik.feature.chat.ui.renderings.mergeSuggestedActions
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.parseAssistantActivity
import kotlinx.coroutines.launch

/** Scroll-anchored transcript with persisted messages, live turn, tools, renderings and errors. */
@Composable
fun ChatTranscriptList(
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    modifier: Modifier = Modifier,
    onOpenExternalLink: (String) -> Unit = {},
    hazeState: HazeState? = null,
    topContentPadding: Dp = 12.dp,
    chatEnabled: Boolean = true,
    connected: Boolean = true,
) {
    val activeHazeState = hazeState ?: rememberHazeState()
    key(thread.session.id) {
        TranscriptContent(
            thread = thread,
            actions = actions,
            modifier = modifier,
            onOpenExternalLink = onOpenExternalLink,
            hazeState = activeHazeState,
            topContentPadding = topContentPadding,
            chatEnabled = chatEnabled,
            connected = connected,
        )
    }
}

@Composable
private fun TranscriptContent(
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    modifier: Modifier,
    onOpenExternalLink: (String) -> Unit,
    hazeState: HazeState,
    topContentPadding: Dp,
    chatEnabled: Boolean,
    connected: Boolean = true,
) {
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val colors = LocalFabrikColors.current
    val ui = transcriptUiState(thread)
    var pinned by remember { mutableStateOf(true) }
    var selectedArtifact by remember { mutableStateOf<CanvasChatArtifact?>(null) }

    // Only direct drags dismiss the IME. Streaming and jump-to-latest also scroll this list.
    val keyboard = LocalSoftwareKeyboardController.current
    LaunchedEffect(listState, keyboard) {
        listState.interactionSource.interactions.collect { interaction ->
            if (interaction is DragInteraction.Start) keyboard?.hide()
        }
    }

    // Follow measured layout changes, including wrapped tokens, loaded renders and IME resizing.
    // The final spacer lets scrollToItem reach the bottom even for a viewport-tall reply.
    LaunchedEffect(listState) {
        snapshotFlow {
            Triple(listState.isScrollInProgress, listState.canScrollForward, listState.layoutInfo.totalItemsCount)
        }
            .collect { (scrolling, moreBelow, count) ->
                when {
                    !moreBelow -> pinned = true
                    scrolling -> pinned = false
                    pinned && count > 0 -> listState.scrollToItem(count - 1)
                }
            }
    }
    Box(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            state = listState,
            modifier = Modifier
                .fillMaxSize()
                .hazeSource(state = hazeState)
                .background(colors.bgBase),
            contentPadding = PaddingValues(
                start = 20.dp,
                end = 20.dp,
                top = topContentPadding,
                bottom = 0.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(24.dp),
        ) {
            transcriptItems(
                thread = thread,
                ui = ui,
                actions = actions,
                onOpenExternalLink = onOpenExternalLink,
                chatEnabled = chatEnabled && thread.canSubmitPrompt(),
                connected = connected,
                onOpenArtifact = { selectedArtifact = it },
            )
            if (!ui.showEmpty) item(key = "transcript-end") { Box(Modifier.size(1.dp)) }
        }
        AnimatedVisibility(
            visible = !pinned,
            enter = fadeIn(tween(160)) + slideInVertically(tween(180)) { height -> height / 2 },
            exit = fadeOut(tween(120)) + slideOutVertically(tween(160)) { height -> height / 2 },
            modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = 12.dp),
        ) {
            JumpToLatestPill(
                streaming = ui.streaming && connected,
                hazeState = hazeState,
                onClick = {
                    pinned = true
                    scope.launch {
                        val end = listState.layoutInfo.totalItemsCount - 1
                        if (end >= 0) listState.scrollToItem(end)
                    }
                },
            )
        }
    }
    selectedArtifact?.let { artifact ->
        ArtifactViewerSheet(
            artifact = artifact,
            loadText = actions.onReadArtifact,
            loadBinary = actions.onReadArtifactBinary,
            onDismiss = { selectedArtifact = null },
            onOpenExternalLink = onOpenExternalLink,
        )
    }
}

private data class TurnRenderContext(
    val sessionId: String,
    val actions: ChatWorkspaceActions,
    val chatEnabled: Boolean,
    val connected: Boolean,
    val onOpenArtifact: (CanvasChatArtifact) -> Unit,
    val onOpenExternalLink: (String) -> Unit,
)

private fun LazyListScope.transcriptItems(
    thread: ThreadState,
    ui: TranscriptUiState,
    actions: ChatWorkspaceActions,
    onOpenExternalLink: (String) -> Unit,
    chatEnabled: Boolean,
    connected: Boolean,
    onOpenArtifact: (CanvasChatArtifact) -> Unit,
) {
    val context = TurnRenderContext(
        sessionId = thread.session.id,
        actions = actions,
        chatEnabled = chatEnabled,
        connected = connected,
        onOpenArtifact = onOpenArtifact,
        onOpenExternalLink = onOpenExternalLink,
    )
    if (thread.canLoadMore) {
        item(key = "load-older") {
            LoadOlderRow(loading = thread.isLoadingHistory, onLoadOlder = actions.onLoadOlder)
        }
    }
    val latestAssistantId = thread.messages
        .lastOrNull { !it.role.equals("user", ignoreCase = true) }
        ?.id
    val hasLive = ui.live != null
    items(thread.messages, key = { message -> messageKey(message) }) { message ->
        val artifacts = thread.artifacts.filter { artifact ->
            artifact.messageId.isNotBlank() && artifact.messageId == message.id
        }
        if (message.role.equals("user", ignoreCase = true)) {
            UserMessageRow(message = message, artifacts = artifacts, context = context)
        } else {
            PersistedAssistantRow(
                message = message,
                artifacts = artifacts,
                context = context,
                showSuggestedActions = !hasLive && message.id == latestAssistantId,
            )
        }
    }
    val live = ui.live
    if (live != null) {
        item(key = "live-turn") {
            LiveAssistantRow(turn = live, context = context)
        }
    }
    val sessionArtifacts = thread.artifacts.filter { it.messageId.isBlank() }
    if (sessionArtifacts.isNotEmpty()) {
        item(key = "session-artifacts") {
            TurnArtifactsCard(
                artifacts = sessionArtifacts,
                messageId = null,
                onOpenArtifact = context.onOpenArtifact,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    val liveError = ui.liveError
    if (liveError != null) {
        item(key = "live-error") {
            ChatBanner(
                message = liveError,
                title = "Turn error",
                tone = StatusTone.DANGER,
                icon = Icons.Rounded.ErrorOutline,
            )
        }
    }
    val threadError = ui.threadError
    if (threadError != null) {
        item(key = "thread-error") {
            ChatBanner(
                message = threadError,
                title = "Something went wrong",
                tone = StatusTone.DANGER,
                icon = Icons.Rounded.ErrorOutline,
                actionLabel = "Dismiss",
                onAction = { actions.onDismissError(thread.session.id) },
            )
        }
    }
    if (ui.showLoading) {
        item(key = "loading") { TranscriptLoading() }
    } else if (ui.showEmpty) {
        item(key = "empty") {
            TranscriptEmptyHero(
                title = deriveThreadTitle(thread.session),
                showPrompts = chatEnabled && thread.draft.isBlank(),
                onQuickPrompt = { prompt ->
                    actions.onDraftChange(prompt)
                    actions.onSend()
                },
                modifier = Modifier.fillParentMaxSize(),
            )
        }
    }
}

private data class TranscriptUiState(
    val live: LiveTurnState?,
    val liveError: String?,
    val threadError: String?,
    val showLoading: Boolean,
    val showEmpty: Boolean,
    val streaming: Boolean,
)

private fun transcriptUiState(thread: ThreadState): TranscriptUiState {
    val live = thread.liveTurn
    val liveError = live?.inlineError?.takeIf { it.isNotBlank() }
    val threadError = thread.errorBanner?.takeIf { it.isNotBlank() }
    val showLoading = isTranscriptLoading(thread, live, liveError, threadError)
    val showEmpty = isTranscriptEmpty(thread, live, liveError, threadError, showLoading)
    return TranscriptUiState(
        live = live,
        liveError = liveError,
        threadError = threadError,
        showLoading = showLoading,
        showEmpty = showEmpty,
        streaming = live != null && !live.isDone,
    )
}

private fun isTranscriptLoading(
    thread: ThreadState,
    live: LiveTurnState?,
    liveError: String?,
    threadError: String?,
): Boolean = thread.isLoadingHistory &&
    thread.messages.isEmpty() &&
    live == null &&
    liveError == null &&
    threadError == null

private fun isTranscriptEmpty(
    thread: ThreadState,
    live: LiveTurnState?,
    liveError: String?,
    threadError: String?,
    showLoading: Boolean,
): Boolean = !showLoading &&
    thread.messages.isEmpty() &&
    live == null &&
    liveError == null &&
    threadError == null &&
    thread.artifacts.none { it.messageId.isBlank() }

@Composable
private fun UserMessageRow(
    message: ChatMessage,
    artifacts: List<CanvasChatArtifact>,
    context: TurnRenderContext,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val clipboard = LocalClipboard.current
    val scope = rememberCoroutineScope()
    val copyMessage = {
        haptics.longPress()
        scope.launch {
            clipboard.setClipEntry(ClipEntry(ClipData.newPlainText("fabrik-message", message.body)))
        }
    }
    val bubbleShape = RoundedCornerShape(
        topStart = 22.dp,
        topEnd = 22.dp,
        bottomEnd = 8.dp,
        bottomStart = 22.dp,
    )
    val bubbleColor = colors.accentSubtle
    Column(modifier = Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
            val maxBubbleWidth = maxWidth * USER_BUBBLE_MAX_FRACTION
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                Surface(
                    modifier = Modifier
                        .widthIn(max = maxBubbleWidth)
                        .semantics {
                            onLongClick("Copy message") {
                                copyMessage()
                                true
                            }
                        },
                    shape = bubbleShape,
                    color = bubbleColor,
                    border = BorderStroke(1.dp, colors.accentBorder),
                    tonalElevation = 0.dp,
                    shadowElevation = 0.dp,
                ) {
                    Box {
                        // Only the exposed margin receives this gesture. Selection owns the text.
                        Box(
                            Modifier.matchParentSize().pointerInput(message.body) {
                                detectTapGestures(onLongPress = { copyMessage() })
                            },
                        )
                        Box(Modifier.padding(horizontal = 16.dp, vertical = 12.dp)) {
                            SelectionContainer {
                                Text(
                                    text = message.body,
                                    style = FabrikTextStyles.Body,
                                    color = colors.textFg,
                                )
                            }
                        }
                    }
                }
            }
        }
        if (artifacts.isNotEmpty()) {
            TurnArtifactsCard(
                artifacts = artifacts,
                messageId = message.id,
                onOpenArtifact = context.onOpenArtifact,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun PersistedAssistantRow(
    message: ChatMessage,
    artifacts: List<CanvasChatArtifact>,
    context: TurnRenderContext,
    showSuggestedActions: Boolean,
) {
    val parts = remember(message) { parseAssistantActivity(message) }
    val uiParts = AssistantPartsUi(
        thinking = parts.thinking,
        toolSteps = parts.toolSteps,
        todos = parts.todos,
        body = parts.body,
        htmlRenders = parts.htmlRenders,
        suggestedActions = parts.suggestedActions,
        compaction = parts.compaction,
    )
    Column(modifier = Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        AssistantPartsColumn(
            parts = uiParts,
            context = context,
            streaming = false,
            showSuggestedActions = showSuggestedActions,
        )
        if (artifacts.isNotEmpty()) {
            TurnArtifactsCard(
                artifacts = artifacts,
                messageId = message.id,
                onOpenArtifact = context.onOpenArtifact,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun LiveAssistantRow(
    turn: LiveTurnState,
    context: TurnRenderContext,
) {
    val colors = LocalFabrikColors.current
    val uiParts = AssistantPartsUi(
        thinking = turn.thinkingText,
        toolSteps = turn.toolSteps,
        todos = turn.todos,
        body = turn.streamingText,
        htmlRenders = turn.htmlRenders,
        suggestedActions = turn.suggestedActions,
        compaction = turn.compaction,
    )
    Column(modifier = Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        AssistantPartsColumn(
            parts = uiParts,
            context = context,
            streaming = !turn.isDone && context.connected,
            showSuggestedActions = true,
        )
        if (!turn.isDone) {
            Row(
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }
                    .clip(CircleShape)
                    .background(colors.accentSubtle)
                    .padding(horizontal = 12.dp, vertical = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                FabrikConnectionDot(tone = StatusTone.INFO, pulsing = context.connected, size = 8.dp)
                Text(
                    text = when {
                        !context.connected -> "Waiting for connection"
                        turn.streamingText.isNotBlank() -> "Generating…"
                        turn.thinkingText.isNotBlank() -> "Thinking…"
                        else -> "Working…"
                    },
                    style = FabrikTextStyles.Meta,
                    color = colors.accentText,
                )
            }
        }
    }
}

private data class AssistantPartsUi(
    val thinking: String,
    val toolSteps: List<ToolStepState>,
    val todos: List<TodoItem>,
    val body: String,
    val htmlRenders: List<HTMLRenderRef>,
    val suggestedActions: List<SuggestedAction>,
    val compaction: CompactionNotice?,
)

@Composable
private fun AssistantPartsColumn(
    parts: AssistantPartsUi,
    context: TurnRenderContext,
    streaming: Boolean,
    showSuggestedActions: Boolean,
) {
    if (parts.thinking.isNotBlank()) {
        ThinkingBlock(thinking = parts.thinking, streaming = streaming)
    }
    if (parts.toolSteps.isNotEmpty()) {
        ToolCallsTimeline(steps = parts.toolSteps)
    }
    if (parts.todos.isNotEmpty()) {
        TodosStrip(todos = parts.todos)
    }
    parts.compaction?.let { notice ->
        CompactionDivider(notice = notice, modifier = Modifier.fillMaxWidth())
    }
    parts.htmlRenders.forEach { ref ->
        key("html-render-${ref.id}") {
            HtmlRenderCard(
                sessionId = context.sessionId,
                renderRef = ref,
                loadRender = context.actions.onReadHtmlRender,
                onOpenExternalLink = context.onOpenExternalLink,
                chatEnabled = context.chatEnabled,
                onDraft = context.actions.onDraftChange,
                onSend = { prompt ->
                    context.actions.onDraftChange(prompt)
                    context.actions.onSend()
                },
            )
        }
    }
    val stripped = remember(parts.body) { stripSuggestedActionFences(parts.body) }
    val cleanBody = stripped.cleanMarkdown
    if (cleanBody.isNotBlank()) {
        FabrikMarkdownText(
            markdown = cleanBody,
            modifier = Modifier.fillMaxWidth(),
            onLinkClick = context.onOpenExternalLink,
            mermaidRenderer = { code ->
                MermaidWebViewCard(
                    mermaidCode = code,
                    onOpenExternalLink = context.onOpenExternalLink,
                )
            },
        )
    }
    if (showSuggestedActions) {
        val actionsList = remember(parts.suggestedActions, stripped.extractedActions) {
            mergeSuggestedActions(parts.suggestedActions, stripped.extractedActions)
        }
        SuggestedActionChips(
            actions = actionsList,
            onSend = { action ->
                context.actions.onDraftChange(action.prompt)
                context.actions.onSend()
            },
            onDraft = { action -> context.actions.onDraftChange(action.prompt) },
            modifier = Modifier.fillMaxWidth(),
            enabled = context.chatEnabled,
        )
    }
}

@Composable
private fun ThinkingBlock(thinking: String, streaming: Boolean) {
    val colors = LocalFabrikColors.current
    val breathingAlpha = if (streaming) {
        val transition = rememberInfiniteTransition(label = "fabrik-thinking-breathe")
        val alpha by transition.animateFloat(
            initialValue = 0.55f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(
                animation = tween(durationMillis = 900),
                repeatMode = RepeatMode.Reverse,
            ),
            label = "fabrik-thinking-alpha",
        )
        alpha
    } else {
        1f
    }
    FabrikCollapsibleRow(
        title = if (streaming) "Thinking…" else "Thinking",
        leadingIcon = Icons.Rounded.Psychology,
        subtitle = "Tap to view reasoning",
        compact = true,
        modifier = Modifier.graphicsLayer { alpha = breathingAlpha },
    ) {
        Text(
            text = thinking,
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
    }
}

@Composable
private fun TodosStrip(todos: List<TodoItem>) {
    val colors = LocalFabrikColors.current
    val doneCount = todos.count { isTodoDone(it) }
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(colors.bgSunken)
            .padding(horizontal = 12.dp, vertical = 10.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(
                    imageVector = Icons.Rounded.TaskAlt,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(16.dp),
                )
                Text(text = "Todos", style = FabrikTextStyles.Label, color = colors.textMuted)
                Text(
                    text = "$doneCount/${todos.size}",
                    style = FabrikTextStyles.CodeTabular.copy(fontSize = 11.sp, lineHeight = 14.sp),
                    color = colors.textMuted,
                )
            }
            todos.forEach { todo -> TodoRow(todo) }
        }
    }
}

@Composable
private fun TodoRow(todo: TodoItem) {
    val colors = LocalFabrikColors.current
    val done = isTodoDone(todo)
    val active = todo.status.lowercase() in ACTIVE_TODO_STATUSES
    val icon = when {
        todo.cancelled -> Icons.Rounded.Cancel
        done -> Icons.Rounded.CheckCircle
        else -> Icons.Rounded.RadioButtonUnchecked
    }
    val tint = when {
        todo.cancelled -> colors.textPlaceholder
        done -> colors.successStatus.fg
        active -> colors.accentText
        else -> colors.textMuted
    }
    Row(
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = tint,
            modifier = Modifier.size(16.dp),
        )
        Text(
            text = todo.content,
            style = FabrikTextStyles.Body,
            color = if (done) colors.textMuted else colors.textFg,
            textDecoration = if (done) TextDecoration.LineThrough else null,
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun LoadOlderRow(loading: Boolean, onLoadOlder: () -> Unit) {
    val colors = LocalFabrikColors.current
    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
        if (loading) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                CircularProgressIndicator(
                    color = colors.accent,
                    modifier = Modifier.size(16.dp),
                    strokeWidth = 2.dp,
                )
                Text(text = "Loading older messages…", style = FabrikTextStyles.Meta, color = colors.textMuted)
            }
        } else {
            ChatActionButton(
                label = "Load older messages",
                onClick = onLoadOlder,
                style = ChatButtonStyle.SECONDARY,
            )
        }
    }
}

@Composable
private fun JumpToLatestPill(
    streaming: Boolean,
    hazeState: HazeState,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Row(
        modifier = Modifier
            .heightIn(min = 48.dp)
            .fabrikGlass(CircleShape, hazeState = hazeState)
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .padding(horizontal = 14.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.ArrowDownward,
            contentDescription = null,
            tint = colors.accentText,
            modifier = Modifier.size(18.dp),
        )
        Text(text = "Jump to latest", style = FabrikTextStyles.BodyStrong, color = colors.textFg)
        if (streaming) {
            FabrikConnectionDot(tone = StatusTone.INFO, pulsing = true, size = 8.dp)
        }
    }
}

@Composable
private fun TranscriptLoading() {
    val colors = LocalFabrikColors.current
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        CircularProgressIndicator(color = colors.accent, modifier = Modifier.size(26.dp), strokeWidth = 2.dp)
        Text(text = "Loading thread…", style = FabrikTextStyles.Meta, color = colors.textMuted)
    }
}

private fun isTodoDone(todo: TodoItem): Boolean =
    todo.cancelled || todo.status.lowercase() in DONE_TODO_STATUSES

private fun messageKey(message: ChatMessage): String =
    "msg-${message.id.ifBlank { message.hashCode().toString() }}"

private val DONE_TODO_STATUSES = setOf("completed", "complete", "done")
private val ACTIVE_TODO_STATUSES = setOf("in_progress", "in-progress", "active", "running")
private const val USER_BUBBLE_MAX_FRACTION = 0.84f
