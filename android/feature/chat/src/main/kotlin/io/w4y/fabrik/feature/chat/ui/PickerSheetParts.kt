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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.w4y.fabrik.core.designsystem.components.FabrikGlassBottomSheet
import io.w4y.fabrik.core.designsystem.theme.FabrikRadius
import io.w4y.fabrik.core.designsystem.theme.FabrikTextStyles
import io.w4y.fabrik.core.designsystem.theme.LocalFabrikColors

/** Shared glass bottom-sheet shell for the composer pickers. */
@Composable
internal fun FabrikPickerSheet(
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

/** Shared selectable row used by the model, thinking and access pickers. */
@Composable
internal fun FabrikPickerOptionRow(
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

/** Small uppercase section label used inside picker sheets. */
@Composable
internal fun SetupLabel(label: String) {
    Text(
        text = label.uppercase(),
        style = FabrikTextStyles.Eyebrow,
        color = LocalFabrikColors.current.textMuted,
        modifier = Modifier.padding(top = 10.dp, start = 4.dp),
    )
}

/** Wrapping row of choice chips for a list of option ids. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun OptionChipRow(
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
