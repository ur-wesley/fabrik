package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.SmartToy
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.designsystem.components.FabrikEmptyState
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.components.FabrikGlassDialog
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.feature.chat.viewmodel.ACCESS_MODE_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiCoordinator
import io.w4y.fabrik.feature.chat.viewmodel.ChatUiExtras
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.NewChatRequest
import io.w4y.fabrik.feature.chat.viewmodel.THINKING_LEVEL_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.accessModeDescription
import io.w4y.fabrik.feature.chat.viewmodel.accessModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import io.w4y.fabrik.feature.chat.viewmodel.repoBasename
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelDescription
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelLabel

/** Hosts every sheet and dialog driven by [ChatUiExtras]. */
@Composable
fun ChatWorkspaceDialogs(
    state: ChatWorkspaceState,
    session: ACPSession?,
    extras: ChatUiExtras,
    coordinator: ChatUiCoordinator,
    actions: ChatWorkspaceActions,
) {
    if (extras.showModelPicker) {
        ModelPickerSheet(
            state = state,
            currentSession = session,
            onDismiss = coordinator::closeModelPicker,
            onSelect = { provider, model ->
                actions.onSetProvider(provider, model)
                coordinator.closeModelPicker()
            },
            onLoadModels = actions.onLoadModels,
        )
    }
    if (extras.showThinkingPicker) {
        ThinkingPickerSheet(
            currentSession = session,
            onDismiss = coordinator::closeThinkingPicker,
            onSelect = { level ->
                actions.onSetThinking(level)
                coordinator.closeThinkingPicker()
            },
        )
    }
    if (extras.showAccessModePicker) {
        AccessModePickerSheet(
            currentSession = session,
            onDismiss = coordinator::closeAccessModePicker,
            onSelect = { mode ->
                actions.onSetAccessMode(mode)
                coordinator.closeAccessModePicker()
            },
        )
    }
    extras.renameDialogSession?.let { target ->
        RenameThreadDialog(
            session = target,
            onDismiss = coordinator::closeRename,
            onConfirm = { title ->
                actions.onRenameSession(target.id, title)
                coordinator.closeRename()
            },
        )
    }
    extras.deleteDialogSession?.let { target ->
        DeleteThreadConfirmDialog(
            session = target,
            onDismiss = coordinator::closeDelete,
            onConfirm = {
                actions.onDeleteSession(target.id)
                coordinator.closeDelete()
            },
        )
    }
    extras.newChatProjectRepo?.let { repoPath ->
        NewChatSheet(
            projectRepo = repoPath,
            state = state,
            onDismiss = coordinator::closeNewChat,
            onCreate = { request ->
                actions.onCreateNewChat(request)
                coordinator.closeNewChat()
            },
            onLoadModels = actions.onLoadModels,
        )
    }
}

/** Bottom sheet listing every provider and its models grouped by provider. */
@Composable
fun ModelPickerSheet(
    state: ChatWorkspaceState,
    currentSession: ACPSession?,
    onDismiss: () -> Unit,
    onSelect: (provider: String, model: String) -> Unit,
    onLoadModels: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    val groups = remember(state.providers, state.modelsByProvider) { collectModelGroups(state) }
    LaunchedEffect(Unit) {
        groups.filter { it.models.isEmpty() && it.provider.isNotBlank() }
            .forEach { group -> onLoadModels(group.provider) }
    }
    PickerSheet(title = "Choose model", onDismiss = onDismiss) {
        if (groups.isEmpty()) {
            FabrikEmptyState(
                title = "No providers",
                description = "Configure a provider on the desktop to choose a model.",
                icon = Icons.Rounded.SmartToy,
            )
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxWidth().heightIn(max = 420.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                groups.forEach { group ->
                    item(key = "provider-${group.provider}") {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            ChatSectionLabel(group.label, modifier = Modifier.weight(1f))
                            if (group.models.isEmpty()) {
                                ChatActionButton(
                                    label = "Load models",
                                    onClick = { onLoadModels(group.provider) },
                                    style = ChatButtonStyle.GHOST,
                                )
                            }
                        }
                    }
                    if (group.models.isEmpty()) {
                        item(key = "empty-${group.provider}") {
                            Text(
                                text = "No models loaded yet.",
                                style = FabrikTextStyles.Meta,
                                color = colors.textMuted,
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
                            )
                        }
                    } else {
                        items(group.models, key = { "model-${group.provider}-${it.id}" }) { model ->
                            val selected = currentSession?.provider == group.provider &&
                                currentSession.model == model.id
                            PickerOptionRow(
                                label = model.label.ifBlank { model.id },
                                description = model.id.takeIf { it != model.label },
                                selected = selected,
                                onClick = { onSelect(group.provider, model.id) },
                            )
                        }
                    }
                }
            }
        }
    }
}

