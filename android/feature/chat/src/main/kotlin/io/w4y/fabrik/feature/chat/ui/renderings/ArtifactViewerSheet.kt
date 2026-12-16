package io.w4y.fabrik.feature.chat.ui.renderings

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.SystemClock
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.FabrikPillBadge
import io.w4y.fabrik.core.designsystem.markdown.FabrikMarkdownText
import io.w4y.fabrik.core.designsystem.theme.FabrikColors
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import java.util.Base64

private sealed interface ArtifactLoadState {
    data object Loading : ArtifactLoadState
    data class Text(val file: RepoFileContent) : ArtifactLoadState
    data class Binary(val binary: RepoBinaryContent) : ArtifactLoadState
    data class Error(val message: String) : ArtifactLoadState
}

/** Frosted bottom-sheet viewer for one chat artifact (markdown, image, SVG, CSV, JSON/code). */
@Composable
fun ArtifactViewerSheet(
    artifact: CanvasChatArtifact,
    loadText: suspend (sessionId: String, artifactId: String) -> RepoFileContent?,
    loadBinary: suspend (sessionId: String, artifactId: String) -> RepoBinaryContent?,
    onDismiss: () -> Unit,
    onOpenExternalLink: (String) -> Unit = {},
) {
    val colors = LocalFabrikColors.current
    var state by remember(artifact.id) { mutableStateOf<ArtifactLoadState>(ArtifactLoadState.Loading) }
    LaunchedEffect(artifact.id, artifact.revision) {
        state = ArtifactLoadState.Loading
        state = loadArtifactState(artifact, loadText, loadBinary)
    }
    FabrikGlassBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp)
                .padding(top = 8.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            ArtifactSheetHeader(artifact = artifact, onDismiss = onDismiss)
            ArtifactMetaBadges(artifact)
            when (val current = state) {
                ArtifactLoadState.Loading -> ArtifactLoading()
                is ArtifactLoadState.Error -> Text(
                    text = current.message,
                    style = FabrikTextStyles.Body,
                    color = colors.textMuted,
                )

                is ArtifactLoadState.Text -> ArtifactTextContent(
                    artifact = artifact,
                    file = current.file,
                    colors = colors,
                    onOpenExternalLink = onOpenExternalLink,
                )

                is ArtifactLoadState.Binary -> ArtifactBinaryContent(
                    artifact = artifact,
                    binary = current.binary,
                    onOpenExternalLink = onOpenExternalLink,
                )
            }
        }
    }
}

private suspend fun loadArtifactState(
    artifact: CanvasChatArtifact,
    loadText: suspend (String, String) -> RepoFileContent?,
    loadBinary: suspend (String, String) -> RepoBinaryContent?,
): ArtifactLoadState {
    if (isImageArtifact(artifact)) {
        val binary = loadBinary(artifact.sessionId, artifact.id)
            ?: return ArtifactLoadState.Error("Unable to load image artifact")
        if (binary.tooLarge) return ArtifactLoadState.Error("Image is too large to preview")
        if (!binary.exists) return ArtifactLoadState.Error("Image file was not found")
        return ArtifactLoadState.Binary(binary)
    }
    val file = loadText(artifact.sessionId, artifact.id)
        ?: return ArtifactLoadState.Error("Unable to load artifact")
    if (!file.exists) return ArtifactLoadState.Error("File was not found")
    if (file.binary) return ArtifactLoadState.Error("This binary file has no inline preview")
    return ArtifactLoadState.Text(file)
}

