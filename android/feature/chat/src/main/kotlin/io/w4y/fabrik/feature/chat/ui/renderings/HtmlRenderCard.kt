package io.w4y.fabrik.feature.chat.ui.renderings

import android.content.ClipData
import android.os.SystemClock
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Fullscreen
import androidx.compose.material.icons.rounded.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDialog
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.feature.chat.ui.ChatActionButton
import io.w4y.fabrik.feature.chat.ui.ChatButtonStyle
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Inline HTML page card: fetches the stored page (LRU-cached), renders it inside a locked-down
 * auto-resizing WebView with the Fabrik theme, and offers Source/Copy/Expand controls.
 */
@Suppress("LongMethod", "CyclomaticComplexMethod")
@Composable
fun HtmlRenderCard(
    sessionId: String,
    renderRef: HTMLRenderRef,
    loadRender: suspend (String, String) -> CanvasChatHTMLRender?,
    onOpenExternalLink: (String) -> Unit,
    onDraft: (String) -> Unit,
    onSend: (String) -> Unit,
    modifier: Modifier = Modifier,
    chatEnabled: Boolean = true,
) {
    val colors = LocalFabrikColors.current
    val initialHeight = if (renderRef.height > 0) renderRef.height else DEFAULT_HTML_HEIGHT
    val guard = remember(sessionId, renderRef.id) { FrameHeightGuard(initialHeight) }
    var height by remember(sessionId, renderRef.id) { mutableIntStateOf(guard.height) }
    var frozen by remember(sessionId, renderRef.id) { mutableStateOf(false) }
    var render by remember(sessionId, renderRef.id) {
        mutableStateOf(HtmlRenderCacheStore.cached(sessionId, renderRef.id))
    }
    var isLoading by remember(sessionId, renderRef.id) { mutableStateOf(render == null) }
    var failed by remember(sessionId, renderRef.id) { mutableStateOf(false) }
    var reloadToken by remember(sessionId, renderRef.id) { mutableIntStateOf(0) }
    var showSource by remember(sessionId, renderRef.id) { mutableStateOf(false) }
    var expanded by remember(sessionId, renderRef.id) { mutableStateOf(false) }
    var pendingSend by remember(sessionId, renderRef.id) { mutableStateOf<String?>(null) }
    var copied by remember(sessionId, renderRef.id) { mutableStateOf(false) }
    val clipboard = LocalClipboard.current
    val scope = rememberCoroutineScope()

    LaunchedEffect(sessionId, renderRef.id, reloadToken) {
        if (render != null) return@LaunchedEffect
        isLoading = true
        failed = false
        val loaded = HtmlRenderCacheStore.load(sessionId, renderRef.id, loadRender)
        if (loaded == null) {
            isLoading = false
            failed = true
        } else {
            render = loaded
            isLoading = false
        }
    }
    LaunchedEffect(copied) {
        if (copied) {
            delay(COPIED_FEEDBACK_MS)
            copied = false
        }
    }

    val html = render?.html.orEmpty()
    val title = render?.title?.trim().orEmpty().ifBlank {
        renderRef.title.trim().ifBlank { "Rendered page" }
    }
    val document = remember(html, colors) {
        if (html.isBlank()) null else buildHtmlFrameDocument(html, colors)
    }
    val handleEvent: (FrameBridgeEvent) -> Unit = { event ->
        when (event) {
            is FrameBridgeEvent.SizeChanged -> {
                height = guard.accept(event.height, SystemClock.uptimeMillis())
                frozen = guard.frozen
            }

            is FrameBridgeEvent.OpenLink -> {
                if (isSafeExternalHttpUrl(event.url)) onOpenExternalLink(event.url)
            }

            is FrameBridgeEvent.Message -> {
                if (chatEnabled) {
                    if (event.mode == "draft") onDraft(event.text) else pendingSend = event.text
                }
            }
        }
    }

    FabrikCard(
        modifier = modifier.fillMaxWidth(),
        contentPadding = PaddingValues(0.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 12.dp, end = 6.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.AutoAwesome,
                contentDescription = null,
                tint = colors.accent,
                modifier = Modifier.size(17.dp),
            )
            Text(
                text = title,
                style = FabrikTextStyles.Title.copy(fontSize = 13.5.sp),
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            HtmlFrameHeaderButton(
                label = if (showSource) "Visual" else "Source",
                active = showSource,
                onClick = { showSource = !showSource },
            )
            HtmlFrameIconButton(
                icon = if (copied) Icons.Rounded.Check else Icons.Rounded.ContentCopy,
                description = if (copied) "Copied source" else "Copy frame source",
                tint = if (copied) colors.successStatus.fg else colors.textMuted,
                onClick = {
                    if (html.isNotEmpty()) {
                        scope.launch {
                            clipboard.setClipEntry(
                                ClipEntry(ClipData.newPlainText("fabrik-html", html)),
                            )
                        }
                        copied = true
                    }
                },
            )
            HtmlFrameIconButton(
                icon = Icons.Rounded.Fullscreen,
                description = "Expand frame",
                onClick = { if (document != null) expanded = true },
            )
        }
        HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
        when {
            isLoading -> HtmlFrameLoadingRow()
            failed -> HtmlFrameErrorRow(onRetry = {
                render = null
                failed = false
                isLoading = true
                reloadToken += 1
            })

            render == null -> HtmlFrameLoadingRow()
            showSource -> FabrikCodeBlock(
                code = render?.html.orEmpty(),
                language = "html",
                embedded = true,
                modifier = Modifier.padding(8.dp),
            )

            else -> {
                if (chatEnabled) pendingSend?.let { prompt ->
                    HtmlFrameConfirmBanner(
                        prompt = prompt,
                        onCancel = { pendingSend = null },
                        onConfirm = {
                            pendingSend = null
                            onSend(prompt)
                        },
                    )
                }
                if (document != null) {
                    SandboxedFrameWebView(
                        document = document,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(height.dp),
                        onFrameEvent = handleEvent,
                        onOpenExternalLink = onOpenExternalLink,
                    )
                }
                if (frozen) {
                    Text(
                        text = "Frame stopped resizing",
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 5.dp),
                    )
                }
            }
        }
    }

    if (expanded && document != null) {
        FabrikGlassDialog(onDismissRequest = { expanded = false }) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Icon(
                    imageVector = Icons.Rounded.AutoAwesome,
                    contentDescription = null,
                    tint = colors.accent,
                    modifier = Modifier.size(18.dp),
                )
                Text(
                    text = title,
                    style = FabrikTextStyles.Heading.copy(fontSize = 16.sp),
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                HtmlFrameIconButton(
                    icon = Icons.Rounded.Close,
                    description = "Close expanded frame",
                    onClick = { expanded = false },
                )
            }
            HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
            SandboxedFrameWebView(
                document = document,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(EXPANDED_HEIGHT.dp),
                onFrameEvent = handleEvent,
                onOpenExternalLink = onOpenExternalLink,
            )
        }
    }
}

