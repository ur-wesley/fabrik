package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.controller.normalizeRepoPathKey
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.protocol.ACPSession

/** Reducer for workspace lifecycle, project groups, session records and banners. */
internal object WorkspaceReducer {
    fun reduce(state: ChatWorkspaceState, action: ChatAction): ChatWorkspaceState = when (action) {
        is ChatAction.SwitchEnvironment -> switchEnvironment(state, action)
        is ChatAction.ConnectionChanged -> state.copy(isConnected = action.connected)
        is ChatAction.PermissionsLoaded -> state.copy(permissions = action.permissions)
        is ChatAction.WorkspaceLoaded -> workspaceLoaded(state, action)
        is ChatAction.ProjectSessionsLoaded -> projectSessionsLoaded(state, action)
        is ChatAction.ToggleProjectExpanded -> toggleProjectExpanded(state, action)
        is ChatAction.ProvidersLoaded -> state.copy(providers = action.providers)
        is ChatAction.ModelsLoaded ->
            state.copy(modelsByProvider = state.modelsByProvider + (action.provider to action.models))

        is ChatAction.SessionUpdated -> sessionUpdated(state, action)
        is ChatAction.SessionRemoved -> sessionRemoved(state, action)
        is ChatAction.ErrorBanner -> errorBanner(state, action)
        is ChatAction.DismissError -> dismissError(state, action)
        else -> state
    }

    private fun switchEnvironment(
        state: ChatWorkspaceState,
        action: ChatAction.SwitchEnvironment,
    ): ChatWorkspaceState = ChatWorkspaceState(
        environmentId = action.environmentId,
        environmentName = action.environmentName,
        connectionGeneration = state.connectionGeneration + 1,
        isConnected = false,
        permissions = null,
        projects = emptyList(),
        activeSessionIds = emptySet(),
        selectedSessionId = null,
        thread = null,
        draftsBySession = emptyMap(),
        providers = emptyList(),
        modelsByProvider = emptyMap(),
        isLoadingWorkspace = action.environmentId != null,
        errorBanner = null,
    )

    private fun workspaceLoaded(
        state: ChatWorkspaceState,
        action: ChatAction.WorkspaceLoaded,
    ): ChatWorkspaceState {
        val existingById = state.projects.associateBy { it.project.id }
        val groups = action.projects.map { project ->
            val existing = existingById[project.id]
            val loading = project.repoPath != null
            if (existing == null) {
                ProjectThreadsGroup(project = project, isLoading = loading)
            } else {
                existing.copy(project = project, isLoading = loading && existing.sessions.isEmpty())
            }
        }
        val activeIds = action.activeSessions.map { it.sessionId }.filter { it.isNotEmpty() }.toSet()
        return state.copy(
            projects = groups,
            activeSessionIds = activeIds,
            isLoadingWorkspace = false,
            thread = TurnReconciler.refreshSelectedSessionFromGroups(state.thread, groups),
        )
    }

    private fun projectSessionsLoaded(
        state: ChatWorkspaceState,
        action: ChatAction.ProjectSessionsLoaded,
    ): ChatWorkspaceState {
        val groups = state.projects.map { group ->
            if (group.project.id != action.projectId) return@map group
            val derivedBoard = action.boardId
                ?: action.sessions.firstOrNull { it.boardId.isNotEmpty() }?.boardId
                ?: group.boardId
            group.copy(sessions = action.sessions, boardId = derivedBoard, isLoading = false)
        }
        return state.copy(
            projects = groups,
            thread = TurnReconciler.refreshSelectedSessionFromGroups(state.thread, groups),
        )
    }

    private fun toggleProjectExpanded(
        state: ChatWorkspaceState,
        action: ChatAction.ToggleProjectExpanded,
    ): ChatWorkspaceState = state.copy(
        projects = state.projects.map { group ->
            if (group.project.id == action.projectId) group.copy(isExpanded = !group.isExpanded) else group
        },
    )

    private fun sessionUpdated(state: ChatWorkspaceState, action: ChatAction.SessionUpdated): ChatWorkspaceState {
        val session = action.session
        val replaced = state.projects.map { group ->
            if (group.sessions.none { it.id == session.id }) return@map group
            group.copy(sessions = group.sessions.map { if (it.id == session.id) session else it })
        }
        val inGroups = replaced.any { group -> group.sessions.any { it.id == session.id } }
        val groups = if (inGroups) replaced else attachSession(replaced, session, action.repoPath)
        val thread = state.thread
        val nextThread = when {
            thread == null -> null
            thread.session.id == session.id -> thread.copy(session = session)
            else -> TurnReconciler.refreshSelectedSessionFromGroups(thread, groups)
        }
        return state.copy(projects = groups, thread = nextThread)
    }

    private fun attachSession(
        groups: List<ProjectThreadsGroup>,
        session: ACPSession,
        repoPath: String?,
    ): List<ProjectThreadsGroup> {
        val repoKey = normalizeRepoPathKey(repoPath.orEmpty())
        val index = groups.indexOfFirst { group ->
            (repoKey.isNotEmpty() && normalizeRepoPathKey(group.project.repoPath.orEmpty()) == repoKey) ||
                (session.boardId.isNotEmpty() && group.boardId == session.boardId) ||
                (session.boardId.isNotEmpty() && group.sessions.any { it.boardId == session.boardId })
        }
        if (index < 0) return groups
        return groups.mapIndexed { i, group ->
            if (i != index) {
                group
            } else {
                group.copy(
                    sessions = listOf(session) + group.sessions.filterNot { it.id == session.id },
                    boardId = group.boardId ?: session.boardId.ifEmpty { null },
                )
            }
        }
    }

    private fun sessionRemoved(state: ChatWorkspaceState, action: ChatAction.SessionRemoved): ChatWorkspaceState {
        val sessionId = action.sessionId
        val groups = state.projects.map { group ->
            group.copy(sessions = group.sessions.filterNot { it.id == sessionId })
        }
        val clearsThread = state.selectedSessionId == sessionId || state.thread?.session?.id == sessionId
        return state.copy(
            projects = groups,
            activeSessionIds = state.activeSessionIds - sessionId,
            selectedSessionId = if (state.selectedSessionId == sessionId) null else state.selectedSessionId,
            thread = if (clearsThread) null else state.thread,
            draftsBySession = state.draftsBySession - sessionId,
            attachmentsBySession = state.attachmentsBySession - sessionId,
            editingQueuedBySession = state.editingQueuedBySession - sessionId,
            stashedDraftBySession = state.stashedDraftBySession - sessionId,
            pendingWorktreeBySession = state.pendingWorktreeBySession - sessionId,
        )
    }

    private fun errorBanner(state: ChatWorkspaceState, action: ChatAction.ErrorBanner): ChatWorkspaceState {
        val thread = state.thread
        return if (action.sessionId != null && thread != null && thread.session.id == action.sessionId) {
            state.copy(thread = thread.copy(errorBanner = action.message))
        } else {
            state.copy(errorBanner = action.message)
        }
    }

    private fun dismissError(state: ChatWorkspaceState, action: ChatAction.DismissError): ChatWorkspaceState {
        val thread = state.thread
        val clearThread = thread != null && (action.sessionId == null || thread.session.id == action.sessionId)
        return state.copy(
            errorBanner = if (action.sessionId == null) null else state.errorBanner,
            thread = if (clearThread) thread.copy(errorBanner = null) else thread,
        )
    }
}
