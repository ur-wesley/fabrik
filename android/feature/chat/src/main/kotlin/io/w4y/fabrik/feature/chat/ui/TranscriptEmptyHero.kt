package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.FabrikWeave
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

@Composable
internal fun TranscriptEmptyHero(
    title: String,
    showPrompts: Boolean,
    onQuickPrompt: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Column(
        modifier = modifier.verticalScroll(rememberScrollState()).padding(horizontal = 4.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.Center,
    ) {
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterStart) {
            FabrikWeave(Modifier.fillMaxWidth().height(92.dp))
            Text("FABRIK", style = FabrikTextStyles.Eyebrow, color = colors.accentText)
        }
        Text(
            text = title,
            style = FabrikTextStyles.Display,
            color = colors.textFg,
            maxLines = 3,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = if (showPrompts) "Tap a prompt to send it, or write your own." else "No messages yet.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
            modifier = Modifier.padding(top = 8.dp, bottom = 22.dp),
        )
        if (showPrompts) {
            QUICK_PROMPTS.forEachIndexed { index, prompt ->
                HorizontalDivider(color = colors.borderLineSubtle)
                Row(
                    modifier = Modifier.fillMaxWidth()
                        .clickable(role = Role.Button, onClickLabel = "Send prompt") {
                            haptics.tap()
                            onQuickPrompt(prompt)
                        }
                        .heightIn(min = 60.dp)
                        .padding(vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    Text(
                        text = (index + 1).toString().padStart(2, '0'),
                        style = FabrikTextStyles.CodeTabular,
                        color = colors.accentText,
                        modifier = Modifier.clearAndSetSemantics {},
                    )
                    Text(prompt, Modifier.weight(1f), color = colors.textFg, style = FabrikTextStyles.BodyStrong)
                    Icon(
                        Icons.AutoMirrored.Rounded.ArrowForward,
                        contentDescription = null,
                        tint = colors.accentText,
                        modifier = Modifier.size(19.dp),
                    )
                }
            }
        }
    }
}

private val QUICK_PROMPTS = listOf(
    "Summarize recent changes",
    "Explain this codebase",
    "Help me plan a feature",
)