@Composable
private fun HtmlFrameLoadingRow() {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        CircularProgressIndicator(
            color = colors.accent,
            modifier = Modifier.size(16.dp),
            strokeWidth = 2.dp,
        )
        Text(text = "Loading visual…", style = FabrikTextStyles.Meta, color = colors.textMuted)
    }
}

@Composable
private fun HtmlFrameErrorRow(onRetry: () -> Unit) {
    val colors = LocalFabrikColors.current
    Column(
        modifier = Modifier.fillMaxWidth().padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = "Could not load this visual.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        ChatActionButton(
            label = "Retry",
            onClick = onRetry,
            style = ChatButtonStyle.SECONDARY,
        )
    }
}

@Composable
private fun HtmlFrameConfirmBanner(
    prompt: String,
    onCancel: () -> Unit,
    onConfirm: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val warning = colors.status(StatusTone.WARNING)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(warning.bg)
            .padding(horizontal = 12.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.Warning,
                contentDescription = null,
                tint = warning.fg,
                modifier = Modifier.size(16.dp),
            )
            Text(text = "Confirm chat send", style = FabrikTextStyles.BodyStrong, color = colors.textFg)
        }
        Text(text = prompt, style = FabrikTextStyles.Body, color = colors.textFg)
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        ) {
            ChatActionButton(label = "Cancel", onClick = onCancel, style = ChatButtonStyle.SECONDARY)
            ChatActionButton(label = "Confirm & Send", onClick = onConfirm, style = ChatButtonStyle.PRIMARY)
        }
    }
}

@Composable
private fun HtmlFrameHeaderButton(
    label: String,
    active: Boolean,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Control)
    Box(
        modifier = Modifier
            .clip(shape)
            .background(if (active) colors.accentSubtle else Color.Transparent)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 8.dp, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            style = FabrikTextStyles.Meta,
            color = if (active) colors.accentText else colors.textMuted,
        )
    }
}

@Composable
private fun HtmlFrameIconButton(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    onClick: () -> Unit,
    tint: Color? = null,
) {
    val colors = LocalFabrikColors.current
    Box(
        modifier = Modifier
            .size(36.dp)
            .clip(RoundedCornerShape(FabrikRadius.Control))
            .clickable(role = Role.Button, onClick = onClick)
            .semantics { contentDescription = description },
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = tint ?: colors.textMuted,
            modifier = Modifier.size(18.dp),
        )
    }
}

private const val DEFAULT_HTML_HEIGHT = 220
private const val EXPANDED_HEIGHT = 480
private const val COPIED_FEEDBACK_MS = 1600L
