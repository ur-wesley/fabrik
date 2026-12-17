package io.w4y.fabrik.core.chat.reducer

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.LiveTurnState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.chat.model.ThreadState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatQueueEvent
import io.w4y.fabrik.core.protocol.ChatMessage

/** Reconciles thread snapshots (history, active turn, queue) into the immutable thread state. */
internal object TurnReconciler {
    fun isSelected(state: ChatWorkspaceState, thread: ThreadState, sessionId: String): Boolean =
        state.selectedSessionId == sessionId && thread.session.id == sessionId

    fun findSession(groups: List<ProjectThreadsGroup>, sessionId: String): ACPSession? =
        groups.asSequence().flatMap { it.sessions.asSequence() }.firstOrNull { it.id == sessionId }

    fun refreshSelectedSessionFromGroups(
        thread: ThreadState?,
        groups: List<ProjectThreadsGroup>,
    ): ThreadState? {
        if (thread == null) return null
        val session = findSession(groups, thread.session.id) ?: return thread
        return if (session == thread.session) thread else thread.copy(session = session)
    }

    /** Replaces history and reconciles the live turn/queue with what the server reports. */
    fun reconcileSnapshot(
        thread: ThreadState,
        messages: List<ChatMessage>,
        activeTurn: ActiveChatTurn?,
        queue: CanvasChatQueueEvent?,
        artifacts: List<CanvasChatArtifact>?,
        limit: Int?,
        reconcileTurn: Boolean,
    ): ThreadState {
        val effectiveLimit = (limit ?: thread.historyLimit).coerceAtLeast(1)
        val withQueue = if (queue == null) {
            thread
        } else {
            thread.copy(queue = queue.items, queuePaused = queue.paused, canSteer = queue.canSteer)
        }
        val base = withQueue.copy(
            messages = messages,
            artifacts = artifacts ?: withQueue.artifacts,
            isLoadingHistory = false,
            historyLimit = effectiveLimit,
            canLoadMore = messages.size >= effectiveLimit,
        )
        if (!reconcileTurn) return base
        if (activeTurn != null && activeTurn.active && activeTurn.turnId.isNotEmpty()) {
            return reconcileActiveTurn(base, activeTurn)
        }
        val turnId = activeTurn?.turnId.orEmpty()
        val existing = base.liveTurn
        if (existing != null && shouldKeepPendingTurn(existing, turnId)) {
            return keepPendingTurn(base, existing)
        }
        val snapshotLast = activeTurn?.lastIndex ?: -1
        return base.copy(
            liveTurn = null,
            pendingPermissions = base.pendingPermissions.filter { it.id in base.forwardedPermissionIds },
            pendingQuestions = emptyList(),
            turnGuard = base.turnGuard.adoptSnapshot(turnId, active = false, lastIndex = snapshotLast),
        )
    }

    private fun shouldKeepPendingTurn(existing: LiveTurnState, snapshotTurnId: String): Boolean =
        !existing.isDone && existing.hasPendingRefresh && existing.turnId != snapshotTurnId

    private fun keepPendingTurn(thread: ThreadState, existing: LiveTurnState): ThreadState {
        // The refresh only needed the persisted history for a turn we are already following; an
        // empty or unrelated turn snapshot must not wipe it.
        val guard = if (existing.turnId.isEmpty()) {
            thread.turnGuard
        } else {
            thread.turnGuard.adoptSnapshot(existing.turnId, active = true, lastIndex = existing.lastIndex)
        }
        return thread.copy(liveTurn = existing.copy(hasPendingRefresh = false), turnGuard = guard)
    }

    private fun reconcileActiveTurn(thread: ThreadState, turn: ActiveChatTurn): ThreadState {
        val existing = thread.liveTurn
        if (existing != null && existing.turnId == turn.turnId && !existing.isDone) {
            val mergedLast = maxOf(existing.lastIndex, turn.lastIndex)
            return thread.copy(
                liveTurn = existing.copy(
                    lastIndex = mergedLast,
                    hasPendingRefresh = false,
                    startedAt = existing.startedAt ?: turn.startedAt.ifEmpty { null },
                ),
                turnGuard = thread.turnGuard.adoptSnapshot(turn.turnId, active = true, lastIndex = mergedLast),
            )
        }
        val replayed = PatchFolder.replayTurn(turn)
        val latestTodos = if (replayed.liveTurn.todos.isNotEmpty()) {
            replayed.liveTurn.todos
        } else {
            thread.latestTodos
        }
        val forwardedPermissions = thread.pendingPermissions.filter {
            it.id in thread.forwardedPermissionIds && replayed.permissions.none { pending -> pending.id == it.id }
        }
        return thread.copy(
            liveTurn = replayed.liveTurn.copy(hasPendingRefresh = false),
            pendingPermissions = replayed.permissions + forwardedPermissions,
            pendingQuestions = replayed.questions,
            latestTodos = latestTodos,
            turnGuard = thread.turnGuard.adoptSnapshot(turn.turnId, active = true, lastIndex = turn.lastIndex),
        )
    }
}
