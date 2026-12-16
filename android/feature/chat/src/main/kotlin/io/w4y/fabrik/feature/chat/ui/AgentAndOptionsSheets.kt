package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Compress
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.AGENT_MODE_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.ACCESS_MODE_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.accessModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.activeProviderModel
import io.w4y.fabrik.feature.chat.viewmodel.agentModeOption
import io.w4y.fabrik.feature.chat.viewmodel.contextUsagePercent
import io.w4y.fabrik.feature.chat.viewmodel.contextUsageTone
import io.w4y.fabrik.feature.chat.viewmodel.contextWindowFor
import io.w4y.fabrik.feature.chat.viewmodel.formatCostUsd
import io.w4y.fabrik.feature.chat.viewmodel.formatTokenCount
import io.w4y.fabrik.feature.chat.viewmodel.isAnswerOnlyDraft
import io.w4y.fabrik.feature.chat.viewmodel.toggleAnswerOnlyPrefix
import java.util.Locale

/** Bottom sheet choosing the session agent mode (Chat, Discuss, Plan, Build). */
@Composable
fun AgentPickerSheet(
    currentSession: ACPSession?,
    onDismiss: () -> Unit,
    onSelect: (String) -> Unit,
) {
    val selectedId = agentModeOption(currentSession?.agent.orEmpty())?.id
        ?: AGENT_MODE_OPTIONS.first().id
    FabrikPickerSheet(title = "Agent mode", onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            AGENT_MODE_OPTIONS.forEach { option ->
                FabrikPickerOptionRow(
                    label = option.label,
                    description = option.description,
                    selected = option.id == selectedId,
                    onClick = { onSelect(option.id) },
                )
            }
        }
    }
}

/** Bottom sheet combining permissions, answer-only, worktree and live context controls. */
@Composable
fun ComposerOptionsSheet(
    state: ChatWorkspaceState,
    thread: ThreadState,
    projectRepoPath: String,
    actions: ChatWorkspaceActions,
    onDismiss: () -> Unit,
) {
    val session = thread.session
    val activeModel = activeProviderModel(state, session.provider, session.model)
    val contextWindow = contextWindowFor(activeModel)
    val percent = contextUsagePercent(session.lastContextTokens, contextWindow)
    val normalizedAccess = session.accessMode.trim().lowercase(Locale.ROOT).ifBlank { "ask" }
    FabrikPickerSheet(title = "Composer options", onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            SetupLabel("Permissions")
            OptionChipRow(
                options = ACCESS_MODE_OPTIONS,
                selected = normalizedAccess,
                labelFor = ::accessModeLabel,
                onSelect = actions.onSetAccessMode,
            )
            ComposerToggleRow(
                title = "Answer only",
                subtitle = "Prefix the draft with /ask for an answer-only turn",
                checked = isAnswerOnlyDraft(thread.draft),
                onCheckedChange = { enabled ->
                    actions.onDraftChange(toggleAnswerOnlyPrefix(thread.draft, enabled))
                },
            )
            if (thread.messages.isEmpty() && projectRepoPath.isNotBlank()) {
                ComposerToggleRow(
                    title = "New worktree",
                    subtitle = "Create an isolated git worktree before the first turn",
                    checked = state.selectedPendingWorktree,
                    onCheckedChange = actions.onSetPendingWorktree,
                )
            }
            if (session.lastContextTokens > 0 || session.tokensIn > 0) {
                ContextWindowSection(
                    session = session,
                    contextWindow = contextWindow,
                    percent = percent,
                    onCompact = { actions.onCompactWithInstructions("") },
                )
            }
        }
    }
}

@Composable
private fun ComposerToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(FabrikRadius.Control))
            .toggleable(value = checked, role = Role.Switch, onValueChange = onCheckedChange)
            .heightIn(min = 56.dp)
            .padding(vertical = 6.dp, horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(text = title, style = FabrikTextStyles.BodyStrong, color = colors.textFg)
            Text(text = subtitle, style = FabrikTextStyles.Meta, color = colors.textMuted)
        }
        Switch(
            checked = checked,
            onCheckedChange = null,
            colors = SwitchDefaults.colors(
                checkedThumbColor = colors.onAccent,
                checkedTrackColor = colors.accent,
                checkedBorderColor = colors.accentBorder,
                uncheckedThumbColor = colors.textMuted,
                uncheckedTrackColor = colors.bgSunken,
                uncheckedBorderColor = colors.textMuted,
            ),
        )
    }
}

@Composable
private fun ContextWindowSection(
    session: ACPSession,
    contextWindow: Int,
    percent: Int,
    onCompact: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    val accent = colors.status(contextUsageTone(percent)).fg
    SetupLabel("Context window")
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = colors.bgCard,
        border = BorderStroke(1.dp, colors.borderLineSubtle),
        tonalElevation = 0.dp,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = "${formatTokenCount(session.lastContextTokens)} / " +
                        "${formatTokenCount(contextWindow)} tokens",
                    style = FabrikTextStyles.BodyStrong,
                    color = colors.textFg,
                    modifier = Modifier.weight(1f),
                )
                Text(text = "$percent%", style = FabrikTextStyles.BodyStrong, color = accent)
            }
            LinearProgressIndicator(
                progress = { percent / 100f },
                modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(3.dp)),
                color = accent,
                trackColor = colors.bgSunken,
            )
            Text(
                text = "In ${formatTokenCount(session.tokensIn)} · Out " +
                    "${formatTokenCount(session.tokensOut)} · ${formatCostUsd(session.costUsd)}",
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
            )
            ChatActionButton(
                label = "Compact now",
                leadingIcon = Icons.Rounded.Compress,
                onClick = onCompact,
                style = ChatButtonStyle.SECONDARY,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
