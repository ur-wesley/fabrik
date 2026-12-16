package io.w4y.fabrik.feature.chat.ui.renderings

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Cancel
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.RadioButtonUnchecked
import androidx.compose.material.icons.rounded.TaskAlt
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.w4y.fabrik.core.designsystem.components.rememberFabrikHaptics
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors
import io.w4y.fabrik.core.protocol.TodoItem
import java.util.Locale

/** Compact collapsible checklist anchored above the composer while todos are present. */
@Composable
fun StickyTodoBar(
    todos: List<TodoItem>,
    modifier: Modifier = Modifier,
) {
    if (todos.isEmpty()) return
    val colors = LocalFabrikColors.current
    val haptics = rememberFabrikHaptics()
    var expanded by rememberSaveable { mutableStateOf(false) }
    val done = todos.count(::isTodoDone)
    val fraction = done.toFloat() / todos.size
    val shape = RoundedCornerShape(FabrikRadius.Card)
    Column(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp, vertical = 4.dp)
            .clip(shape)
            .background(colors.bgCard)
            .border(BorderStroke(1.dp, colors.borderLine), shape),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(role = Role.Button) {
                    haptics.tap()
                    expanded = !expanded
                }
                .padding(horizontal = 10.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(
                imageVector = Icons.Rounded.TaskAlt,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp),
            )
            Text(text = "Tasks", style = FabrikTextStyles.Label, color = colors.textMuted)
            Text(
                text = "$done/${todos.size}",
                style = FabrikTextStyles.CodeTabular.copy(fontSize = 11.sp, lineHeight = 14.sp),
                color = colors.textMuted,
            )
            Box(modifier = Modifier.weight(1f))
            Icon(
                imageVector = Icons.Rounded.ExpandMore,
                contentDescription = if (expanded) "Collapse tasks" else "Expand tasks",
                tint = colors.textMuted,
                modifier = Modifier
                    .size(18.dp)
                    .rotate(if (expanded) 180f else 0f),
            )
        }
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(3.dp)
                .background(colors.bgSunken),
        ) {
            if (fraction > 0f) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(fraction.coerceIn(0f, 1f))
                        .fillMaxHeight()
                        .background(
                            if (done == todos.size) colors.successStatus.fg else colors.accent,
                        ),
                )
            }
        }
        if (expanded) {
            HorizontalDivider(color = colors.borderLineSubtle, thickness = 1.dp)
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 10.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                todos.forEach { todo -> TodoStatusRow(todo) }
            }
        }
    }
}

@Suppress("CyclomaticComplexMethod")
@Composable
private fun TodoStatusRow(todo: TodoItem) {
    val colors = LocalFabrikColors.current
    val done = isTodoDone(todo)
    val active = isTodoActive(todo)
    val icon = when {
        todo.cancelled -> Icons.Rounded.Cancel
        done -> Icons.Rounded.CheckCircle
        else -> Icons.Rounded.RadioButtonUnchecked
    }
    val tint = todoTint(colors, todo, done, active)
    val finished = done || todo.cancelled
    Row(
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = todoStatusLabel(todo),
            tint = tint,
            modifier = Modifier.size(16.dp),
        )
        Text(
            text = todo.content.ifBlank { todo.activeForm },
            style = if (active) FabrikTextStyles.BodyStrong else FabrikTextStyles.Body,
            color = if (finished) colors.textMuted else colors.textFg,
            textDecoration = if (finished) TextDecoration.LineThrough else null,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f),
        )
        Text(
            text = todoStatusLabel(todo),
            style = FabrikTextStyles.Meta,
            color = if (active) colors.accentText else colors.textMuted,
            maxLines = 1,
        )
    }
}

private fun todoTint(
    colors: io.w4y.fabrik.core.designsystem.theme.FabrikColors,
    todo: TodoItem,
    done: Boolean,
    active: Boolean,
) = when {
    todo.cancelled -> colors.textPlaceholder
    done -> colors.successStatus.fg
    active -> colors.accentText
    else -> colors.textMuted
}

private fun isTodoDone(todo: TodoItem): Boolean =
    todo.cancelled || todo.status.trim().lowercase(Locale.ROOT) in DONE_STATUSES

private fun isTodoActive(todo: TodoItem): Boolean =
    todo.status.trim().lowercase(Locale.ROOT) in ACTIVE_STATUSES

private fun todoStatusLabel(todo: TodoItem): String = when {
    todo.cancelled -> "Cancelled"
    isTodoDone(todo) -> "Done"
    isTodoActive(todo) -> "In progress"
    else -> "Pending"
}

private val DONE_STATUSES = setOf("completed", "complete", "done")
private val ACTIVE_STATUSES = setOf("in_progress", "in-progress", "active", "running")