@Composable
private fun ArtifactSheetHeader(
    artifact: CanvasChatArtifact,
    onDismiss: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = artifactKindIcon(artifact.kind),
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(20.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = artifactDisplayTitle(artifact),
                style = FabrikTextStyles.Heading,
                color = colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            val path = artifact.path.trim()
            if (path.isNotEmpty()) {
                Text(
                    text = path,
                    style = FabrikTextStyles.Code.copy(fontSize = 11.5.sp, lineHeight = 16.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        IconButton(onClick = onDismiss, modifier = Modifier.size(44.dp)) {
            Icon(
                imageVector = Icons.Rounded.Close,
                contentDescription = "Close artifact",
                tint = colors.textMuted,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}

@Composable
private fun ArtifactMetaBadges(artifact: CanvasChatArtifact) {
    Row(
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        FabrikPillBadge(text = artifactKindLabel(artifact.kind), tone = artifactKindTone(artifact.kind))
        FabrikPillBadge(text = "v${artifact.revision}", tone = StatusTone.NEUTRAL)
        if (artifact.scope.isNotBlank()) {
            FabrikPillBadge(text = artifact.scope, tone = StatusTone.NEUTRAL)
        }
        if (artifact.requestFeedback) {
            FabrikPillBadge(text = "Review", tone = StatusTone.WARNING)
        }
    }
}

@Composable
private fun ArtifactLoading() {
    val colors = LocalFabrikColors.current
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        modifier = Modifier.padding(vertical = 12.dp),
    ) {
        CircularProgressIndicator(color = colors.accent, modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
        Text(text = "Loading artifact…", style = FabrikTextStyles.Meta, color = colors.textMuted)
    }
}

@Composable
private fun ArtifactTextContent(
    artifact: CanvasChatArtifact,
    file: RepoFileContent,
    colors: FabrikColors,
    onOpenExternalLink: (String) -> Unit,
) {
    if (file.content.isEmpty()) {
        Text(
            text = "This artifact is empty.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        return
    }
    when {
        isMarkdownPreview(artifact, file.previewKind, file.language) -> {
            FabrikMarkdownText(
                markdown = file.content,
                modifier = Modifier.fillMaxWidth(),
                onLinkClick = onOpenExternalLink,
            )
        }

        isSvgArtifact(artifact, file.previewKind) -> SvgArtifactPreview(
            svg = file.content,
            colors = colors,
            onOpenExternalLink = onOpenExternalLink,
        )

        isCsvPreview(artifact, file.previewKind) -> DelimitedTablePreview(
            content = file.content,
            delimiter = artifactTableDelimiter(
                path = file.path.ifBlank { artifact.path },
                previewKind = file.previewKind,
            ),
        )

        else -> {
            FabrikCodeBlock(
                code = file.content,
                language = artifactCodeLanguage(artifact, file),
                embedded = true,
            )
            if (file.truncated) {
                Text(
                    text = "Preview truncated to the file size limit.",
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                )
            }
        }
    }
}

@Composable
private fun ArtifactBinaryContent(
    artifact: CanvasChatArtifact,
    binary: RepoBinaryContent,
    onOpenExternalLink: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    if (isSvgArtifact(artifact, binary.previewKind)) {
        val svg = decodeBase64Utf8(binary.dataBase64)
        if (svg == null) {
            Text(text = "Unable to decode image artifact.", style = FabrikTextStyles.Body, color = colors.textMuted)
        } else {
            SvgArtifactPreview(svg = svg, colors = colors, onOpenExternalLink = onOpenExternalLink)
        }
        return
    }
    val bitmap = remember(binary.dataBase64) { decodeBase64Bitmap(binary.dataBase64) }
    if (bitmap == null) {
        Text(
            text = "Unable to decode image artifact.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        return
    }
    PinchZoomImage(bitmap = bitmap, title = artifactDisplayTitle(artifact))
}

@Composable
private fun PinchZoomImage(
    bitmap: Bitmap,
    title: String,
) {
    val colors = LocalFabrikColors.current
    var scale by remember(bitmap) { mutableFloatStateOf(1f) }
    var offset by remember(bitmap) { mutableStateOf(Offset.Zero) }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 200.dp, max = 480.dp)
            .clip(RoundedCornerShape(FabrikRadius.Card))
            .background(colors.bgSunken)
            .pointerInput(bitmap) {
                detectTransformGestures { _, pan, zoom, _ ->
                    scale = (scale * zoom).coerceIn(1f, 6f)
                    offset = if (scale > 1f) offset + pan else Offset.Zero
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        Image(
            bitmap = bitmap.asImageBitmap(),
            contentDescription = title,
            contentScale = ContentScale.Fit,
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                    translationX = offset.x
                    translationY = offset.y
                },
        )
    }
}

@Composable
private fun SvgArtifactPreview(
    svg: String,
    colors: FabrikColors,
    onOpenExternalLink: (String) -> Unit,
) {
    val guard = remember(svg) { FrameHeightGuard(320) }
    var height by remember(svg) { mutableIntStateOf(320) }
    val document = remember(svg, colors) {
        val wrapper = "<style>html,body{overflow:hidden}" +
            "svg{max-width:100%;height:auto;display:block;margin:0 auto}</style>" + svg
        buildHtmlFrameDocument(wrapper, colors)
    }
    SandboxedFrameWebView(
        document = document,
        modifier = Modifier.fillMaxWidth().height(height.dp),
        onFrameEvent = { event ->
            if (event is FrameBridgeEvent.SizeChanged) {
                height = guard.accept(event.height, SystemClock.uptimeMillis()).coerceIn(160, 720)
            }
        },
        onOpenExternalLink = onOpenExternalLink,
    )
}

@Composable
private fun DelimitedTablePreview(
    content: String,
    delimiter: Char,
) {
    val colors = LocalFabrikColors.current
    val rows = remember(content, delimiter) { parseDelimitedTable(content, delimiter) }
    if (rows.isEmpty()) {
        Text(text = "Empty table.", style = FabrikTextStyles.Body, color = colors.textMuted)
        return
    }
    val columns = rows.maxOf { it.size }.coerceAtLeast(1)
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .border(BorderStroke(1.dp, colors.borderLine), shape)
            .horizontalScroll(rememberScrollState()),
    ) {
        Column {
            rows.forEachIndexed { rowIndex, row ->
                if (rowIndex > 0) {
                    HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
                }
                Row(
                    modifier = Modifier.background(
                        if (rowIndex == 0) colors.bgSunken else Color.Transparent,
                    ),
                ) {
                    for (column in 0 until columns) {
                        val cell = row.getOrNull(column).orEmpty()
                        val isLast = column == columns - 1
                        Box(
                            modifier = Modifier
                                .width(DELIMITED_CELL_WIDTH)
                                .drawBehind {
                                    if (!isLast) {
                                        drawLine(
                                            color = colors.borderLineSubtle,
                                            start = Offset(size.width, 0f),
                                            end = Offset(size.width, size.height),
                                            strokeWidth = 1.dp.toPx(),
                                        )
                                    }
                                }
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                        ) {
                            Text(
                                text = cell,
                                style = if (rowIndex == 0) {
                                    FabrikTextStyles.BodyStrong
                                } else {
                                    FabrikTextStyles.Code.copy(fontSize = 12.sp, lineHeight = 17.sp)
                                },
                                color = colors.textFg,
                                maxLines = 3,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun artifactCodeLanguage(artifact: CanvasChatArtifact, file: RepoFileContent): String {
    val language = file.language.trim()
    if (language.isNotEmpty()) return language
    val preview = file.previewKind.trim().lowercase()
    if (preview == "json" || preview == "jsonl") return "json"
    val path = file.path.ifBlank { artifact.path }.lowercase()
    return when {
        path.endsWith(".json") -> "json"
        path.endsWith(".yaml") || path.endsWith(".yml") -> "yaml"
        path.endsWith(".xml") -> "xml"
        path.endsWith(".tsv") -> "tsv"
        else -> "text"
    }
}

private fun decodeBase64Bitmap(encoded: String): Bitmap? {
    if (encoded.isBlank()) return null
    return try {
        val bytes = Base64.getDecoder().decode(encoded)
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
    } catch (_: IllegalArgumentException) {
        null
    }
}

private fun decodeBase64Utf8(encoded: String): String? {
    if (encoded.isBlank()) return null
    return try {
        String(Base64.getDecoder().decode(encoded), Charsets.UTF_8)
    } catch (_: IllegalArgumentException) {
        null
    }
}

private val DELIMITED_CELL_WIDTH = 140.dp
