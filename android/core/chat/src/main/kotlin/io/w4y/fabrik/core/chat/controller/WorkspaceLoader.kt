package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ActiveChatSession
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RootRepoDiscovery
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.firstOrNull
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Loads the GUI's projects, active sessions, providers and each project's sessions into workspace state. */
internal class WorkspaceLoader(
    private val gateway: ChatGateway,
    private val currentState: () -> ChatWorkspaceState,
    private val dispatch: (ChatAction) -> Unit,
    private val isCurrent: (Long) -> Boolean,
) {
    private val mutex = Mutex()

    suspend fun load(gen: Long) {
        if (!isCurrent(gen)) return
        mutex.withLock {
            if (!isCurrent(gen)) return
            val responses = coroutineScope {
                val projects = async { safeCall { gateway.listProjects() } }
                val recentRepos = async { safeCall { gateway.listRecentRepos() } }
                val rootDiscovery = async { safeCall { gateway.listRootRepoDiscovery() } }
                val permissions = async { safeCall { gateway.permissions.firstOrNull() } }
                val active = async { safeCall { gateway.listActiveSessions() } }
                val discovery = async { safeCall { gateway.acpDiscovery() } }
                WorkspaceResponses(
                    projects = projects.await(),
                    recentRepos = recentRepos.await(),
                    rootDiscovery = rootDiscovery.await(),
                    permissions = permissions.await(),
                    activeSessions = active.await(),
                    discovery = discovery.await(),
                )
            }
            if (!isCurrent(gen)) return
            val rawProjects = responses.projects.getOrNull()
            val recentRepos = responses.recentRepos.getOrNull()
            val rootDiscovery = responses.rootDiscovery.getOrNull()
            val rootRepos = rootDiscovery?.repos
            if (rawProjects == null && recentRepos == null && rootRepos == null) {
                if (currentState().projects.isEmpty()) dispatch(ChatAction.WorkspaceLoaded(emptyList()))
                val error = responses.projects.exceptionOrNull()?.message ?: "Failed to load projects"
                dispatch(ChatAction.ErrorBanner(error))
                return
            }
            // Merge GUI recents, top-level canvas projects and shared-root repos, dropping
            // worktrees, virtual rows and nested sub-projects. One failing source never kills the rest.
            val permissions = responses.permissions.getOrNull() ?: currentState().permissions
            val projects = selectGuiProjects(
                canvasProjects = rawProjects.orEmpty(),
                recentRepos = recentRepos,
                rootRepos = rootRepos,
                permissions = permissions,
                containerRoots = rootDiscovery?.containerRoots.orEmpty(),
            )
            dispatch(
                ChatAction.WorkspaceLoaded(
                    projects = projects,
                    activeSessions = responses.activeSessions.getOrNull().orEmpty(),
                ),
            )
            responses.projects.exceptionOrNull()?.let { error ->
                dispatch(ChatAction.ErrorBanner(error.message ?: "Failed to load projects"))
            }
            responses.discovery.getOrNull()?.let { dispatch(ChatAction.ProvidersLoaded(it)) }
            loadSessions(gen, projects)
        }
    }

    private suspend fun loadSessions(gen: Long, projects: List<CanvasProject>) {
        coroutineScope {
            projects.map { project ->
                async {
                    if (!isCurrent(gen)) return@async
                    val repoPath = project.repoPath
                    if (repoPath.isNullOrBlank() || isSyntheticGuiProject(project)) {
                        // Brand-new GUI/root repos have no canvas project row or sessions yet.
                        dispatch(ChatAction.ProjectSessionsLoaded(project.id, emptyList()))
                        return@async
                    }
                    val result = safeCall { gateway.listProjectSessions(repoPath) }
                    if (!isCurrent(gen)) return@async
                    val sessions = result.getOrNull()
                    if (sessions == null) {
                        val existing = currentState().projects
                            .firstOrNull { it.project.id == project.id }?.sessions.orEmpty()
                        dispatch(ChatAction.ProjectSessionsLoaded(project.id, existing))
                    } else {
                        dispatch(ChatAction.ProjectSessionsLoaded(project.id, sessions))
                    }
                }
            }.awaitAll()
        }
    }
}

private data class WorkspaceResponses(
    val projects: Result<List<CanvasProject>>,
    val recentRepos: Result<List<RecentRepo>>,
    val rootDiscovery: Result<RootRepoDiscovery>,
    val permissions: Result<PermissionsView?>,
    val activeSessions: Result<List<ActiveChatSession>>,
    val discovery: Result<List<ProviderDiscovery>>,
)
