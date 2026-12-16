package io.w4y.fabrik.core.chat.controller

import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.RecentRepo
import java.util.Locale

/** Prefix of synthetic project ids for GUI recent repos that have no canvas project row yet. */
internal const val GUI_RECENT_PROJECT_ID_PREFIX: String = "gui-recent:"

/** Prefix of synthetic project ids for shared-root repos discovered with no canvas project row yet. */
internal const val GUI_ROOT_PROJECT_ID_PREFIX: String = "gui-root:"

private val EXCLUDED_PATH_SEGMENTS = setOf(".worktrees", ".git", "worktree")

/**
 * Normalizes a repository path into the comparison key shared by the GUI and canvas projects:
 * separators become `/`, duplicate and trailing slashes are dropped, and Windows paths
 * (drive-letter or UNC) are lowercased because Windows paths are case-insensitive. POSIX paths
 * keep their case.
 */
internal fun normalizeRepoPathKey(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""
    val unc = trimmed.startsWith("\\\\") || trimmed.startsWith("//")
    var path = collapseSlashes(trimmed.replace('\\', '/'), keepLeadingDouble = unc)
    while (path.length > 1 && path.endsWith('/')) {
        path = path.dropLast(1)
    }
    if (path.isEmpty()) return ""
    return if (unc || isWindowsDrivePath(path)) path.lowercase(Locale.ROOT) else path
}

/** True when [project] is a synthetic row standing in for a repo with no canvas project yet. */
internal fun isSyntheticGuiProject(project: CanvasProject): Boolean =
    project.id.startsWith(GUI_RECENT_PROJECT_ID_PREFIX) || project.id.startsWith(GUI_ROOT_PROJECT_ID_PREFIX)

/**
 * Merges all three project sources into the sidebar list, deduped by normalized repo path:
 *
 * 1. [recentRepos] from the desktop GUI (`WorkspaceService.GetRecentRepos`), in recency order.
 * 2. Top-level canvas project rows whose `repoPath` is non-blank (recovers open tabs and projects
 *    beyond the recents cap).
 * 3. Shared-root Git repos from `ServerInfoService.BrowseDirectories`, filtered by [permissions]
 *    and sorted alphabetically by title after the recents and canvas projects.
 *
 * Virtual repo-less projects, worktree paths and nested sub-projects (any path that is a strict
 * descendant of another known project) are always dropped. A repo with no canvas row becomes a
 * synthetic [CanvasProject] so the phone can show it and start a chat there.
 */
internal fun selectGuiProjects(
    canvasProjects: List<CanvasProject>,
    recentRepos: List<RecentRepo>?,
    rootRepos: List<RecentRepo>? = null,
    permissions: PermissionsView? = null,
    containerRoots: Set<String> = emptySet(),
): List<CanvasProject> {
    val byPathKey = canvasProjectsByPathKey(canvasProjects)
    val containerRootKeys = normalizeContainerRootKeys(containerRoots)
    val knownKeys = knownRepoKeys(byPathKey.keys, recentRepos, rootRepos)
    val selected = LinkedHashMap<String, CanvasProject>()
    addRecentRepos(selected, byPathKey, knownKeys, containerRootKeys, recentRepos)
    addCanvasProjects(selected, knownKeys, containerRootKeys, canvasProjects)
    addRootRepos(selected, byPathKey, knownKeys, containerRootKeys, rootRepos, permissions)
    return selected.values.toList()
}

private fun normalizeContainerRootKeys(containerRoots: Set<String>): Set<String> {
    val keys = HashSet<String>(containerRoots.size)
    for (root in containerRoots) {
        val key = normalizeRepoPathKey(root)
        if (key.isNotEmpty()) keys += key
    }
    return keys
}

private fun canvasProjectsByPathKey(canvasProjects: List<CanvasProject>): HashMap<String, CanvasProject> {
    val out = HashMap<String, CanvasProject>()
    for (project in canvasProjects) {
        val key = normalizeRepoPathKey(project.repoPath.orEmpty())
        if (key.isNotEmpty()) out.putIfAbsent(key, project)
    }
    return out
}

private fun knownRepoKeys(
    canvasKeys: Set<String>,
    recentRepos: List<RecentRepo>?,
    rootRepos: List<RecentRepo>?,
): HashSet<String> {
    val keys = HashSet<String>()
    recentRepos.orEmpty().forEach { keys += normalizeRepoPathKey(it.path) }
    rootRepos.orEmpty().forEach { keys += normalizeRepoPathKey(it.path) }
    keys += canvasKeys
    keys.remove("")
    return keys
}

private fun addRecentRepos(
    selected: MutableMap<String, CanvasProject>,
    byPathKey: Map<String, CanvasProject>,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
    recentRepos: List<RecentRepo>?,
) {
    for (repo in recentRepos.orEmpty()) {
        val key = normalizeRepoPathKey(repo.path)
        if (key.isEmpty()) continue
        val canvasRow = byPathKey[key]
        val project = canvasRow ?: syntheticGuiProject(repo, key)
        addRepoCandidate(selected, knownKeys, containerRootKeys, key, project, hasCanvasRow = canvasRow != null)
    }
}

