package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.FabrikCard
import io.w4y.fabrik.core.designsystem.components.FabrikPillBadge
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.protocol.CanvasChatArtifact

/**
 * Compact artifact pills below a turn. When [messageId] is blank, session-level artifacts
 * (recorded without a message id) are shown instead.
 */
@Composable
fun TurnArtifactsCard(
    artifacts: List<CanvasChatArtifact>,
    messageId: String?,
    onOpenArtifact: (CanvasChatArtifact) -> Unit,
    modifier: Modifier = Modifier,
) {
    val visible = if (messageId.isNullOrBlank()) {
        artifacts.filter { it.messageId.isBlank() }
    } else {
        artifacts.filter { it.messageId == messageId }
    }
    if (visible.isEmpty()) return
    FabrikCard(
        modifier = modifier,
        contentPadding = PaddingValues(horizontal = 4.dp, vertical = 4.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            visible.forEach { artifact ->
                ArtifactPillRow(artifact = artifact, onClick = { onOpenArtifact(artifact) })
            }
        }
    }
}

@Composable
private fun ArtifactPillRow(
    artifact: CanvasChatArtifact,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    val shape = RoundedCornerShape(FabrikRadius.Control)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(shape)
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .padding(horizontal = 8.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = artifactKindIcon(artifact.kind),
            contentDescription = null,
            tint = colors.accent,
            modifier = Modifier.size(18.dp),
        )
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                text = artifactDisplayTitle(artifact),
                style = FabrikTextStyles.BodyStrong,
                color = colors.textFg,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            val subtitle = artifactDisplaySubtitle(artifact)
            if (subtitle.isNotEmpty()) {
                Text(
                    text = subtitle,
                    style = FabrikTextStyles.Code.copy(fontSize = 11.5.sp, lineHeight = 16.sp),
                    color = colors.textMuted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            ArtifactLabels(artifact)
        }
        Icon(
            imageVector = Icons.Rounded.ChevronRight,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(18.dp),
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ArtifactLabels(artifact: CanvasChatArtifact) {
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        val revision = if (artifact.revision > 0) "  ·  v${artifact.revision}" else ""
        Text(
            text = artifactKindLabel(artifact.kind) + revision,
            style = FabrikTextStyles.Label,
            color = LocalFabrikColors.current.accentText,
        )
        if (artifact.requestFeedback) {
            FabrikPillBadge(text = "Review", tone = StatusTone.WARNING)
        }
    }
}
