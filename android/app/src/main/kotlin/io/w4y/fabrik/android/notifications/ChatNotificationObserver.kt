package io.w4y.fabrik.android.notifications

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.feature.chat.viewmodel.deriveThreadTitle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/** Destination for background chat alerts; production implementation posts Android notifications. */
fun interface ChatNotificationSink {
    /** Posts one alert for [sessionId] titled [title] with a privacy-safe [message]. */
    fun notify(
        sessionId: String,
        title: String,
        kind: NotificationEventKind,
        message: String,
    )
}

/**
 * Translates live chat events into background notifications.
 *
 * Pure Kotlin and coroutine-friendly: the observer only reads the preferences and workspace state
 * flows and calls [ChatNotificationSink], so every rule can be unit-tested without Android.
 */
class ChatNotificationObserver(
    private val preferencesStore: NotificationPreferencesStore,
    private val isAppForeground: StateFlow<Boolean>,
    private val workspaceState: StateFlow<ChatWorkspaceState>,
    private val sink: ChatNotificationSink,
    private val nowEpochMs: () -> Long = System::currentTimeMillis,
) {
    private val seenPromptIds = LinkedHashSet<String>()

    /** Collects [events] until the returned job is cancelled. */
    fun observe(scope: CoroutineScope, events: Flow<FabrikEvent>): Job =
        scope.launch { events.collect(::handleEvent) }

    /** Applies one event to the notification policy. */
    @Synchronized
    fun handleEvent(event: FabrikEvent) {
        val signal = signalFor(event) ?: return
        val preferences = preferencesStore.preferences.value
        if (!preferences.shouldNotify(nowEpochMs(), isAppForeground.value, signal.kind)) return
        val dedupKey = signal.dedupKey
        if (dedupKey != null && !rememberPrompt(dedupKey)) return
        sink.notify(
            sessionId = signal.sessionId,
            title = resolveTitle(signal.sessionId),
            kind = signal.kind,
            message = signal.message,
        )
    }

    private fun signalFor(event: FabrikEvent): NotificationSignal? = when (event) {
        is FabrikEvent.ChatDone -> NotificationSignal(
            sessionId = event.payload.sessionId,
            kind = NotificationEventKind.REPLY_DONE,
            message = MESSAGE_REPLY_READY,
            dedupKey = null,
        )

        is FabrikEvent.ChatError -> if (event.payload.rejected) {
            null
        } else {
            NotificationSignal(
                sessionId = event.payload.sessionId,
                kind = NotificationEventKind.TURN_ERROR,
                message = MESSAGE_TURN_FAILED,
                dedupKey = null,
            )
        }

        is FabrikEvent.ChatPatch -> pendingPromptSignal(event.payload)
        else -> null
    }

    private fun pendingPromptSignal(payload: CanvasChatPatchEvent): NotificationSignal? {
        val patch = payload.event
        if (patch.status.trim().lowercase() != STATUS_PENDING) return null
        patch.permission?.let { permission ->
            val id = permission.id.ifBlank { patch.taskId }.ifBlank {
                "perm-${payload.turnId}-${payload.index}"
            }
            return NotificationSignal(
                sessionId = payload.sessionId,
                kind = NotificationEventKind.NEEDS_ATTENTION,
                message = MESSAGE_WAITING_APPROVAL,
                dedupKey = "permission:$id",
            )
        }
        patch.question?.let { question ->
            val id = question.id.ifBlank { patch.taskId }.ifBlank {
                "question-${payload.turnId}-${payload.index}"
            }
            return NotificationSignal(
                sessionId = payload.sessionId,
                kind = NotificationEventKind.NEEDS_ATTENTION,
                message = MESSAGE_WAITING_ANSWER,
                dedupKey = "question:$id",
            )
        }
        return null
    }

    private fun rememberPrompt(key: String): Boolean {
        val added = seenPromptIds.add(key)
        if (added && seenPromptIds.size > MAX_REMEMBERED_PROMPTS) {
            val iterator = seenPromptIds.iterator()
            if (iterator.hasNext()) {
                iterator.next()
                iterator.remove()
            }
        }
        return added
    }

    private fun resolveTitle(sessionId: String): String {
        val state = workspaceState.value
        val session = state.projects
            .asSequence()
            .flatMap { group -> group.sessions.asSequence() }
            .firstOrNull { it.id == sessionId }
            ?: state.thread?.session?.takeIf { it.id == sessionId }
        val title = session?.let(::deriveThreadTitle)?.trim().orEmpty()
        return title.ifBlank { FALLBACK_TITLE }
    }

    private data class NotificationSignal(
        val sessionId: String,
        val kind: NotificationEventKind,
        val message: String,
        val dedupKey: String?,
    )

    companion object {
        const val FALLBACK_TITLE = "Fabrik Chat"
        const val MESSAGE_REPLY_READY = "Reply ready"
        const val MESSAGE_WAITING_APPROVAL = "Waiting for your approval"
        const val MESSAGE_WAITING_ANSWER = "Waiting for your answer"
        const val MESSAGE_TURN_FAILED = "Turn failed"

        private const val STATUS_PENDING = "pending"
        private const val MAX_REMEMBERED_PROMPTS = 200
    }
}
