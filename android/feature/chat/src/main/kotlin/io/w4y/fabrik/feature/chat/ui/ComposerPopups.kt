package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Extension
import androidx.compose.material.icons.rounded.SmartToy
import androidx.compose.material.icons.rounded.Tag
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ComposerSlashCommand
import io.w4y.fabrik.feature.chat.viewmodel.MentionKind
import io.w4y.fabrik.feature.chat.viewmodel.MentionOption

/** Elevated card listing slash commands matching the draft, shown above the composer. */
@Composable
fun SlashCommandPopup(
    commands: List<ComposerSlashCommand>,
    onPick: (ComposerSlashCommand) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    PopupCard(modifier) {
        LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 220.dp)) {
            itemsIndexed(commands, key = { _, command -> command.id }) { index, command ->
                if (index > 0) HorizontalDivider(color = colors.borderLineSubtle)
                SlashCommandRow(command = command, onClick = { onPick(command) })
            }
        }
    }
}

/** Elevated card listing files, subagents, MCP servers and hints for the active mention. */
@Composable
fun MentionPopup(
    options: List<MentionOption>,
    loading: Boolean,
    onPick: (MentionOption) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    PopupCard(modifier) {
        if (options.isEmpty()) {
            Text(
                text = if (loading) "Searching…" else "No matches",
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
            )
        } else {
            LazyColumn(modifier = Modifier.fillMaxWidth().heightIn(max = 220.dp)) {
                itemsIndexed(options, key = { _, option -> option.id }) { index, option ->
                    if (index > 0) HorizontalDivider(color = colors.borderLineSubtle)
                    MentionRow(option = option, onClick = { onPick(option) })
                }
            }
        }
    }
}

@Composable
private fun PopupCard(modifier: Modifier, content: @Composable () -> Unit) {
    val colors = LocalFabrikColors.current
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgElevated,
        border = BorderStroke(1.dp, colors.borderLine),
        tonalElevation = 0.dp,
        shadowElevation = 8.dp,
        content = content,
    )
}

@Composable
private fun SlashCommandRow(command: ComposerSlashCommand, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .heightIn(min = 48.dp)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
            Text(
                text = command.usage,
                style = FabrikTextStyles.BodyStrong,
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = command.description,
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Text(
            text = command.category.uppercase(),
            style = FabrikTextStyles.Eyebrow,
            color = colors.textMuted,
            maxLines = 1,
        )
    }
}

@Composable
private fun MentionRow(option: MentionOption, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(role = Role.Button) {
                haptics.tap()
                onClick()
            }
            .heightIn(min = 48.dp)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = mentionKindIcon(option.kind),
            contentDescription = null,
            tint = colors.accentText,
            modifier = Modifier.size(16.dp),
        )
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
            Text(
                text = option.handle,
                style = FabrikTextStyles.BodyStrong,
                color = colors.textFg,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = "${option.title} · ${option.detail}",
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

private fun mentionKindIcon(kind: MentionKind): ImageVector = when (kind) {
    MentionKind.FILE -> Icons.Rounded.Description
    MentionKind.AGENT -> Icons.Rounded.SmartToy
    MentionKind.MCP -> Icons.Rounded.Extension
    MentionKind.HINT -> Icons.Rounded.Tag
}
