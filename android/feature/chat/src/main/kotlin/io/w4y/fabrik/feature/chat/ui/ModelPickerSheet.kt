package io.w4y.fabrik.feature.chat.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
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
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Psychology
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.SmartToy
import androidx.compose.material.icons.rounded.Star
import androidx.compose.material.icons.rounded.StarBorder
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.designsystem.components.FabrikEmptyState
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.AGENT_MODE_OPTIONS
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.effectiveThinkingLevels
import io.w4y.fabrik.core.protocol.filterAndRankModels
import io.w4y.fabrik.feature.chat.viewmodel.ACCESS_MODE_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.NewChatRequest
import io.w4y.fabrik.feature.chat.viewmodel.THINKING_LEVEL_OPTIONS
import io.w4y.fabrik.feature.chat.viewmodel.accessModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.activeProviderModel
import io.w4y.fabrik.feature.chat.viewmodel.agentModeLabel
import io.w4y.fabrik.feature.chat.viewmodel.agentModeOption
import io.w4y.fabrik.feature.chat.viewmodel.allPickerModels
import io.w4y.fabrik.feature.chat.viewmodel.favoritePickerCount
import io.w4y.fabrik.feature.chat.viewmodel.filterPickerModels
import io.w4y.fabrik.feature.chat.viewmodel.formatContextWindowBadge
import io.w4y.fabrik.feature.chat.viewmodel.modelSupportsReasoning
import io.w4y.fabrik.feature.chat.viewmodel.pickerModelsForProvider
import io.w4y.fabrik.feature.chat.viewmodel.pickerProviderTabs
import io.w4y.fabrik.feature.chat.viewmodel.repoBasename
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelDescription
import io.w4y.fabrik.feature.chat.viewmodel.thinkingLevelLabel
import io.w4y.fabrik.feature.chat.viewmodel.ModelPickerResult
import io.w4y.fabrik.feature.chat.viewmodel.ModelPickerScope
import io.w4y.fabrik.feature.chat.viewmodel.PickerModelEntry

/** Searchable model picker with provider filter tabs, favorites and reasoning indicators. */
@Composable
fun ModelPickerSheet(
    state: ChatWorkspaceState,
    currentSession: ACPSession?,
    favoriteModels: Set<String>,
    onToggleFavorite: (String) -> Unit,
    onDismiss: () -> Unit,
    onSelect: (provider: String, model: String) -> Unit,
    onLoadModels: (String) -> Unit,
) {
    val entries = remember(state.providers, state.modelsByProvider) { allPickerModels(state) }
    val tabs = remember(state.providers, state.modelsByProvider) { pickerProviderTabs(state) }
    var query by remember { mutableStateOf("") }
    var scope by remember { mutableStateOf<ModelPickerScope>(ModelPickerScope.All) }
    val result = remember(entries, scope, query, favoriteModels) {
        filterPickerModels(entries, scope, query, favoriteModels)
    }
    val favoritesCount = remember(entries, favoriteModels) { favoritePickerCount(entries, favoriteModels) }
    val emptyProviders = remember(state.providers, state.modelsByProvider) {
        tabs.filter { provider -> pickerModelsForProvider(state, provider).isEmpty() }
    }
    LaunchedEffect(emptyProviders) { emptyProviders.forEach(onLoadModels) }
    FabrikPickerSheet(title = "Choose model", onDismiss = onDismiss) {
        if (entries.isEmpty() && tabs.isEmpty()) {
            FabrikEmptyState(
                title = "No providers",
                description = "Configure a provider on the desktop to choose a model.",
                icon = Icons.Rounded.SmartToy,
            )
        } else {
            ModelSearchField(query = query, onQueryChange = { query = it })
            ModelFilterRow(
                tabs = tabs,
                scope = scope,
                favoritesCount = favoritesCount,
                onSelectScope = { scope = it },
            )
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "${result.shownCount} / ${result.totalCount}",
                    style = FabrikTextStyles.Meta,
                    color = LocalFabrikColors.current.textMuted,
                    modifier = Modifier.weight(1f),
                )
            }
            ModelPickerList(
                state = state,
                result = result,
                scope = scope,
                query = query,
                currentSession = currentSession,
                favoriteModels = favoriteModels,
                actions = ModelPickerCallbacks(
                    onSelect = onSelect,
                    onToggleFavorite = onToggleFavorite,
                    onLoadModels = onLoadModels,
                ),
            )
        }
    }
}

