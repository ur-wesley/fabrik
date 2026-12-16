package io.w4y.fabrik.feature.chat.ui.renderings

import android.os.SystemClock
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AccountTree
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/**
 * Sandboxed themed card for a completed Mermaid diagram. While offline, the document falls back
 * to showing the escaped diagram source inside the WebView, using the same visual frame.
 */
@Composable
fun MermaidWebViewCard(
    mermaidCode: String,
    modifier: Modifier = Modifier,
    onOpenExternalLink: (String) -> Unit = {},
) {
    val colors = LocalFabrikColors.current
    var showSource by remember(mermaidCode) { mutableStateOf(false) }
    val guard = remember(mermaidCode) { FrameHeightGuard(DEFAULT_DIAGRAM_HEIGHT) }
    var height by remember(mermaidCode) { mutableIntStateOf(DEFAULT_DIAGRAM_HEIGHT) }
    val document = remember(mermaidCode, colors) { buildMermaidHtmlDocument(mermaidCode, colors) }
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
                imageVector = Icons.Rounded.AccountTree,
                contentDescription = null,
                tint = colors.accent,
                modifier = Modifier.size(17.dp),
            )
            Text(
                text = "Diagram",
                style = FabrikTextStyles.Title.copy(fontSize = 13.5.sp),
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(FabrikRadius.Control))
                    .background(if (showSource) colors.accentSubtle else Color.Transparent)
                    .clickable(role = Role.Button) { showSource = !showSource }
                    .padding(horizontal = 8.dp, vertical = 6.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = if (showSource) "Diagram" else "Source",
                    style = FabrikTextStyles.Meta,
                    color = if (showSource) colors.accentText else colors.textMuted,
                )
            }
        }
        HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
        if (showSource) {
            FabrikCodeBlock(
                code = mermaidCode,
                language = "mermaid",
                embedded = true,
                modifier = Modifier.padding(8.dp),
            )
        } else {
            SandboxedFrameWebView(
                document = document,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(height.dp),
                onFrameEvent = { event ->
                    if (event is FrameBridgeEvent.SizeChanged) {
                        height = guard.accept(event.height, SystemClock.uptimeMillis())
                    }
                },
                onOpenExternalLink = onOpenExternalLink,
            )
        }
    }
}

private const val DEFAULT_DIAGRAM_HEIGHT = 300