private fun addCanvasProjects(
    selected: MutableMap<String, CanvasProject>,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
    canvasProjects: List<CanvasProject>,
) {
    for (project in canvasProjects) {
        val key = normalizeRepoPathKey(project.repoPath.orEmpty())
        if (key.isEmpty()) continue
        addRepoCandidate(selected, knownKeys, containerRootKeys, key, project, hasCanvasRow = true)
    }
}

private fun addRootRepos(
    selected: MutableMap<String, CanvasProject>,
    byPathKey: Map<String, CanvasProject>,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
    rootRepos: List<RecentRepo>?,
    permissions: PermissionsView?,
) {
    val sortedRoots = rootRepos.orEmpty()
        .filter { isAllowedByPermissions(normalizeRepoPathKey(it.path), permissions) }
        .sortedBy { rootRepoTitle(it).lowercase(Locale.ROOT) }
    for (repo in sortedRoots) {
        val key = normalizeRepoPathKey(repo.path)
        if (key.isEmpty()) continue
        val canvasRow = byPathKey[key]
        val project = canvasRow ?: syntheticRootProject(repo, key)
        addRepoCandidate(selected, knownKeys, containerRootKeys, key, project, hasCanvasRow = canvasRow != null)
    }
}

private fun addRepoCandidate(
    selected: MutableMap<String, CanvasProject>,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
    key: String,
    project: CanvasProject,
    hasCanvasRow: Boolean,
) {
    if (key.isEmpty() || selected.containsKey(key)) return
    if (isExcludedRepoPath(key) || hasKnownParent(key, knownKeys, containerRootKeys)) return
    if (isBareContainerRoot(key, knownKeys, containerRootKeys, hasCanvasRow)) return
    selected[key] = project
}

private fun isExcludedRepoPath(pathKey: String): Boolean =
    pathKey.split('/').any { segment -> EXCLUDED_PATH_SEGMENTS.any { it.equals(segment, ignoreCase = true) } }

private fun hasKnownParent(
    pathKey: String,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
): Boolean = knownKeys.any { parent ->
    parent != pathKey && parent !in containerRootKeys && pathKey.startsWith("$parent/")
}

/**
 * Drops a synthetic bare container root (for example `/workspace` from an older server's recent
 * list) when real child projects were discovered under it. A container root that has its own
 * canvas project row is kept so existing chats are never lost.
 */
private fun isBareContainerRoot(
    key: String,
    knownKeys: Set<String>,
    containerRootKeys: Set<String>,
    hasCanvasRow: Boolean,
): Boolean {
    if (hasCanvasRow || key !in containerRootKeys) return false
    return knownKeys.any { child ->
        child != key && child.startsWith("$key/") && !isExcludedRepoPath(child)
    }
}

/** Mirrors Go `remoteserver.Permissions.AllowsRepo`: the repo is a granted project or inside one. */
private fun isAllowedByPermissions(pathKey: String, permissions: PermissionsView?): Boolean {
    if (pathKey.isEmpty()) return false
    if (permissions == null || permissions.allProjects) return true
    return permissions.projects.any { project ->
        val projectKey = normalizeRepoPathKey(project)
        projectKey.isNotEmpty() && (pathKey == projectKey || pathKey.startsWith("$projectKey/"))
    }
}

private fun isWindowsDrivePath(path: String): Boolean =
    path.length >= 2 && path[0].isLetter() && path[1] == ':'

private fun collapseSlashes(path: String, keepLeadingDouble: Boolean): String {
    val out = StringBuilder(path.length)
    var previousSlash = false
    for ((index, ch) in path.withIndex()) {
        val slash = ch == '/'
        val keepSecondLeading = keepLeadingDouble && index == 1
        if (slash && previousSlash && !keepSecondLeading) continue
        out.append(ch)
        previousSlash = slash
    }
    return out.toString()
}

private fun syntheticGuiProject(repo: RecentRepo, pathKey: String): CanvasProject =
    syntheticProject(repo, pathKey, GUI_RECENT_PROJECT_ID_PREFIX)

private fun syntheticRootProject(repo: RecentRepo, pathKey: String): CanvasProject =
    syntheticProject(repo, pathKey, GUI_ROOT_PROJECT_ID_PREFIX)

private fun syntheticProject(repo: RecentRepo, pathKey: String, prefix: String): CanvasProject {
    val path = repo.path.trim()
    return CanvasProject(
        id = prefix + pathKey,
        title = rootRepoTitle(repo),
        repoPath = path,
    )
}

private fun rootRepoTitle(repo: RecentRepo): String =
    repo.name.trim().ifBlank { repoDisplayName(repo.path) }

private fun repoDisplayName(path: String): String {
    val normalized = path.replace('\\', '/').trimEnd('/')
    val last = normalized.substringAfterLast('/').trim()
    return last.ifBlank { normalized.ifBlank { "Project" } }
}
