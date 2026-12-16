package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.rounded.AutoAwesome
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.FabrikAppMark
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Centered luxury empty-thread hero with the Fabrik mark and one-tap starter prompts. */
@Composable
internal fun TranscriptEmptyHero(
    title: String,
    onQuickPrompt: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Column(
        modifier = modifier.padding(horizontal = 4.dp, vertical = 16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        FabrikAppMark(size = 56.dp)
        Text(
            text = title,
            style = FabrikTextStyles.Heading,
            color = colors.textFg,
            textAlign = TextAlign.Center,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(top = 16.dp),
        )
        Text(
            text = "Ask anything about this project, or start with a prompt.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 6.dp),
        )
        Column(
            modifier = Modifier.fillMaxWidth().padding(top = 20.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            QUICK_PROMPTS.forEach { prompt ->
                QuickPromptCard(
                    prompt = prompt,
                    onClick = {
                        haptics.tap()
                        onQuickPrompt(prompt)
                    },
                )
            }
        }
    }
}

@Composable
private fun QuickPromptCard(prompt: String, onClick: () -> Unit) {
    val colors = LocalFabrikColors.current
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 48.dp)
            .clip(shape)
            .background(colors.bgCard)
            .border(1.dp, colors.borderLineSubtle, shape)
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Icon(
            imageVector = Icons.Rounded.AutoAwesome,
            contentDescription = null,
            tint = colors.accentText,
            modifier = Modifier.size(16.dp),
        )
        Text(
            text = prompt,
            style = FabrikTextStyles.BodyStrong,
            color = colors.textFg,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Icon(
            imageVector = Icons.AutoMirrored.Rounded.ArrowForward,
            contentDescription = null,
            tint = colors.textMuted,
            modifier = Modifier.size(16.dp),
        )
    }
}

private val QUICK_PROMPTS = listOf(
    "Summarize recent changes",
    "Explain this codebase",
    "Help me plan a feature",
)