private data class ModelPickerCallbacks(
    val onSelect: (provider: String, model: String) -> Unit,
    val onToggleFavorite: (String) -> Unit,
    val onLoadModels: (String) -> Unit,
)

@Composable
private fun ModelPickerList(
    state: ChatWorkspaceState,
    result: ModelPickerResult,
    scope: ModelPickerScope,
    query: String,
    currentSession: ACPSession?,
    favoriteModels: Set<String>,
    actions: ModelPickerCallbacks,
) {
    val colors = LocalFabrikColors.current
    val scopeProvider = (scope as? ModelPickerScope.Provider)?.provider
    LazyColumn(
        modifier = Modifier.fillMaxWidth().heightIn(max = 380.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        if (result.entries.isEmpty()) {
            item(key = "empty") {
                if (scopeProvider != null && pickerModelsForProvider(state, scopeProvider).isEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = "No models loaded yet.",
                            style = FabrikTextStyles.Meta,
                            color = colors.textMuted,
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp),
                        )
                        ChatActionButton(
                            label = "Load models",
                            onClick = { actions.onLoadModels(scopeProvider) },
                            style = ChatButtonStyle.GHOST,
                        )
                    }
                } else {
                    Text(
                        text = if (query.isBlank()) {
                            "No models available."
                        } else {
                            "No models match \"$query\"."
                        },
                        style = FabrikTextStyles.Meta,
                        color = colors.textMuted,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                    )
                }
            }
        } else {
            items(result.entries, key = { "${it.provider}:${it.model.id}" }) { entry ->
                ModelPickerRow(
                    entry = entry,
                    selected = currentSession?.provider == entry.provider &&
                        currentSession.model == entry.model.id,
                    favorite = entry.favoriteKey in favoriteModels,
                    onSelect = { actions.onSelect(entry.provider, entry.model.id) },
                    onToggleFavorite = { actions.onToggleFavorite(entry.favoriteKey) },
                )
            }
        }
    }
}

@Composable
private fun ModelSearchField(query: String, onQueryChange: (String) -> Unit) {
    val colors = LocalFabrikColors.current
    OutlinedTextField(
        value = query,
        onValueChange = onQueryChange,
        modifier = Modifier.fillMaxWidth(),
        singleLine = true,
        placeholder = {
            Text(text = "Search models…", style = FabrikTextStyles.Body, color = colors.textPlaceholder)
        },
        leadingIcon = {
            Icon(
                imageVector = Icons.Rounded.Search,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(18.dp),
            )
        },
        trailingIcon = if (query.isNotEmpty()) {
            {
                IconButton(onClick = { onQueryChange("") }) {
                    Icon(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "Clear search",
                        tint = colors.textMuted,
                        modifier = Modifier.size(18.dp),
                    )
                }
            }
        } else {
            null
        },
        textStyle = FabrikTextStyles.Body,
        shape = RoundedCornerShape(FabrikRadius.Card),
        colors = chatOutlinedTextFieldColors(),
    )
}

@Composable
private fun ModelFilterRow(
    tabs: List<String>,
    scope: ModelPickerScope,
    favoritesCount: Int,
    onSelectScope: (ModelPickerScope) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ModelFilterChip(
            label = "All",
            selected = scope == ModelPickerScope.All,
            onClick = { onSelectScope(ModelPickerScope.All) },
        )
        ModelFilterChip(
            label = "Favorites",
            count = favoritesCount,
            selected = scope == ModelPickerScope.Favorites,
            leadingIcon = Icons.Rounded.Star,
            onClick = { onSelectScope(ModelPickerScope.Favorites) },
        )
        tabs.forEach { provider ->
            val tabScope = ModelPickerScope.Provider(provider)
            ModelFilterChip(
                label = provider,
                selected = scope == tabScope,
                onClick = { onSelectScope(tabScope) },
            )
        }
    }
}

