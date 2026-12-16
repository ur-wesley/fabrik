package io.w4y.fabrik.feature.chat.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.HelpOutline
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.designsystem.components.FabrikCodeBlock
import io.w4y.fabrik.core.designsystem.components.fabrikGlass
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.designsystem.theme.status
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.QuestionField
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.feature.chat.viewmodel.ChatWorkspaceActions
import io.w4y.fabrik.feature.chat.viewmodel.buildQuestionAnswerJson
import io.w4y.fabrik.feature.chat.viewmodel.hasQuestionChoices
import io.w4y.fabrik.feature.chat.viewmodel.isQuestionFieldMultiSelect
import io.w4y.fabrik.feature.chat.viewmodel.isQuestionFieldVisible
import io.w4y.fabrik.feature.chat.viewmodel.isQuestionReady

/** Renders every pending permission and question prompt for the active thread. */
@Composable
fun InteractivePromptSection(
    thread: ThreadState,
    actions: ChatWorkspaceActions,
    modifier: Modifier = Modifier,
) {
    val visible = thread.pendingPermissions.isNotEmpty() || thread.pendingQuestions.isNotEmpty()
    AnimatedVisibility(
        visible = visible,
        enter = expandVertically(animationSpec = tween(200)) + fadeIn(animationSpec = tween(180)),
        exit = shrinkVertically(animationSpec = tween(180)) + fadeOut(animationSpec = tween(120)),
        modifier = modifier.fillMaxWidth(),
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            thread.pendingPermissions.forEach { request ->
                key("permission-${request.id}") {
                    PermissionPromptCard(
                        request = request,
                        onReply = { decision -> actions.onReplyPermission(request.id, decision, "") },
                    )
                }
            }
            thread.pendingQuestions.forEach { question ->
                key("question-${question.id}") {
                    QuestionPromptCard(
                        question = question,
                        onSubmit = { answerJson -> actions.onReplyQuestion(question.id, answerJson) },
                        onDismiss = { actions.onRejectQuestion(question.id) },
                    )
                }
            }
        }
    }
}

/** Elevated frosted prompt surface with a subtle status top accent bar. */
@Composable
private fun PromptSurface(
    tone: StatusTone,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(tone)
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Column(
        modifier = modifier
            .fillMaxWidth()
            .shadow(elevation = 6.dp, shape = shape, clip = false)
            .fabrikGlass(shape, blurRadius = 20.dp, hazeState = null),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(3.dp)
                .background(toneColors.fg.copy(alpha = 0.72f)),
        )
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            content = content,
        )
    }
}

/** Interactive permission prompt with Allow once / Always / Reject decisions. */
@Composable
fun PermissionPromptCard(
    request: PermissionRequest,
    onReply: (decision: String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(StatusTone.WARNING)
    val haptics = rememberFabrikHaptics()
    PromptSurface(tone = StatusTone.WARNING, modifier = modifier) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.Shield,
                contentDescription = null,
                tint = toneColors.fg,
                modifier = Modifier.size(18.dp),
            )
            Text(
                text = request.action.ifBlank { "Permission requested" },
                style = FabrikTextStyles.BodyStrong,
                color = colors.textFg,
                modifier = Modifier.weight(1f),
            )
        }
        PermissionRequestDetails(request)
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ChatActionButton(
                label = "Allow once",
                onClick = {
                    haptics.confirm()
                    onReply(DECISION_ONCE)
                },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.PRIMARY,
            )
            ChatActionButton(
                label = "Always",
                onClick = {
                    haptics.confirm()
                    onReply(DECISION_ALWAYS)
                },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.SECONDARY,
            )
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
            ChatActionButton(
                label = "Reject",
                onClick = {
                    haptics.reject()
                    onReply(DECISION_REJECT)
                },
                style = ChatButtonStyle.DANGER,
            )
        }
    }
}

@Composable
private fun PermissionRequestDetails(request: PermissionRequest) {
    val colors = LocalFabrikColors.current
    if (request.command.isNotBlank()) {
        FabrikCodeBlock(
            code = request.command,
            language = "command",
            showHeader = false,
            showCopyButton = false,
            embedded = true,
        )
    }
    if (request.resources.isNotEmpty()) {
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            request.resources.forEach { resource ->
                Text(
                    text = "• $resource",
                    style = FabrikTextStyles.Meta,
                    color = colors.textMuted,
                )
            }
        }
    }
    request.edit?.let { edit ->
        val body = edit.diff.ifBlank { edit.newText.ifBlank { edit.oldText } }
        if (edit.path.isNotBlank()) {
            Text(
                text = edit.path,
                style = FabrikTextStyles.Code.copy(fontSize = 12.sp),
                color = colors.textMuted,
            )
        }
        if (body.isNotBlank()) {
            FabrikCodeBlock(
                code = body,
                language = if (edit.diff.isNotBlank()) "diff" else edit.path.ifBlank { "diff" },
                showHeader = false,
                embedded = true,
            )
        }
    }
    if (request.message.isNotBlank()) {
        Text(text = request.message, style = FabrikTextStyles.Body, color = colors.textFg)
    }
}

