package io.w4y.fabrik.core.chat.reducer

import java.time.Instant

/**
 * Immutable turn ordering guard, ported from the desktop `chat-turn-guard.ts`.
 *
 * A turn is identified by its id. Within a turn, patches carry an index rising from 0, so a patch is
 * accepted only when its index is past the last one accepted for that turn. Patches of a finished turn,
 * or of a turn older than the newest one known, are dropped. A newer turn starts a new turn even when the
 * previous turn's done has not arrived yet.
 */
data class TurnGuard(
    val currentTurnId: String = "",
    val lastIndex: Int = -1,
    val latestTurnKey: String = "",
    val finishedTurnIds: List<String> = emptyList(),
) {
    /** True when a patch with [index] for [turnId] should be folded. */
    fun accepts(turnId: String, index: Int): Boolean {
        if (turnId.isEmpty()) return index > lastIndex
        if (turnId in finishedTurnIds) return false
        if (turnId == currentTurnId) return index > lastIndex
        if (latestTurnKey.isEmpty()) return true
        val key = turnOrderKey(turnId) ?: return true
        return key > latestTurnKey
    }

    /** Records an accepted patch. Returns this guard unchanged when the patch is refused. */
    fun record(turnId: String, index: Int): TurnGuard {
        if (!accepts(turnId, index)) return this
        if (turnId.isEmpty()) return copy(lastIndex = index)
        val key = turnOrderKey(turnId)
        val latest = newestKey(latestTurnKey, key)
        val superseded = if (currentTurnId.isNotEmpty() && currentTurnId != turnId) {
            appendFinished(finishedTurnIds, currentTurnId)
        } else {
            finishedTurnIds - turnId
        }
        return copy(
            currentTurnId = turnId,
            lastIndex = index,
            latestTurnKey = latest,
            finishedTurnIds = superseded,
        )
    }

    /** Marks [turnId] as finished. An empty id ends whichever turn is current without banning that id. */
    fun finish(turnId: String): TurnGuard {
        if (turnId.isEmpty()) {
            return copy(currentTurnId = "", lastIndex = -1)
        }
        val finished = appendFinished(finishedTurnIds, turnId)
        return if (turnId == currentTurnId) {
            copy(currentTurnId = "", lastIndex = -1, finishedTurnIds = finished)
        } else {
            copy(finishedTurnIds = finished)
        }
    }

    /**
     * Adopts the backend's view of the session after a history load or resync.
     * When the snapshot is not active, the current turn (if any) is recorded as finished.
     */
    fun adoptSnapshot(turnId: String, active: Boolean, lastIndex: Int): TurnGuard {
        val latest = if (turnId.isEmpty()) latestTurnKey else newestKey(latestTurnKey, turnOrderKey(turnId))
        if (active) {
            if (turnId.isEmpty()) return copy(lastIndex = lastIndex, latestTurnKey = latest)
            return copy(
                currentTurnId = turnId,
                lastIndex = lastIndex,
                latestTurnKey = latest,
                finishedTurnIds = finishedTurnIds - turnId,
            )
        }
        val finished = when {
            turnId.isNotEmpty() -> appendFinished(finishedTurnIds, turnId)
            currentTurnId.isNotEmpty() -> appendFinished(finishedTurnIds, currentTurnId)
            else -> finishedTurnIds
        }
        val clearingCurrent = turnId.isEmpty() || turnId == currentTurnId
        return copy(
            currentTurnId = if (clearingCurrent) "" else currentTurnId,
            lastIndex = if (clearingCurrent) -1 else lastIndex,
            latestTurnKey = latest,
            finishedTurnIds = finished,
        )
    }

    private fun appendFinished(ids: List<String>, turnId: String): List<String> =
        (ids - turnId + turnId).takeLast(FINISHED_CAP)

    private fun newestKey(current: String, key: String?): String = when {
        key == null -> current
        current.isEmpty() -> key
        else -> maxOf(current, key)
    }

    companion object {
        private const val FINISHED_CAP = 64
        private val TURN_ID_PATTERN = Regex("""^(.+?)(?:\.(\d+))?Z$""")

        /**
         * Orders RFC3339Nano turn ids (fraction padded to nine digits) so timestamps compare correctly.
         * Returns null for opaque ids, which are then treated as newer whenever they differ.
         */
        fun turnOrderKey(turnId: String): String? {
            val match = TURN_ID_PATTERN.matchEntire(turnId) ?: return null
            val epochSecond = runCatching { Instant.parse(match.groupValues[1] + "Z").epochSecond }
                .getOrNull() ?: return null
            val fraction = match.groupValues[2].padEnd(9, '0').take(9)
            return "%015d.%s".format(epochSecond, fraction)
        }
    }
}