@Composable
private fun ModelFilterChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    leadingIcon: ImageVector? = null,
    count: Int? = null,
) {
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    Surface(
        onClick = {
            haptics.tap()
            onClick()
        },
        modifier = Modifier.heightIn(min = 44.dp).semantics { this.selected = selected },
        shape = RoundedCornerShape(percent = 50),
        color = if (selected) colors.accentSubtle else colors.bgCard,
        contentColor = if (selected) colors.accentText else colors.textFg,
        border = BorderStroke(1.dp, if (selected) colors.accentBorder else colors.borderLine),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            if (leadingIcon != null) {
                Icon(
                    imageVector = leadingIcon,
                    contentDescription = null,
                    tint = if (selected) colors.accentText else colors.textMuted,
                    modifier = Modifier.size(14.dp),
                )
            }
            Text(
                text = label,
                style = FabrikTextStyles.Meta.copy(fontWeight = FontWeight.Medium),
                maxLines = 1,
            )
            if (count != null) {
                Text(
                    text = count.toString(),
                    style = FabrikTextStyles.Meta,
                    color = if (selected) colors.accentText else colors.textMuted,
                )
            }
        }
    }
}

@Composable
private fun ModelPickerRow(
    entry: PickerModelEntry,
    selected: Boolean,
    favorite: Boolean,
    onSelect: () -> Unit,
    onToggleFavorite: () -> Unit,
) {
    val colors = LocalFabrikColors.current
    Surface(
        onClick = onSelect,
        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp).semantics { this.selected = selected },
        shape = RoundedCornerShape(FabrikRadius.Card),
        color = if (selected) colors.accentSubtle else colors.bgCard,
        border = BorderStroke(1.dp, if (selected) colors.accentBorder else colors.borderLine),
        tonalElevation = 0.dp,
    ) {
        Row(
            modifier = Modifier.padding(start = 12.dp, end = 4.dp, top = 6.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = entry.model.label.ifBlank { entry.model.id },
                    style = FabrikTextStyles.BodyStrong,
                    color = colors.textFg,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                ModelMetaRow(entry.model)
            }
            if (selected) {
                Icon(
                    imageVector = Icons.Rounded.Check,
                    contentDescription = "Selected model",
                    tint = colors.accentText,
                    modifier = Modifier.size(18.dp),
                )
            }
            IconButton(onClick = onToggleFavorite) {
                Icon(
                    imageVector = if (favorite) Icons.Rounded.Star else Icons.Rounded.StarBorder,
                    contentDescription = if (favorite) "Unpin favorite model" else "Pin favorite model",
                    tint = if (favorite) colors.accentText else colors.textMuted,
                    modifier = Modifier.size(20.dp),
                )
            }
        }
    }
}

@Composable
private fun ModelMetaRow(model: ProviderModel) {
    val colors = LocalFabrikColors.current
    val family = model.familyLabel.ifBlank { model.id.takeIf { it != model.label }.orEmpty() }
    val contextBadge = formatContextWindowBadge(model.contextWindow)
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        if (family.isNotBlank()) {
            Text(
                text = family,
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false),
            )
        }
        if (contextBadge != null) {
            Surface(
                shape = RoundedCornerShape(6.dp),
                color = colors.bgSunken,
                tonalElevation = 0.dp,
            ) {
                Text(
                    text = contextBadge,
                    style = FabrikTextStyles.Meta.copy(fontSize = 11.sp),
                    color = colors.textMuted,
                    modifier = Modifier.padding(horizontal = 5.dp, vertical = 1.dp),
                )
            }
        }
        if (modelSupportsReasoning(model)) {
            Icon(
                imageVector = Icons.Rounded.Psychology,
                contentDescription = "Supports reasoning",
                tint = colors.textMuted,
                modifier = Modifier.size(14.dp),
            )
        }
    }
}

/** Bottom sheet choosing a thinking level from the active model's effective levels. */
@Composable
fun ThinkingPickerSheet(
    state: ChatWorkspaceState,
    currentSession: ACPSession?,
    onDismiss: () -> Unit,
    onSelect: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    val activeModel = currentSession?.let { activeProviderModel(state, it.provider, it.model) }
    val levels = remember(activeModel) { effectiveThinkingLevels(activeModel) }
    val selectedLevel = normalizeThinking(currentSession?.thinkingLevel)
    FabrikPickerSheet(title = "Thinking level", onDismiss = onDismiss) {
        if (levels.isEmpty()) {
            Text(
                text = "This model does not expose thinking levels.",
                style = FabrikTextStyles.Body,
                color = colors.textMuted,
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 8.dp),
            )
        } else {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                levels.forEach { level ->
                    FabrikPickerOptionRow(
                        label = thinkingLevelLabel(level),
                        description = thinkingLevelDescription(level),
                        selected = level == selectedLevel,
                        onClick = { onSelect(level) },
                    )
                }
            }
        }
    }
}

