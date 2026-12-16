package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.RecentRepo
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class GuiProjectSelectionTest {
    @Test
    fun normalizesWindowsAndPosixRepoPathsForMatching() {
        val windows = normalizeRepoPathKey("C:\\Arbeit\\fabrik")
        assertEquals("c:/arbeit/fabrik", windows)
        assertEquals(windows, normalizeRepoPathKey("C:/Arbeit/fabrik/"))
        assertEquals(windows, normalizeRepoPathKey("c:/arbeit/fabrik"))
        assertEquals(windows, normalizeRepoPathKey("  C:\\\\Arbeit//fabrik///  "))

        assertEquals("//server/share/repo", normalizeRepoPathKey("\\\\server\\Share\\repo\\"))
        assertEquals("//server/share/repo", normalizeRepoPathKey("//SERVER/share/repo"))

        assertEquals("/home/user/Project", normalizeRepoPathKey("/home/user/Project/"))
        assertEquals("/home/user/Project", normalizeRepoPathKey("/home/user/Project"))
        assertNotEquals(
            normalizeRepoPathKey("/home/user/Project"),
            normalizeRepoPathKey("/home/user/project"),
        )
        assertEquals("", normalizeRepoPathKey("   "))
    }

    @Test
    fun dropsSubprojectsWorktreesAndVirtualProjectsButKeepsTopLevelCanvasRows() {
        val projects = listOf(
            CanvasProject(id = "p-fabrik", title = "Fabrik", repoPath = "C:\\Arbeit\\fabrik"),
            CanvasProject(id = "p-cli", title = "cli", repoPath = "C:\\Arbeit\\fabrik\\cli"),
            CanvasProject(id = "p-gui", title = "gui", repoPath = "C:/Arbeit/fabrik/gui"),
            CanvasProject(
                id = "p-worktree",
                title = "worktree",
                repoPath = "C:/Arbeit/fabrik/.worktrees/fix",
            ),
            CanvasProject(id = "p-stray", title = "old", repoPath = "/tmp/retired"),
            CanvasProject(id = "p-scratch", title = "Scratch", repoPath = null),
        )
        val recent = listOf(RecentRepo(path = "c:/arbeit/fabrik/", name = "fabrik", parent = "c:/arbeit"))

        val selected = selectGuiProjects(projects, recent)

        assertEquals(listOf("p-fabrik", "p-stray"), selected.map { it.id })
    }

    @Test
    fun keepsGuiOrderAndSynthesizesGuiReposWithoutCanvasRows() {
        val projects = listOf(
            CanvasProject(id = "p-fabrik", title = "Fabrik", repoPath = "c:/arbeit/fabrik"),
            CanvasProject(id = "p-calplan", title = "Calplan", repoPath = "C:\\Arbeit\\calplan"),
            CanvasProject(id = "p-orphan", title = "Orphan", repoPath = "C:\\Arbeit\\orphan"),
        )
        val recent = listOf(
            RecentRepo(path = "C:\\Arbeit\\calplan", name = "calplan", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\fabrik\\", name = "", parent = "C:\\Arbeit"),
            RecentRepo(path = "/home/me/notes/", name = "notes", parent = "/home/me"),
            RecentRepo(path = "c:/ARBEIT/FABRIK", name = "dup", parent = ""),
        )

        val selected = selectGuiProjects(projects, recent)

        assertEquals(
            listOf(
                "p-calplan",
                "p-fabrik",
                GUI_RECENT_PROJECT_ID_PREFIX + "/home/me/notes",
                "p-orphan",
            ),
            selected.map { it.id },
        )
        val notes = selected.first { it.id == GUI_RECENT_PROJECT_ID_PREFIX + "/home/me/notes" }
        assertEquals("/home/me/notes/", notes.repoPath)
        assertEquals("notes", notes.title)
    }

    @Test
    fun keepsFirstCanvasProjectWhenDuplicatesShareTheSameRepo() {
        val projects = listOf(
            CanvasProject(id = "cp-old", title = "Old", repoPath = "C:/Arbeit/valuta"),
            CanvasProject(id = "cp-new", title = "New", repoPath = "c:\\arbeit\\valuta\\"),
        )
        val recent = listOf(RecentRepo(path = "C:\\Arbeit\\valuta", name = "valuta", parent = "C:\\Arbeit"))

        val selected = selectGuiProjects(projects, recent)

        assertEquals(listOf("cp-old"), selected.map { it.id })
    }

    @Test
    fun recoversTopLevelCanvasProjectsWhenRecentListIsUnavailableOrEmpty() {
        val projects = listOf(
            CanvasProject(id = "p1", title = "One", repoPath = "/one"),
            CanvasProject(id = "p2", title = "Two", repoPath = "/one/two"),
            CanvasProject(id = "p-virtual", title = "Scratch", repoPath = null),
        )

        assertEquals(listOf("p1"), selectGuiProjects(projects, null).map { it.id })
        assertEquals(listOf("p1"), selectGuiProjects(projects, emptyList()).map { it.id })
    }

    @Test
    fun addsZeroChatRootReposAlphabeticallyAfterRecentsAndCanvasProjects() {
        val projects = listOf(
            CanvasProject(id = "p-fabrik", title = "Fabrik", repoPath = "/work/fabrik"),
            CanvasProject(id = "p-calplan", title = "Calplan", repoPath = "/work/calplan"),
        )
        val recent = listOf(RecentRepo(path = "/work/fabrik", name = "fabrik", parent = "/work"))
        val roots = listOf(
            RecentRepo(path = "/work/notes-app", name = "notes-app", parent = "/work"),
            RecentRepo(path = "/work/calplan", name = "calplan", parent = "/work"),
            RecentRepo(path = "/work/alpha", name = "alpha", parent = "/work"),
            RecentRepo(path = "/work/fabrik", name = "fabrik", parent = "/work"),
        )

        val selected = selectGuiProjects(projects, recent, roots, workPermissions())

        assertEquals(
            listOf(
                "p-fabrik",
                "p-calplan",
                GUI_ROOT_PROJECT_ID_PREFIX + "/work/alpha",
                GUI_ROOT_PROJECT_ID_PREFIX + "/work/notes-app",
            ),
            selected.map { it.id },
        )
        assertEquals("notes-app", selected.last().title)
        assertEquals("/work/notes-app", selected.last().repoPath)
    }

    @Test
    fun excludesNestedRootReposSubprojectsAndWorktrees() {
        val projects = listOf(
            CanvasProject(id = "p-fabrik", title = "Fabrik", repoPath = "C:\\Arbeit\\fabrik"),
            CanvasProject(id = "p-cli", title = "cli", repoPath = "C:/Arbeit/fabrik/cli"),
            CanvasProject(
                id = "p-wt",
                title = "wt",
                repoPath = "C:/Arbeit/fabrik/.worktrees/x",
            ),
        )
        val roots = listOf(
            RecentRepo(path = "C:/Arbeit/fabrik", name = "fabrik", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:/Arbeit/fabrik/gui-wails", name = "gui-wails", parent = "C:\\Arbeit\\fabrik"),
            RecentRepo(path = "C:/Arbeit/notes-app", name = "notes-app", parent = "C:\\Arbeit"),
        )

        val selected = selectGuiProjects(projects, emptyList(), roots, workPermissions())

        assertEquals(
            listOf("p-fabrik", GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/notes-app"),
            selected.map { it.id },
        )
    }

    @Test
    fun restrictsRootReposToAllowedProjectPermissions() {
        val roots = listOf(
            RecentRepo(path = "C:/Arbeit/fabrik", name = "fabrik", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:/Arbeit/notes-app", name = "notes-app", parent = "C:\\Arbeit"),
            RecentRepo(path = "/srv/other", name = "other", parent = "/srv"),
        )
        val restricted = PermissionsView(
            preset = "custom",
            allProjects = false,
            projects = listOf("C:\\Arbeit\\fabrik"),
        )

        val selected = selectGuiProjects(emptyList(), emptyList(), roots, restricted)

        assertEquals(listOf(GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/fabrik"), selected.map { it.id })
    }

    @Test
    fun allowsRootReposInsideGrantedProjectFolder() {
        val roots = listOf(
            RecentRepo(path = "C:/Arbeit/fabrik", name = "fabrik", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:/Arbeit/notes-app", name = "notes-app", parent = "C:\\Arbeit"),
            RecentRepo(path = "/srv/other", name = "other", parent = "/srv"),
        )
        val restricted = PermissionsView(
            preset = "custom",
            allProjects = false,
            projects = listOf("C:/Arbeit"),
        )

        val selected = selectGuiProjects(emptyList(), emptyList(), roots, restricted)

        assertEquals(
            listOf(
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/fabrik",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/notes-app",
            ),
            selected.map { it.id },
        )
    }

    @Test
    fun ignoresBlankPathsAndDeduplicatesRootRepos() {
        val roots = listOf(
            RecentRepo(path = "   ", name = "bad", parent = ""),
            RecentRepo(path = "/work/app/", name = "app", parent = "/work"),
            RecentRepo(path = "/work/app", name = "App Duplicate", parent = "/work"),
        )

        val selected = selectGuiProjects(emptyList(), listOf(RecentRepo(path = "", name = "", parent = "")), roots)

        assertEquals(
            listOf(GUI_ROOT_PROJECT_ID_PREFIX + "/work/app"),
            selected.map { it.id },
        )
        assertTrue(selected.single().title == "app")
    }

    @Test
    fun dropsSyntheticBareContainerRootWhenChildProjectIsDiscovered() {
        val recent = listOf(RecentRepo(path = "/workspace", name = "workspace", parent = "/"))
        val roots = listOf(
            RecentRepo(path = "/workspace/my-project", name = "my-project", parent = "/workspace"),
        )

        val selected = selectGuiProjects(
            canvasProjects = emptyList(),
            recentRepos = recent,
            rootRepos = roots,
            permissions = workPermissions(),
            containerRoots = setOf("/workspace"),
        )

        assertEquals(
            listOf(GUI_ROOT_PROJECT_ID_PREFIX + "/workspace/my-project"),
            selected.map { it.id },
        )
        assertEquals("my-project", selected.single().title)
    }

    @Test
    fun keepsContainerRootWithRealCanvasRowAlongsideDiscoveredChildren() {
        val projects = listOf(
            CanvasProject(id = "p-workspace", title = "workspace", repoPath = "/workspace"),
        )
        val recent = listOf(RecentRepo(path = "/workspace", name = "workspace", parent = "/"))
        val roots = listOf(
            RecentRepo(path = "/workspace/my-project", name = "my-project", parent = "/workspace"),
        )

        val selected = selectGuiProjects(
            canvasProjects = projects,
            recentRepos = recent,
            rootRepos = roots,
            permissions = workPermissions(),
            containerRoots = setOf("/workspace"),
        )

        assertEquals(
            listOf("p-workspace", GUI_ROOT_PROJECT_ID_PREFIX + "/workspace/my-project"),
            selected.map { it.id },
        )
    }

    @Test
    fun showsAllContainerChildrenAndDropsNestedSubprojectAndBareContainer() {
        val recent = listOf(RecentRepo(path = "C:\\Arbeit", name = "Arbeit", parent = "C:\\"))
        val roots = listOf(
            RecentRepo(path = "C:\\Arbeit\\fabrik", name = "fabrik", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\easycore", name = "easycore", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\alpha", name = "alpha", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\beta", name = "beta", parent = "C:\\Arbeit"),
            RecentRepo(path = "C:\\Arbeit\\gamma", name = "gamma", parent = "C:\\Arbeit"),
            RecentRepo(
                path = "C:\\Arbeit\\fabrik\\gui-wails",
                name = "gui-wails",
                parent = "C:\\Arbeit\\fabrik",
            ),
        )

        val selected = selectGuiProjects(
            canvasProjects = emptyList(),
            recentRepos = recent,
            rootRepos = roots,
            permissions = workPermissions(),
            containerRoots = setOf("C:\\Arbeit"),
        )

        assertEquals(
            listOf(
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/alpha",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/beta",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/easycore",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/fabrik",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/gamma",
            ),
            selected.map { it.id },
        )
    }

    @Test
    fun keepsMultiRootGitRepoRootsAndDropsTheirNestedSubprojects() {
        val projects = listOf(
            CanvasProject(
                id = "p-gui-wails",
                title = "gui-wails",
                repoPath = "C:\\Arbeit\\fabrik\\gui-wails",
            ),
        )
        val roots = listOf(
            RecentRepo(path = "C:\\arbeit\\fabrik", name = "fabrik", parent = "C:\\arbeit"),
            RecentRepo(path = "C:\\Arbeit\\easycore", name = "easycore", parent = "C:\\Arbeit"),
        )

        val selected = selectGuiProjects(
            canvasProjects = projects,
            recentRepos = emptyList(),
            rootRepos = roots,
            permissions = workPermissions(),
            containerRoots = emptySet(),
        )

        assertEquals(
            listOf(
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/easycore",
                GUI_ROOT_PROJECT_ID_PREFIX + "c:/arbeit/fabrik",
            ),
            selected.map { it.id },
        )
    }

    private fun workPermissions(): PermissionsView = PermissionsView(preset = "work", allProjects = true)
}
