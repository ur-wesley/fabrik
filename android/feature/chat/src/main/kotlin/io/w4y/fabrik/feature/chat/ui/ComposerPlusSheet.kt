package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.CallSplit
import androidx.compose.material.icons.rounded.AlternateEmail
import androidx.compose.material.icons.rounded.AttachFile
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Bottom sheet behind the composer `+` button with attachment and command shortcuts. */
@Composable
fun ComposerPlusSheet(
    onDismiss: () -> Unit,
    onAttachPhoto: () -> Unit,
    onAttachFile: () -> Unit,
    onSlashCommands: () -> Unit,
    onMention: () -> Unit,
    onDiscussTangent: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp)
                .padding(top = 8.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(text = "Add to message", style = FabrikTextStyles.Heading, color = colors.textFg)
            PlusMenuRow(
                icon = Icons.Rounded.Image,
                title = "Attach photo",
                subtitle = "Pick an image from your device",
                onClick = onAttachPhoto,
            )
            PlusMenuRow(
                icon = Icons.Rounded.AttachFile,
                title = "Attach file",
                subtitle = "Pick a document up to 10 MB",
                onClick = onAttachFile,
            )
            PlusMenuRow(
                icon = Icons.Rounded.Terminal,
                title = "Slash commands",
                subtitle = "Type / for workflow and session commands",
                onClick = onSlashCommands,
            )
            PlusMenuRow(
                icon = Icons.Rounded.AlternateEmail,
                title = "Mention file, subagent or MCP",
                subtitle = "Type @ to pull in context",
                onClick = onMention,
            )
            PlusMenuRow(
                icon = Icons.AutoMirrored.Rounded.CallSplit,
                title = "Spin up Discuss tangent",
                subtitle = "Fork this conversation with /tangent",
                onClick = onDiscussTangent,
            )
        }
    }
}

@Composable
private fun PlusMenuRow(
    icon: ImageVector,
    title: String,
    subtitle: String,
    onClick: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Surface(
        onClick = {
            haptics.tap()
            onClick()
        },
        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgCard,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Box(
                modifier = Modifier.size(36.dp).clip(CircleShape).background(colors.accentSubtle),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = icon,
                    contentDescription = null,
                    tint = colors.accentText,
                    modifier = Modifier.size(18.dp),
                )
            }
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(text = title, style = FabrikTextStyles.BodyStrong, color = colors.textFg)
                Text(text = subtitle, style = FabrikTextStyles.Meta, color = colors.textMuted)
            }
        }
    }
}