/** Bottom sheet choosing a thinking level. */
@Composable
fun ThinkingPickerSheet(
    currentSession: ACPSession?,
    onDismiss: () -> Unit,
    onSelect: (String) -> Unit,
) {
    val selectedLevel = normalizeThinking(currentSession?.thinkingLevel)
    PickerSheet(title = "Thinking level", onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            THINKING_LEVEL_OPTIONS.forEach { level ->
                PickerOptionRow(
                    label = thinkingLevelLabel(level),
                    description = thinkingLevelDescription(level),
                    selected = level == selectedLevel,
                    onClick = { onSelect(level) },
                )
            }
        }
    }
}

/** Bottom sheet choosing the session access mode. */
@Composable
fun AccessModePickerSheet(
    currentSession: ACPSession?,
    onDismiss: () -> Unit,
    onSelect: (String) -> Unit,
) {
    val selectedMode = normalizeAccessMode(currentSession?.accessMode)
    PickerSheet(title = "Access mode", onDismiss = onDismiss) {
        Column(
            modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ACCESS_MODE_OPTIONS.forEach { mode ->
                PickerOptionRow(
                    label = accessModeLabel(mode),
                    description = accessModeDescription(mode),
                    selected = mode == selectedMode,
                    onClick = { onSelect(mode) },
                )
            }
        }
    }
}

/** Rename dialog for one thread. */
@Composable
fun RenameThreadDialog(
    session: ACPSession,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    var title by remember(session.id) { mutableStateOf(deriveThreadTitle(session)) }
    FabrikGlassDialog(onDismissRequest = onDismiss) {
        Text(text = "Rename thread", style = FabrikTextStyles.Title, color = colors.textFg)
        OutlinedTextField(
            value = title,
            onValueChange = { title = it },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
            placeholder = {
                Text(text = "Thread title", style = FabrikTextStyles.Body, color = colors.textPlaceholder)
            },
            textStyle = FabrikTextStyles.Body,
            shape = RoundedCornerShape(FabrikRadius.Card),
            colors = chatOutlinedTextFieldColors(),
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        ) {
            ChatActionButton(label = "Cancel", onClick = onDismiss, style = ChatButtonStyle.SECONDARY)
            ChatActionButton(
                label = "Save",
                onClick = { onConfirm(title.trim()) },
                enabled = title.isNotBlank(),
                style = ChatButtonStyle.PRIMARY,
            )
        }
    }
}

/** Destructive confirmation for deleting one thread. */
@Composable
fun DeleteThreadConfirmDialog(
    session: ACPSession,
    onDismiss: () -> Unit,
    onConfirm: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassDialog(onDismissRequest = onDismiss) {
        Text(text = "Delete thread?", style = FabrikTextStyles.Title, color = colors.textFg)
        Text(
            text = "\"${deriveThreadTitle(session)}\" will be closed and removed from your threads. " +
                "This cannot be undone.",
            style = FabrikTextStyles.Body,
            color = colors.textMuted,
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
        ) {
            ChatActionButton(label = "Cancel", onClick = onDismiss, style = ChatButtonStyle.SECONDARY)
            ChatActionButton(label = "Delete", onClick = onConfirm, style = ChatButtonStyle.DANGER)
        }
    }
}

