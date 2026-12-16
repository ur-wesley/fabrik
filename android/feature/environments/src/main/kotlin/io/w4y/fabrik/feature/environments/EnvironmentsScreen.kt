package io.w4y.fabrik.feature.environments

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import io.w4y.fabrik.feature.environments.ui.EnvironmentsCallbacks
import io.w4y.fabrik.feature.environments.ui.EnvironmentsScreen as EnvironmentsContent
import io.w4y.fabrik.feature.environments.viewmodel.EnvironmentsUiState

const val ENVIRONMENTS_PLACEHOLDER_TITLE = "Environments"

/**
 * Stateless no-argument entry point rendering an empty environments screen.
 * App wiring should use `io.w4y.fabrik.feature.environments.ui.EnvironmentsScreen`
 * with state from `EnvironmentsController`.
 */
@Composable
fun EnvironmentsScreen(modifier: Modifier = Modifier) {
    EnvironmentsContent(
        state = EnvironmentsUiState(),
        callbacks = EnvironmentsCallbacks(),
        onConnected = {},
        modifier = modifier,
    )
}
