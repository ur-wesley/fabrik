package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.protocol.CanvasProjectFile
import io.w4y.fabrik.core.protocol.ChatMCPStatus
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.ChatSessionToolsState
import io.w4y.fabrik.core.protocol.SLASH_COMMANDS
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ComposerPopupHelpersTest {
    private val files = listOf(
        CanvasProjectFile(path = "app/src/Main.kt", dir = "app/src", name = "Main.kt"),
        CanvasProjectFile(path = "README.md", dir = "", name = "README.md"),
    )
    private val tools = ChatSessionToolsState(
        mcp = listOf(
            ChatMCPStatus(name = "serena", transport = "stdio"),
            ChatMCPStatus(name = "", transport = "ignored"),
        ),
    )

    @Test
    fun mentionOptionsGroupFilesAgentsMcpHints() {
        val options = buildMentionOptions("", files, tools)
        assertTrue(options.any { it.kind == MentionKind.FILE && it.handle == "@app/src/Main.kt" })
        assertTrue(options.any { it.kind == MentionKind.AGENT && it.handle == "@canvas-planner" })
        assertTrue(options.any { it.kind == MentionKind.MCP && it.handle == "@mcp:serena" })
        assertTrue(options.any { it.kind == MentionKind.HINT && it.handle == "@diff" })
        val manyFiles = (1..12).map { CanvasProjectFile(path = "f$it.txt", dir = "", name = "f$it.txt") }
        val limited = buildMentionOptions("", manyFiles, null)
        assertEquals(MAX_MENTION_FILES, limited.count { it.kind == MentionKind.FILE })
    }

    @Test
    fun mentionOptionsFilterByQuery() {
        assertEquals(
            listOf("@canvas-planner"),
            buildMentionOptions("planner", files, tools)
                .filter { it.kind == MentionKind.AGENT }
                .map { it.handle },
        )
        val mcp = buildMentionOptions("serena", files, tools)
        assertEquals(listOf("@mcp:serena"), mcp.map { it.handle })
        val hint = buildMentionOptions("diff", files, tools)
        assertTrue(hint.any { it.kind == MentionKind.HINT && it.handle == "@diff" })
        val file = buildMentionOptions("Main.kt", files, tools)
        assertEquals(listOf("@app/src/Main.kt"), file.filter { it.kind == MentionKind.FILE }.map { it.handle })
        assertTrue(buildMentionOptions("zzz-nothing", files, tools).isEmpty())
    }

    @Test
    fun slashPickFillsDraftOrRunsClearImmediately() {
        val plan = SLASH_COMMANDS.first { it.id == "plan" }
        val planPick = resolveSlashPick(plan)
        assertEquals("/plan ", planPick.draft)
        assertFalse(planPick.runImmediately)
        val clear = SLASH_COMMANDS.first { it.id == "clear" }
        val clearPick = resolveSlashPick(clear)
        assertNull(clearPick.draft)
        assertTrue(clearPick.runImmediately)
    }

    @Test
    fun reorderTargetsMoveAdjacentItems() {
        val items = listOf("q1", "q2", "q3").map { ChatQueueItem(id = it, body = it) }
        assertEquals("q1", reorderBeforeIdForDirection(items, "q2", -1))
        assertEquals("q3", reorderBeforeIdForDirection(items, "q1", 1))
        assertEquals("", reorderBeforeIdForDirection(items, "q2", 1))
        assertNull(reorderBeforeIdForDirection(items, "q1", -1))
        assertNull(reorderBeforeIdForDirection(items, "q3", 1))
        assertNull(reorderBeforeIdForDirection(items, "missing", 1))
        assertNull(reorderBeforeIdForDirection(items, "q2", 0))
    }

    @Test
    fun draftInsertTriggersForSlashAndMention() {
        assertEquals("/", prependSlashDraft(""))
        assertEquals("/hello", prependSlashDraft("hello"))
        assertEquals("/clear", prependSlashDraft("/clear"))
        assertEquals("@", appendMentionDraft(""))
        assertEquals("hi @", appendMentionDraft("hi"))
        assertEquals("hi @", appendMentionDraft("hi "))
    }
}
