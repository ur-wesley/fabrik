package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.controller.GUI_RECENT_PROJECT_ID_PREFIX
import io.w4y.fabrik.core.chat.controller.GUI_ROOT_PROJECT_ID_PREFIX
import io.w4y.fabrik.core.chat.controller.normalizeRepoPathKey
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.RecentRepo
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@Suppress("TooManyFunctions")
class ChatControllerGuiProjectsTest {
    @Test
    fun showsGuiRecentsAndTopLevelCanvasProjectsWhileDroppingSubprojectsAndWorktrees() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(
            CanvasProject(id = "p-fabrik", title = "Fabrik", repoPath = "C:\\Arbeit\\fabrik"),
            CanvasProject(id = "p-cli", title = "cli", repoPath = "C:\\Arbeit\\fabrik\\cli"),
            CanvasProject(id = "p-gui", title = "gui", repoPath = "C:/Arbeit/fabrik/gui-wails"),
            CanvasProject(id = "p-worktree", title = "wt", repoPath = "C:/Arbeit/fabrik/.worktrees/x"),
            CanvasProject(id = "p-calplan", title = "Calplan", repoPath = "C:/Arbeit/calplan"),
            CanvasProject(id = "p-stray", title = "Stray", repoPath = "/tmp/stray"),
            CanvasProject(id = "p-scratch", title = "Scratch", repoPath = null),
        )
        gateway.recentRepos = listOf(
            RecentRepo(path = "c:/arbeit/calplan/", name = "calplan", parent = "c:/arbeit"),
            RecentRepo(path = "C:\\Arbeit\\fabrik", name = "fabrik", parent = "C:\\Arbeit"),
        )
        gateway.projectSessionsHandler = { repoPath ->
            when (normalizeRepoPathKey(repoPath)) {
                "c:/arbeit/calplan" -> listOf(ACPSession(id = "sess-calplan", boardId = "b-calplan"))
                "c:/arbeit/fabrik" -> listOf(
                    ACPSession(id = "sess-fabrik-1", boardId = "b-fabrik"),
                    ACPSession(id = "sess-fabrik-2", boardId = "b-fabrik"),
                )

                else -> emptyList()
            }
        }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(listOf("p-calplan", "p-fabrik", "p-stray"), groups.map { it.project.id })
        assertEquals(listOf("sess-calplan"), groups[0].sessions.map { it.id })
        assertEquals(listOf("sess-fabrik-1", "sess-fabrik-2"), groups[1].sessions.map { it.id })
        assertTrue(groups[2].sessions.isEmpty())
        assertTrue(gateway.calls.none { call -> call.contains("fabrik/cli") })
        assertTrue(gateway.calls.none { call -> call.contains(".worktrees") })
        assertTrue(gateway.calls.none { call -> call.contains("gui-wails") })
        controller.close()
    }

    @Test
    fun synthesizesGuiRepoWithoutCanvasRowAndStartsChatThere() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = emptyList()
        gateway.recentRepos = listOf(
            RecentRepo(path = "C:\\Arbeit\\newproj", name = "newproj", parent = "C:\\Arbeit"),
        )
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val group = controller.state.value.projects.single()
        assertEquals(GUI_RECENT_PROJECT_ID_PREFIX + "c:/arbeit/newproj", group.project.id)
        assertEquals("newproj", group.project.title)
        assertEquals("C:\\Arbeit\\newproj", group.project.repoPath)
        assertTrue(group.sessions.isEmpty())
        assertFalse(group.isLoading)
        assertTrue(gateway.calls.none { it.startsWith("listProjectSessions") })

        controller.createNewChat("C:\\Arbeit\\newproj", "opencode", "m1")
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("ensureProjectBoard:C:\\Arbeit\\newproj"))
        val updated = controller.state.value.projects.single()
        assertTrue(updated.sessions.any { it.id == "new-session" })
        assertEquals("new-session", controller.state.value.selectedSessionId)
        controller.close()
    }

    @Test
    fun discoversZeroChatRootReposAndStartsChatThere() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = emptyList()
        gateway.recentRepos = emptyList()
        gateway.rootRepos = listOf(
            RecentRepo(path = "C:\\Arbeit\\notes-app", name = "notes-app", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\alpha", name = "alpha", parent = "C:\\Arbeit"),
        )
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(
            listOf(
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/alpha",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/notes-app",
            ),
            groups.map { it.project.id },
        )
        assertEquals(listOf("alpha", "notes-app"), groups.map { it.project.title })
        assertTrue(groups.all { it.sessions.isEmpty() && !it.isLoading })
        assertTrue(gateway.calls.none { it.startsWith("listProjectSessions") })

        controller.createNewChat("C:\\Arbeit\\notes-app", "opencode", "m1")
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("ensureProjectBoard:C:\\Arbeit\\notes-app"))
        val notes = controller.state.value.projects.single { it.project.id.endsWith("notes-app") }
        assertTrue(notes.sessions.any { it.id == "new-session" })
        assertEquals("new-session", controller.state.value.selectedSessionId)
        controller.close()
    }

    @Test
    fun includesTopLevelCanvasProjectsBeyondTwelveRecents() = runTest {
        val gateway = FakeChatGateway()
        val projects = (1..14).map { index ->
            CanvasProject(id = "p-$index", title = "Repo $index", repoPath = "/repos/repo-$index")
        }
        gateway.projects = projects
        gateway.recentRepos = projects.take(12).map {
            RecentRepo(path = it.repoPath.orEmpty(), name = it.title, parent = "/repos")
        }.reversed()
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val ids = controller.state.value.projects.map { it.project.id }
        assertEquals(14, ids.size)
        assertEquals((1..12).reversed().map { "p-$it" }, ids.take(12))
        assertEquals(listOf("p-13", "p-14"), ids.drop(12))
        controller.close()
    }

    @Test
    fun showsTopLevelCanvasProjectsWhenRecentReposIsEmptyAndDropsNested() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(
            CanvasProject(id = "p1", title = "One", repoPath = "/repo"),
            CanvasProject(id = "p2", title = "Sub", repoPath = "/repo/sub"),
        )
        gateway.recentRepos = emptyList()
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        assertEquals(listOf("p1"), controller.state.value.projects.map { it.project.id })
        assertNull(controller.state.value.errorBanner)
        controller.close()
    }

    @Test
    fun restrictsRootReposToDeviceProjectPermissions() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = emptyList()
        gateway.recentRepos = emptyList()
        gateway.rootRepos = listOf(
            RecentRepo(path = "C:\\Arbeit\\allowed", name = "allowed", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\denied", name = "denied", parent = "C:\\Arbeit"),
        )
        gateway.permissionsFlow.value = PermissionsView(
            preset = "custom",
            allProjects = false,
            projects = listOf("C:\\Arbeit\\allowed"),
            caps = listOf(Capability.VIEW, Capability.CHAT),
        )
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        assertEquals(
            listOf(GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/allowed"),
            controller.state.value.projects.map { it.project.id },
        )
        controller.close()
    }

    @Test
    fun keepsGuiProjectsWhenRootRepoDiscoveryFails() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(CanvasProject(id = "p1", title = "One", repoPath = "/repo"))
        gateway.recentRepos = listOf(RecentRepo(path = "/repo", name = "repo", parent = "/"))
        gateway.rootReposHandler = { throw IllegalStateException("browse failed") }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        assertEquals(listOf("p1"), controller.state.value.projects.map { it.project.id })
        assertNull(controller.state.value.errorBanner)
        controller.close()
    }

    @Test
    fun keepsGuiRecentsWhenCanvasProjectsCallFails() = runTest {
        val gateway = FakeChatGateway()
        gateway.projectsHandler = { throw IllegalStateException("projects down") }
        gateway.recentRepos = listOf(
            RecentRepo(path = "/repo", name = "repo", parent = "/"),
        )
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        assertEquals(
            listOf(GUI_RECENT_PROJECT_ID_PREFIX + "/repo"),
            controller.state.value.projects.map { it.project.id },
        )
        controller.close()
    }

    @Test
    fun fallsBackToCanvasProjectsWhenRecentReposCallFails() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(
            CanvasProject(id = "p1", title = "One", repoPath = "/repo"),
            CanvasProject(id = "p2", title = "Sub", repoPath = "/repo/sub"),
        )
        gateway.recentReposHandler = { throw IllegalStateException("unknown method") }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val state = controller.state.value
        assertEquals(listOf("p1"), state.projects.map { it.project.id })
        assertNull(state.errorBanner)
        controller.close()
    }

    @Test
    fun dropsSyntheticWorkspaceContainerWhenChildProjectIsDiscovered() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = emptyList()
        gateway.recentRepos = listOf(RecentRepo(path = "/workspace", name = "workspace", parent = "/"))
        gateway.rootRepos = listOf(
            RecentRepo(path = "/workspace/my-project", name = "my-project", parent = "/workspace"),
        )
        gateway.containerRoots = setOf("/workspace")
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(
            listOf(GUI_ROOT_PROJECT_ID_PREFIX + "/workspace/my-project"),
            groups.map { it.project.id },
        )
        assertEquals("my-project", groups.single().project.title)
        controller.close()
    }

    @Test
    fun keepsWorkspaceCanvasRowAndItsSessionsAlongsideDiscoveredChild() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(
            CanvasProject(id = "p-workspace", title = "workspace", repoPath = "/workspace"),
        )
        gateway.recentRepos = listOf(RecentRepo(path = "/workspace", name = "workspace", parent = "/"))
        gateway.rootRepos = listOf(
            RecentRepo(path = "/workspace/my-project", name = "my-project", parent = "/workspace"),
        )
        gateway.containerRoots = setOf("/workspace")
        gateway.projectSessionsHandler = { repoPath ->
            if (normalizeRepoPathKey(repoPath) == "/workspace") {
                listOf(ACPSession(id = "sess-workspace", boardId = "b-workspace"))
            } else {
                emptyList()
            }
        }
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(
            listOf("p-workspace", GUI_ROOT_PROJECT_ID_PREFIX + "/workspace/my-project"),
            groups.map { it.project.id },
        )
        assertEquals(listOf("sess-workspace"), groups[0].sessions.map { it.id })
        assertTrue(groups[1].sessions.isEmpty())
        controller.close()
    }

    @Test
    fun discoversNonGitChildFolderOnContainerRootThroughController() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = emptyList()
        gateway.recentRepos = emptyList()
        gateway.rootRepos = listOf(
            RecentRepo(path = "/workspace/my-app", name = "my-app", parent = "/workspace"),
        )
        gateway.containerRoots = setOf("/workspace")
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(
            listOf(GUI_ROOT_PROJECT_ID_PREFIX + "/workspace/my-app"),
            groups.map { it.project.id },
        )
        assertEquals("my-app", groups.single().project.title)
        controller.close()
    }

    @Test
    fun showsAllChildrenOfWindowsContainerRootThroughControllerAndDropsNestedSubproject() = runTest {
        val gateway = FakeChatGateway()
        gateway.projects = listOf(
            CanvasProject(id = "p-gui-wails", title = "gui-wails", repoPath = "C:\\Arbeit\\fabrik\\gui-wails"),
        )
        gateway.recentRepos = emptyList()
        gateway.rootRepos = listOf(
            RecentRepo(path = "C:\\Arbeit\\alpha", name = "alpha", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\beta", name = "beta", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\gamma", name = "gamma", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\delta", name = "delta", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\fabrik", name = "fabrik", parent = "C:\\Arbeit"),
            RecentRepo(
                path = "C:\\Arbeit\\fabrik\\gui-wails",
                name = "gui-wails",
                parent = "C:\\Arbeit\\fabrik",
            ),
        )
        gateway.containerRoots = setOf("C:\\Arbeit")
        val controller = ChatController(gateway, this)
        controller.bindEnvironment("env-1", "Env One")
        advanceUntilIdle()

        val groups = controller.state.value.projects
        assertEquals(
            listOf("alpha", "beta", "delta", "fabrik", "gamma"),
            groups.map { it.project.title },
        )
        assertTrue(groups.none { it.project.repoPath == "C:\\Arbeit\\fabrik\\gui-wails" })
        controller.close()
    }
}
