package io.w4y.fabrik.core.designsystem.components

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

class FabrikGlassOverlayStateTest {
    @Test
    fun registerUpdateAndRemoveManageStackEntries() {
        val state = FabrikGlassOverlayState()
        assertTrue(state.entries.isEmpty())
        assertNull(state.top())
        assertFalse(state.dismissTop())

        val dialog = state.register(FabrikGlassOverlayKind.DIALOG)
        val menu = state.register(FabrikGlassOverlayKind.MENU)
        assertEquals(listOf(dialog, menu), state.entries)
        assertEquals(2, state.entries.size)
        assertSame(menu, state.top())
        assertTrue(state.isTop(menu))
        assertFalse(state.isTop(dialog))
        assertTrue(dialog.id < menu.id)

        var dismissed = 0
        state.update(entry = dialog, onDismissRequest = { dismissed = 1 }, content = {})
        assertTrue(state.isTop(menu))
        assertTrue(state.dismissTop())
        assertEquals(0, dismissed)
        assertTrue(state.remove(menu))
        assertFalse(state.remove(menu))
        assertSame(dialog, state.top())
        assertTrue(state.dismissTop())
        assertEquals(1, dismissed)
    }

    @Test
    fun updateMutatesEntryFieldsAndIgnoresRemovedEntries() {
        val state = FabrikGlassOverlayState()
        val sheet = state.register(FabrikGlassOverlayKind.SHEET)
        val anchor = Rect(10f, 20f, 30f, 40f)
        var taps = 0
        state.update(
            entry = sheet,
            onDismissRequest = { taps += 1 },
            content = {},
            anchorRect = anchor,
            dismissOnBackPress = false,
            dismissOnClickOutside = false,
        )
        assertEquals(anchor, sheet.anchorRect)
        assertFalse(sheet.dismissOnBackPress)
        assertFalse(sheet.dismissOnClickOutside)
        sheet.onDismissRequest()
        assertEquals(1, taps)

        assertTrue(state.remove(sheet))
        val before = sheet.onDismissRequest
        state.update(entry = sheet, onDismissRequest = { taps = 99 }, content = {})
        assertSame(before, sheet.onDismissRequest)
        assertEquals(1, taps)
    }

    @Test
    fun dismissTopIsLifo() {
        val state = FabrikGlassOverlayState()
        val order = mutableListOf<String>()
        val first = state.register(FabrikGlassOverlayKind.DIALOG)
        state.update(first, { order += "first" }, {})
        val second = state.register(FabrikGlassOverlayKind.SHEET)
        state.update(second, { order += "second" }, {})
        state.dismissTop()
        assertEquals(listOf("second"), order)
        assertTrue(state.remove(second))
        state.dismissTop()
        assertEquals(listOf("second", "first"), order)
    }

    @Test
    fun menuPositionFitsBelowAnchorAlignedToEndEdge() {
        val pos = FabrikGlassLayout.menuPosition(
            anchor = Rect(800f, 100f, 848f, 148f),
            menuSize = Size(200f, 300f),
            rootSize = Size(1080f, 2400f),
            marginPx = 12f,
            gapPx = 4f,
        )
        assertEquals(Offset(648f, 152f), pos)
    }

    @Test
    fun menuPositionFlipsAboveWhenNoRoomBelow() {
        val pos = FabrikGlassLayout.menuPosition(
            anchor = Rect(800f, 2200f, 848f, 2248f),
            menuSize = Size(200f, 300f),
            rootSize = Size(1080f, 2400f),
            marginPx = 12f,
            gapPx = 4f,
        )
        assertEquals(Offset(648f, 1896f), pos)
    }

    @Test
    fun menuPositionClampsInsideRootMargins() {
        val rightEdge = FabrikGlassLayout.menuPosition(
            anchor = Rect(1000f, 100f, 1070f, 148f),
            menuSize = Size(200f, 300f),
            rootSize = Size(1080f, 2400f),
            marginPx = 12f,
            gapPx = 4f,
        )
        assertEquals(868f, rightEdge.x)
        assertEquals(152f, rightEdge.y)

        val leftEdge = FabrikGlassLayout.menuPosition(
            anchor = Rect(20f, 100f, 100f, 148f),
            menuSize = Size(200f, 300f),
            rootSize = Size(1080f, 2400f),
            marginPx = 12f,
            gapPx = 4f,
        )
        assertEquals(12f, leftEdge.x)
    }

    @Test
    fun menuPositionClampsVerticallyWhenMenuTallerThanAvailableSpace() {
        val pos = FabrikGlassLayout.menuPosition(
            anchor = Rect(100f, 200f, 148f, 248f),
            menuSize = Size(200f, 480f),
            rootSize = Size(1080f, 500f),
            marginPx = 12f,
            gapPx = 4f,
        )
        assertEquals(12f, pos.x)
        assertEquals(12f, pos.y)
    }
}