/** Interactive agent question form with single-choice, multi-choice and free-text fields. */
@Composable
fun QuestionPromptCard(
    question: QuestionRequest,
    onSubmit: (answerJson: String) -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = LocalFabrikColors.current
    val toneColors = colors.status(StatusTone.INFO)
    val haptics = rememberFabrikHaptics()
    var selections by remember(question.id) { mutableStateOf(emptyMap<String, Set<String>>()) }
    var textInputs by remember(question.id) { mutableStateOf(emptyMap<String, String>()) }
    val visibleFields = question.fields.filter { isQuestionFieldVisible(it, selections, textInputs) }
    val ready = isQuestionReady(question, selections, textInputs)
    PromptSurface(tone = StatusTone.INFO, modifier = modifier) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.AutoMirrored.Rounded.HelpOutline,
                contentDescription = null,
                tint = toneColors.fg,
                modifier = Modifier.size(18.dp),
            )
            Text(
                text = question.title.ifBlank { "Agent question" },
                style = FabrikTextStyles.BodyStrong,
                color = colors.textFg,
                modifier = Modifier.weight(1f),
            )
        }
        visibleFields.forEach { field ->
            key(field.key) {
                QuestionFieldEditor(
                    field = field,
                    selected = selections[field.key].orEmpty(),
                    textValue = textInputs[field.key].orEmpty(),
                    onToggle = { value, multi ->
                        haptics.toggle()
                        selections = updatedSelections(selections, field.key, value, multi)
                    },
                    onTextChange = { text -> textInputs = textInputs + (field.key to text) },
                )
            }
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ChatActionButton(
                label = "Dismiss",
                onClick = {
                    haptics.tap()
                    onDismiss()
                },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.SECONDARY,
            )
            ChatActionButton(
                label = "Submit",
                onClick = {
                    haptics.confirm()
                    onSubmit(buildQuestionAnswerJson(question, selections, textInputs))
                },
                modifier = Modifier.weight(1f),
                style = ChatButtonStyle.PRIMARY,
                enabled = ready,
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun QuestionFieldEditor(
    field: QuestionField,
    selected: Set<String>,
    textValue: String,
    onToggle: (value: String, multi: Boolean) -> Unit,
    onTextChange: (String) -> Unit,
) {
    val colors = LocalFabrikColors.current
    val multi = isQuestionFieldMultiSelect(field)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            text = field.title.ifBlank { field.key } + if (field.required) " *" else "",
            style = FabrikTextStyles.BodyStrong,
            color = colors.textFg,
        )
        if (field.description.isNotBlank()) {
            Text(text = field.description, style = FabrikTextStyles.Meta, color = colors.textMuted)
        }
        if (hasQuestionChoices(field)) {
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                field.options.forEach { option ->
                    ChatChoiceChip(
                        label = option.label.ifBlank { option.value },
                        selected = option.value in selected,
                        onClick = { onToggle(option.value, multi) },
                        showCheckWhenSelected = multi,
                    )
                }
            }
        } else {
            OutlinedTextField(
                value = textValue,
                onValueChange = onTextChange,
                modifier = Modifier.fillMaxWidth(),
                placeholder = {
                    Text(
                        text = field.placeholder,
                        style = FabrikTextStyles.Body,
                        color = colors.textPlaceholder,
                    )
                },
                textStyle = FabrikTextStyles.Body,
                shape = RoundedCornerShape(FabrikRadius.Control),
                colors = chatOutlinedTextFieldColors(),
            )
        }
    }
}

private fun updatedSelections(
    current: Map<String, Set<String>>,
    key: String,
    value: String,
    multi: Boolean,
): Map<String, Set<String>> {
    if (!multi) return current + (key to setOf(value))
    val existing = current[key].orEmpty()
    val next = if (value in existing) existing - value else existing + value
    return current + (key to next)
}

private const val DECISION_ONCE = "once"
private const val DECISION_ALWAYS = "always"
private const val DECISION_REJECT = "reject"