/** Sheet creating a new chat with provider, searchable model list, agent, thinking and access. */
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
    var agent by remember { mutableStateOf(AGENT_MODE_OPTIONS.first().id) }
    val models = remember(state.modelsByProvider, state.providers, selectedProvider) {
        providerModels(state, selectedProvider)
    }
    LaunchedEffect(selectedProvider) {
        if (selectedProvider.isNotBlank() && models.isEmpty()) onLoadModels(selectedProvider)
    }
    LaunchedEffect(models) {
        if (selectedModel.isBlank() && models.isNotEmpty()) selectedModel = models.first().id
    }
    val canStart = state.canChat && projectRepo.isNotBlank() &&
        selectedProvider.isNotBlank() && selectedModel.isNotBlank()
    FabrikPickerSheet(title = "New chat", onDismiss = onDismiss, displayTitle = true) {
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
                icon = Icons.Rounded.Add,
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
                NewChatOptionsSection(
                    agent = agent,
                    thinking = thinking,
                    accessMode = accessMode,
                    onSelectAgent = { agent = it },
                    onSelectThinking = { thinking = it },
                    onSelectAccess = { accessMode = it },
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
                            agent = agent,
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

@Composable
private fun NewChatOptionsSection(
    agent: String,
    thinking: String,
    accessMode: String,
    onSelectAgent: (String) -> Unit,
    onSelectThinking: (String) -> Unit,
    onSelectAccess: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    SetupLabel("Agent")
    OptionChipRow(
        options = AGENT_MODE_OPTIONS.map { it.id },
        selected = agent,
        labelFor = ::agentModeLabel,
        onSelect = onSelectAgent,
    )
    Text(
        text = (agentModeOption(agent) ?: AGENT_MODE_OPTIONS.first()).description,
        style = FabrikTextStyles.Meta,
        color = colors.textMuted,
        modifier = Modifier.padding(horizontal = 4.dp),
    )
    SetupLabel("Thinking")
    OptionChipRow(
        options = THINKING_LEVEL_OPTIONS,
        selected = thinking,
        labelFor = ::thinkingLevelLabel,
        onSelect = onSelectThinking,
    )
    SetupLabel("Access")
    OptionChipRow(
        options = ACCESS_MODE_OPTIONS,
        selected = accessMode,
        labelFor = ::accessModeLabel,
        onSelect = onSelectAccess,
    )
}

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
    val colors = LocalFabrikColors.current
    var query by remember { mutableStateOf("") }
    val filtered = remember(models, query) { filterAndRankModels(models, query) }
    SetupLabel("Provider")
    OptionChipRow(
        options = providers.map { it.provider },
        selected = selectedProvider,
        labelFor = { it },
        onSelect = { provider -> providers.firstOrNull { it.provider == provider }?.let(onSelectProvider) },
    )
    SetupLabel("Model")
    if (models.isEmpty()) {
        ChatActionButton(
            label = "Load models",
            onClick = { onLoadModels(selectedProvider) },
            enabled = selectedProvider.isNotBlank(),
            style = ChatButtonStyle.SECONDARY,
        )
    } else {
        ModelSearchField(query = query, onQueryChange = { query = it })
        if (filtered.isEmpty()) {
            Text(
                text = "No models match \"$query\".",
                style = FabrikTextStyles.Meta,
                color = colors.textMuted,
                modifier = Modifier.padding(horizontal = 4.dp, vertical = 4.dp),
            )
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                filtered.forEach { model ->
                    FabrikPickerOptionRow(
                        label = model.label.ifBlank { model.id },
                        description = model.id.takeIf { it != model.label },
                        selected = model.id == selectedModel,
                        onClick = { onSelectModel(model.id) },
                    )
                }
            }
        }
    }
}

private fun providerModels(state: ChatWorkspaceState, provider: String): List<ProviderModel> =
    pickerModelsForProvider(state, provider)

private fun defaultModelFor(provider: ProviderDiscovery?): String =
    provider?.defaultModel.orEmpty().ifBlank {
        provider?.availableModels?.firstOrNull()?.id.orEmpty()
    }

private fun normalizeThinking(raw: String?): String =
    raw?.trim()?.lowercase().orEmpty().ifEmpty { "auto" }
