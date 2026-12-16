package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.reducer.TurnGuard
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatTurnGuardTest {
    @Test
    fun acceptsRisingIndexesForCurrentTurnAndDropsDuplicates() {
        var guard = TurnGuard()
        assertTrue(guard.accepts("turn-1", 0))
        guard = guard.record("turn-1", 0)
        assertTrue(guard.accepts("turn-1", 1))
        assertFalse(guard.accepts("turn-1", 0))
        guard = guard.record("turn-1", 1)
        assertEquals(1, guard.lastIndex)
        assertFalse(guard.accepts("turn-1", 1))
    }

    @Test
    fun finishedTurnsAreDroppedAndNewTurnsAccepted() {
        var guard = TurnGuard().record("turn-1", 0)
        guard = guard.finish("turn-1")
        assertFalse(guard.accepts("turn-1", 1))
        assertFalse(guard.accepts("turn-1", 5))
        assertTrue(guard.accepts("turn-2", 0))
    }

    @Test
    fun newerTimestampTurnSupersedesOlderAndOlderIsDropped() {
        val first = "2026-12-16T10:00:00Z"
        val second = "2026-12-16T10:00:01Z"
        var guard = TurnGuard().record(first, 0)
        assertTrue(guard.accepts(second, 0))
        guard = guard.record(second, 0)
        assertFalse(guard.accepts(first, 1))
        assertFalse(guard.accepts(first, 99))
        assertTrue(guard.accepts("2026-12-16T10:00:02Z", 0))
    }

    @Test
    fun opaqueTurnIdsCompareAsNewerWhenDifferent() {
        var guard = TurnGuard().record("alpha", 0)
        assertTrue(guard.accepts("beta", 0))
        guard = guard.record("beta", 0)
        assertFalse(guard.accepts("alpha", 1))
        assertFalse(guard.accepts("beta", 0))
        assertTrue(guard.accepts("beta", 1))
    }

    @Test
    fun adoptSnapshotActiveSetsLastIndexAndGuardsLowerPatches() {
        var guard = TurnGuard().adoptSnapshot("turn-1", active = true, lastIndex = 5)
        assertEquals(5, guard.lastIndex)
        assertFalse(guard.accepts("turn-1", 4))
        assertFalse(guard.accepts("turn-1", 5))
        assertTrue(guard.accepts("turn-1", 6))
        guard = guard.record("turn-1", 6)
        assertEquals(6, guard.lastIndex)
    }

    @Test
    fun adoptSnapshotInactiveFinishesCurrentTurn() {
        var guard = TurnGuard().adoptSnapshot("turn-1", active = true, lastIndex = 3)
        guard = guard.adoptSnapshot("turn-1", active = false, lastIndex = 3)
        assertFalse(guard.accepts("turn-1", 4))
        assertTrue(guard.accepts("turn-2", 0))
    }

    @Test
    fun adoptSnapshotInactiveWithoutTurnIdFinishesCurrentTurn() {
        var guard = TurnGuard().record("turn-1", 2)
        guard = guard.adoptSnapshot("", active = false, lastIndex = -1)
        assertEquals("", guard.currentTurnId)
        assertEquals(-1, guard.lastIndex)
        assertFalse(guard.accepts("turn-1", 3))
        assertTrue(guard.accepts("turn-2", 0))
    }

    @Test
    fun emptyTurnIdOrdersByIndexOnly() {
        var guard = TurnGuard().record("", 0)
        assertFalse(guard.accepts("", 0))
        assertTrue(guard.accepts("", 1))
        guard = guard.finish("")
        assertEquals(-1, guard.lastIndex)
        assertTrue(guard.accepts("", 0))
    }

    @Test
    fun finishedHistoryIsBoundedToCap() {
        var guard = TurnGuard()
        for (i in 0 until 70) {
            guard = guard.finish("turn-$i")
        }
        assertEquals(64, guard.finishedTurnIds.size)
        assertTrue(guard.finishedTurnIds.contains("turn-69"))
        assertFalse(guard.finishedTurnIds.contains("turn-0"))
    }

    @Test
    fun turnOrderKeyPadsFractionsAndRejectsOpaqueIds() {
        val half = TurnGuard.turnOrderKey("2026-12-16T10:00:00.5Z")
        val small = TurnGuard.turnOrderKey("2026-12-16T10:00:00.05Z")
        val exact = TurnGuard.turnOrderKey("2026-12-16T10:00:00Z")
        assertTrue(half != null && small != null && exact != null)
        assertTrue(half > small)
        assertTrue(small > exact)
        assertNull(TurnGuard.turnOrderKey("turn-1"))
    }
}