/** Sheet creating a new chat in a project with provider, model, thinking and access choices. */
@Composable
fun NewChatSheet(
    projectRepo: String,
    state: ChatWorkspaceState,
    onDismiss: () -> Unit,
    onCreate: (NewChatRequest) -> Unit,
    onLoadModels: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    val providers = remember(state.providers) { state.providers.filter { it.provider.isNotBlank() } }
    val initialProvider = remember(providers) {
        providers.firstOrNull { it.enabled && it.installed } ?: providers.firstOrNull()
    }
    var selectedProvider by remember(providers) { mutableStateOf(initialProvider?.provider.orEmpty()) }
    var selectedModel by remember(providers) { mutableStateOf(defaultModelFor(initialProvider)) }
    var thinking by remember { mutableStateOf("auto") }
    var accessMode by remember { mutableStateOf("full") }
    val models = remember(state.modelsByProvider, state.providers, selectedProvider) {
        modelsForProvider(state, selectedProvider)
    }
    LaunchedEffect(selectedProvider) {
        if (selectedProvider.isNotBlank() && models.isEmpty()) onLoadModels(selectedProvider)
    }
    LaunchedEffect(models) {
        if (selectedModel.isBlank() && models.isNotEmpty()) selectedModel = models.first().id
    }
    val canStart = state.canChat && projectRepo.isNotBlank() &&
        selectedProvider.isNotBlank() && selectedModel.isNotBlank()
    PickerSheet(title = "New chat", onDismiss = onDismiss, displayTitle = true) {
        Text(
            text = repoBasename(projectRepo).ifBlank { projectRepo },
            style = FabrikTextStyles.BodyStrong,
            color = colors.accentText,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (providers.isEmpty()) {
            FabrikEmptyState(
                title = "No providers",
                description = "Configure a provider on the desktop first.",
                icon = Icons.Rounded.SmartToy,
            )
        } else {
            Column(
                modifier = Modifier.weight(1f, fill = false).fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                NewChatProviderModelSection(
                    providers = providers,
                    models = models,
                    selectedProvider = selectedProvider,
                    selectedModel = selectedModel,
                    onSelectProvider = { provider ->
                        selectedProvider = provider.provider
                        selectedModel = defaultModelFor(provider)
                    },
                    onSelectModel = { selectedModel = it },
                    onLoadModels = onLoadModels,
                )
                SetupLabel("Thinking")
                OptionChipRow(
                    options = THINKING_LEVEL_OPTIONS,
                    selected = thinking,
                    labelFor = ::thinkingLevelLabel,
                    onSelect = { thinking = it },
                )
                SetupLabel("Access")
                OptionChipRow(
                    options = ACCESS_MODE_OPTIONS,
                    selected = accessMode,
                    labelFor = ::accessModeLabel,
                    onSelect = { accessMode = it },
                )
            }
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ChatActionButton(
                label = "Cancel",
                onClick = onDismiss,
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.SECONDARY,
            )
            ChatActionButton(
                label = "Start chat",
                leadingIcon = Icons.Rounded.Add,
                onClick = {
                    onCreate(
                        NewChatRequest(
                            repoPath = projectRepo,
                            provider = selectedProvider,
                            model = selectedModel,
                            thinkingLevel = thinking,
                            accessMode = accessMode,
                        ),
                    )
                },
                modifier = Modifier.weight(1f),
                enabled = canStart,
                style = ChatButtonStyle.PRIMARY,
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NewChatProviderModelSection(
    providers: List<ProviderDiscovery>,
    models: List<ProviderModel>,
    selectedProvider: String,
    selectedModel: String,
    onSelectProvider: (ProviderDiscovery) -> Unit,
    onSelectModel: (String) -> Unit,
    onLoadModels: (String) -> Unit,
) {
    SetupLabel("Provider")
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        providers.forEach { provider ->
            ChatChoiceChip(
                label = provider.provider,
                selected = provider.provider == selectedProvider,
                showCheckWhenSelected = true,
                onClick = { onSelectProvider(provider) },
            )
        }
    }
    SetupLabel("Model")
    if (models.isEmpty()) {
        ChatActionButton(
            label = "Load models",
            onClick = { onLoadModels(selectedProvider) },
            enabled = selectedProvider.isNotBlank(),
            style = ChatButtonStyle.SECONDARY,
        )
    } else {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            models.forEach { model ->
                PickerOptionRow(
                    label = model.label.ifBlank { model.id },
                    description = model.id.takeIf { it != model.label },
                    selected = model.id == selectedModel,
                    onClick = { onSelectModel(model.id) },
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun OptionChipRow(
    options: List<String>,
    selected: String,
    labelFor: (String) -> String,
    onSelect: (String) -> Unit,
) {
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        options.forEach { option ->
            ChatChoiceChip(
                label = labelFor(option),
                selected = option == selected,
                showCheckWhenSelected = true,
                onClick = { onSelect(option) },
            )
        }
    }
}

@Composable
private fun SetupLabel(label: String) {
    Text(
        text = label.uppercase(),
        style = FabrikTextStyles.Eyebrow,
        color = LocalFabrikColors.current.textMuted,
        modifier = Modifier.padding(top = 10.dp, start = 4.dp),
    )
}

@Composable
private fun PickerSheet(
    title: String,
    onDismiss: () -> Unit,
    displayTitle: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    FabrikGlassBottomSheet(onDismissRequest = onDismiss) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp)
                .padding(top = 8.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                text = title,
                style = if (displayTitle) FabrikTextStyles.Display else FabrikTextStyles.Heading,
                color = colors.textFg,
            )
            content()
        }
    }
}

@Composable
private fun PickerOptionRow(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    description: String? = null,
    leadingIcon: ImageVector? = null,
) {
    val colors = LocalFabrikColors.current
    Surface(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).semantics { this.selected = selected },
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = if (selected) colors.accentSubtle else colors.bgCard,
        border = BorderStroke(1.dp, if (selected) colors.accentBorder else colors.borderLine),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp),
                )
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = label,
                    style = FabrikTextStyles.BodyStrong,
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                if (description != null) {
                    Text(text = description, style = FabrikTextStyles.Meta, color = colors.textMuted)
                }
            }
            if (selected) {
                Icon(
                    imageVector = Icons.Rounded.Check,
                    contentDescription = null,
                    tint = colors.accentText,
                    modifier = Modifier.size(20.dp),
                )
            }
        }
    }
}

private data class ModelGroup(
    val provider: String,
    val label: String,
    val models: List<ProviderModel>,
)

private fun collectModelGroups(state: ChatWorkspaceState): List<ModelGroup> {
    val names = (state.providers.map { it.provider } + state.modelsByProvider.keys)
        .filter { it.isNotBlank() }
        .distinct()
    return names.map { name ->
        ModelGroup(
            provider = name,
            label = name,
            models = modelsForProvider(state, name),
        )
    }
}

private fun modelsForProvider(state: ChatWorkspaceState, provider: String): List<ProviderModel> =
    state.modelsByProvider[provider].orEmpty()
        .ifEmpty { state.providers.firstOrNull { it.provider == provider }?.availableModels.orEmpty() }
        .distinctBy { it.id }

private fun defaultModelFor(provider: ProviderDiscovery?): String =
    provider?.defaultModel.orEmpty().ifBlank {
        provider?.availableModels?.firstOrNull()?.id.orEmpty()
    }

private fun normalizeThinking(raw: String?): String =
    raw?.trim()?.lowercase().orEmpty().ifEmpty { "auto" }

private fun normalizeAccessMode(raw: String?): String =
    raw?.trim()?.lowercase().orEmpty().ifEmpty { "ask" }
