package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AccountTree
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.Map
import androidx.compose.material.icons.rounded.MenuBook
import androidx.compose.material.icons.rounded.TableChart
import androidx.compose.material.icons.rounded.Widgets
import androidx.compose.ui.graphics.vector.ImageVector
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import java.util.Locale

internal fun artifactKindLabel(kind: String): String = when (kind.trim().lowercase(Locale.ROOT)) {
    "plan" -> "Plan"
    "walkthrough" -> "Walkthrough"
    "doc" -> "Doc"
    "diagram" -> "Diagram"
    "widget" -> "Widget"
    "media" -> "Media"
    "data" -> "Data"
    "file" -> "File"
    else -> kind.trim().ifEmpty { "File" }.replaceFirstChar { it.uppercase(Locale.ROOT) }
}

internal fun artifactKindTone(kind: String): StatusTone = when (kind.trim().lowercase(Locale.ROOT)) {
    "plan" -> StatusTone.INFO
    "walkthrough" -> StatusTone.SUCCESS
    "diagram", "widget", "media" -> StatusTone.PURPLE
    else -> StatusTone.NEUTRAL
}

internal fun artifactKindIcon(kind: String): ImageVector = when (kind.trim().lowercase(Locale.ROOT)) {
    "plan" -> Icons.Rounded.Description
    "walkthrough" -> Icons.Rounded.Map
    "doc" -> Icons.Rounded.MenuBook
    "diagram" -> Icons.Rounded.AccountTree
    "widget" -> Icons.Rounded.Widgets
    "media" -> Icons.Rounded.Image
    "data" -> Icons.Rounded.TableChart
    else -> Icons.Rounded.InsertDriveFile
}

internal fun artifactDisplayTitle(artifact: CanvasChatArtifact): String =
    artifact.title.trim().ifEmpty { artifact.path.trim().ifEmpty { "Artifact" } }

internal fun artifactDisplaySubtitle(artifact: CanvasChatArtifact): String {
    val summary = artifact.summary.trim()
    if (summary.isNotEmpty()) return summary
    val title = artifact.title.trim()
    val path = artifact.path.trim()
    return if (path.isNotEmpty() && path != title) path else ""
}

internal fun isSvgArtifact(artifact: CanvasChatArtifact, previewKind: String = ""): Boolean {
    if (previewKind.equals("svg", ignoreCase = true)) return true
    if (artifact.mimeType.equals("image/svg+xml", ignoreCase = true)) return true
    return artifact.path.trim().lowercase(Locale.ROOT).endsWith(".svg")
}

internal fun isImageArtifact(artifact: CanvasChatArtifact): Boolean {
    if (isSvgArtifact(artifact)) return false
    if (artifact.kind.equals("image", ignoreCase = true)) return true
    if (artifact.mimeType.trim().lowercase(Locale.ROOT).startsWith("image/")) return true
    val lowerPath = artifact.path.trim().lowercase(Locale.ROOT)
    return IMAGE_EXTENSIONS.any { lowerPath.endsWith(it) }
}

internal fun isMarkdownPreview(
    artifact: CanvasChatArtifact,
    previewKind: String,
    language: String,
): Boolean {
    if (previewKind.equals("markdown", ignoreCase = true)) return true
    if (language.equals("markdown", ignoreCase = true)) return true
    val kind = artifact.kind.trim().lowercase(Locale.ROOT)
    if (kind == "plan" || kind == "doc" || kind == "walkthrough") return true
    val lowerPath = artifact.path.trim().lowercase(Locale.ROOT)
    return lowerPath.endsWith(".md") || lowerPath.endsWith(".mdx")
}

internal fun isCsvPreview(artifact: CanvasChatArtifact, previewKind: String): Boolean {
    if (previewKind.equals("csv", ignoreCase = true) || previewKind.equals("tsv", ignoreCase = true)) return true
    val lowerPath = artifact.path.trim().lowercase(Locale.ROOT)
    return lowerPath.endsWith(".csv") || lowerPath.endsWith(".tsv")
}

private val IMAGE_EXTENSIONS = listOf(
    ".png",
    ".jpg",
    ".jpeg",
    ".webp",
    ".gif",
    ".bmp",
    ".heic",
    ".heif",
)
