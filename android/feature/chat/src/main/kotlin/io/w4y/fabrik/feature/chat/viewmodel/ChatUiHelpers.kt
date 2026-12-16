package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProject
import java.time.Instant
import java.time.OffsetDateTime
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale

/** Thinking levels offered by the thinking picker. */
val THINKING_LEVEL_OPTIONS: List<String> = listOf("off", "low", "medium", "high", "auto")

/** Access modes offered by the access-mode picker. */
val ACCESS_MODE_OPTIONS: List<String> = listOf("read-only", "ask", "auto", "full")

/** Filters project groups and their threads by a local search query. */
fun filterProjectsByQuery(projects: List<ProjectThreadsGroup>, query: String): List<ProjectThreadsGroup> {
    val needle = query.trim().lowercase(Locale.ROOT)
    if (needle.isEmpty()) return projects
    return projects.mapNotNull { group ->
        val projectMatches = projectMatchesQuery(group.project, needle)
        val matchingSessions = group.sessions.filter { sessionMatchesQuery(it, needle) }
        when {
            projectMatches -> group.copy(isExpanded = true)
            matchingSessions.isNotEmpty() -> group.copy(sessions = matchingSessions, isExpanded = true)
            else -> null
        }
    }
}

/** Human-friendly thread title: server title, then model, provider and finally a generic fallback. */
fun deriveThreadTitle(session: ACPSession): String =
    session.title.trim().ifEmpty { null }
        ?: session.model.trim().ifEmpty { null }
        ?: session.provider.trim().ifEmpty { null }
        ?: "New chat"

/** Basename of a repository path, accepting both POSIX and Windows separators. */
fun repoBasename(path: String): String {
    val normalized = path.trim().replace('\\', '/').trimEnd('/')
    if (normalized.isEmpty()) return ""
    return normalized.substringAfterLast('/').ifEmpty { "/" }
}

/** Display name for a project: repository basename first, then explicit title. */
fun projectDisplayName(project: CanvasProject): String =
    repoBasename(project.repoPath.orEmpty()).ifBlank { project.title.trim().ifBlank { "Project" } }

/** Formats an ISO-8601 timestamp as a short relative label such as `5m ago` or `Dec 16`. */
fun formatRelativeTime(isoTimestamp: String, now: Instant = Instant.now()): String {
    val timestamp = parseIsoInstant(isoTimestamp) ?: return ""
    val elapsedSeconds = now.epochSecond - timestamp.epochSecond
    return when {
        elapsedSeconds < SECONDS_PER_MINUTE -> "just now"
        elapsedSeconds < SECONDS_PER_HOUR -> "${elapsedSeconds / SECONDS_PER_MINUTE}m ago"
        elapsedSeconds < SECONDS_PER_DAY -> "${elapsedSeconds / SECONDS_PER_HOUR}h ago"
        elapsedSeconds < SECONDS_PER_WEEK -> "${elapsedSeconds / SECONDS_PER_DAY}d ago"
        else -> RELATIVE_DATE_FORMATTER.format(timestamp.atZone(ZoneOffset.UTC))
    }
}

/** Display label for a session's thinking level. */
fun thinkingLevelLabel(level: String): String = when (normalizeToken(level, "auto")) {
    "off" -> "Off"
    "low" -> "Low"
    "medium" -> "Medium"
    "high" -> "High"
    "auto" -> "Auto"
    else -> level.trim().replaceFirstChar { it.uppercase(Locale.ROOT) }
}

/** One-line explanation for a thinking level. */
fun thinkingLevelDescription(level: String): String = when (normalizeToken(level, "auto")) {
    "off" -> "Skip extended reasoning."
    "low" -> "Brief reasoning for simple tasks."
    "medium" -> "Balanced reasoning depth."
    "high" -> "Deep reasoning for complex work."
    "max" -> "Maximum reasoning depth."
    else -> "Let the agent pick the reasoning depth."
}

/** Repository path of the selected thread's project, or an empty string when unknown. */
fun selectedThreadRepoPath(state: ChatWorkspaceState): String {
    val selectedId = state.selectedSessionId ?: return ""
    val group = state.projects.firstOrNull { item -> item.sessions.any { it.id == selectedId } }
    return group?.project?.repoPath.orEmpty()
}

/** Display label for a session's access mode. */
fun accessModeLabel(mode: String): String = when (normalizeToken(mode, "ask")) {
    "read-only" -> "Read only"
    "ask" -> "Ask"
    "auto" -> "Auto"
    "full" -> "Full"
    else -> mode.trim().replaceFirstChar { it.uppercase(Locale.ROOT) }
}

/** Compact model label for pills: strips provider namespace prefixes and falls back to "Model". */
fun formatShortModelLabel(model: String): String {
    val trimmed = model.trim()
    if (trimmed.isEmpty()) return "Model"
    return trimmed.substringAfterLast('/').trim().ifEmpty { trimmed }
}

/** Placeholder for an empty composer: the thread title, or a neutral prompt for untitled chats. */
fun composerPlaceholder(session: ACPSession): String {
    val title = deriveThreadTitle(session).trim()
    val generic = session.title.isBlank() || title.isEmpty() || title.equals("New chat", ignoreCase = true)
    return if (generic) "Ask anything…" else "Message $title…"
}

/** One-line explanation for an access mode. */
fun accessModeDescription(mode: String): String = when (normalizeToken(mode, "ask")) {
    "read-only" -> "Read files and answers; never edit or run commands."
    "ask" -> "Ask for approval before edits and commands."
    "auto" -> "Apply edits and run commands without asking."
    else -> "Full access to files, commands and edits."
}

/** Short status line for the environment switcher card in the drawer. */
fun connectionStatusLabel(state: ConnectionState): String = when (state) {
    is ConnectionState.Connected -> "Connected"
    ConnectionState.Connecting -> "Connecting…"
    ConnectionState.Disconnected -> "Disconnected"
    ConnectionState.Revoked -> "Access revoked"
    is ConnectionState.Reconnecting -> "Reconnecting…"
    is ConnectionState.PinMismatch -> "Certificate mismatch"
    is ConnectionState.VersionMismatch -> "Version mismatch"
    is ConnectionState.Failed -> "Connection failed"
}

/** Status tone used for the connection dot and banners. */
fun connectionTone(state: ConnectionState): StatusTone = when (state) {
    is ConnectionState.Connected -> StatusTone.SUCCESS
    ConnectionState.Connecting, is ConnectionState.Reconnecting -> StatusTone.WARNING
    ConnectionState.Disconnected -> StatusTone.NEUTRAL
    ConnectionState.Revoked, is ConnectionState.PinMismatch, is ConnectionState.VersionMismatch,
    is ConnectionState.Failed -> StatusTone.DANGER
}

/** Which call to action the connection banner should show. */
enum class ConnectionBannerAction { RECONNECT, ENVIRONMENTS }

/** Banner content shown below the top bar for non-connected transport states. */
data class ConnectionBannerInfo(
    val title: String,
    val message: String,
    val tone: StatusTone,
    val action: ConnectionBannerAction,
    val actionLabel: String,
)

/** Maps a transport state to its banner, or null when the connection is healthy or idle. */
fun connectionBannerInfo(state: ConnectionState): ConnectionBannerInfo? = when (state) {
    is ConnectionState.Connected, ConnectionState.Connecting, ConnectionState.Disconnected -> null
    is ConnectionState.Reconnecting -> ConnectionBannerInfo(
        title = "Reconnecting…",
        message = "Attempt ${state.attempt} failed: ${state.lastError.ifBlank { "connection lost" }}. " +
            "Retrying in ${formatRetryDelay(state.nextRetryMs)}.",
        tone = StatusTone.WARNING,
        action = ConnectionBannerAction.RECONNECT,
        actionLabel = "Reconnect",
    )

    ConnectionState.Revoked -> ConnectionBannerInfo(
        title = "Access revoked",
        message = "This device's access was revoked. Pair it again from Environments.",
        tone = StatusTone.DANGER,
        action = ConnectionBannerAction.ENVIRONMENTS,
        actionLabel = "Environments",
    )

    is ConnectionState.PinMismatch -> ConnectionBannerInfo(
        title = "Certificate mismatch",
        message = "The server certificate changed (expected ${shortFingerprint(state.expected)}, " +
            "got ${shortFingerprint(state.actual)}). Re-pair to trust the new certificate.",
        tone = StatusTone.DANGER,
        action = ConnectionBannerAction.ENVIRONMENTS,
        actionLabel = "Environments",
    )

    is ConnectionState.VersionMismatch -> ConnectionBannerInfo(
        title = "Version mismatch",
        message = "Server version ${state.serverVersion.ifBlank { "unknown" }} is not compatible with this app.",
        tone = StatusTone.DANGER,
        action = ConnectionBannerAction.ENVIRONMENTS,
        actionLabel = "Environments",
    )

    is ConnectionState.Failed -> ConnectionBannerInfo(
        title = "Connection failed",
        message = state.message.ifBlank { "The connection failed." },
        tone = StatusTone.DANGER,
        action = ConnectionBannerAction.RECONNECT,
        actionLabel = "Reconnect",
    )
}

private const val SECONDS_PER_MINUTE = 60L
private const val SECONDS_PER_HOUR = 3_600L
private const val SECONDS_PER_DAY = 86_400L
private const val SECONDS_PER_WEEK = 604_800L
private const val FINGERPRINT_PREVIEW_LENGTH = 12
private val RELATIVE_DATE_FORMATTER: DateTimeFormatter = DateTimeFormatter.ofPattern("MMM d", Locale.US)

private fun projectMatchesQuery(project: CanvasProject, needle: String): Boolean =
    project.title.lowercase(Locale.ROOT).contains(needle) ||
        projectDisplayName(project).lowercase(Locale.ROOT).contains(needle) ||
        project.repoPath.orEmpty().lowercase(Locale.ROOT).contains(needle)

private fun sessionMatchesQuery(session: ACPSession, needle: String): Boolean {
    val haystacks = listOf(
        session.id,
        session.title,
        deriveThreadTitle(session),
        session.provider,
        session.model,
        session.agent,
        session.worktreeBranch,
    )
    return haystacks.any { it.lowercase(Locale.ROOT).contains(needle) }
}

private fun normalizeToken(raw: String, fallback: String): String =
    raw.trim().lowercase(Locale.ROOT).ifEmpty { fallback }

private fun parseIsoInstant(raw: String): Instant? {
    val text = raw.trim()
    if (text.isEmpty()) return null
    return try {
        Instant.parse(text)
    } catch (_: DateTimeParseException) {
        try {
            OffsetDateTime.parse(text).toInstant()
        } catch (_: DateTimeParseException) {
            null
        }
    }
}

private fun formatRetryDelay(delayMs: Long): String {
    val safe = delayMs.coerceAtLeast(0L)
    return if (safe >= 1_000L) "${safe / 1_000L}s" else "${safe}ms"
}

private fun shortFingerprint(fingerprint: String): String {
    val trimmed = fingerprint.trim()
    if (trimmed.length <= FINGERPRINT_PREVIEW_LENGTH) return trimmed.ifBlank { "unknown" }
    return "${trimmed.take(FINGERPRINT_PREVIEW_LENGTH)}…"
}
