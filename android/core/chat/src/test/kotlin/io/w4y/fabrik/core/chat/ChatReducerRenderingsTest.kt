package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.model.CompactionNotice
import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.ActiveChatTurn
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.SuggestedAction
import io.w4y.fabrik.core.protocol.TodoItem
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class ChatReducerRenderingsTest {
    @Test
    fun foldsHtmlRenderSuggestedActionsCompactionAndTodos() {
        var state = selectedWorkspace()
        val ref = HTMLRenderRef(id = "hr_0123456789ab", title = "Issue mix", height = 280)
        state = state.event(
            chatPatch(PatchEvent(kind = "html_render", htmlRender = ref), index = 0),
        )
        state = state.event(
            chatPatch(PatchEvent(kind = "html_render", htmlRender = ref), index = 1),
        )
        assertEquals(listOf("hr_0123456789ab"), state.thread?.liveTurn?.htmlRenders?.map { it.id })

        state = state.event(
            chatPatch(
                PatchEvent(
                    kind = "suggested_actions",
                    suggestedActions = listOf(
                        SuggestedAction(id = "a1", label = "A", prompt = "Do A"),
                        SuggestedAction(id = "a2", label = "B", prompt = "Do B"),
                    ),
                ),
                index = 2,
            ),
        )
        state = state.event(
            chatPatch(
                PatchEvent(
                    kind = "suggested_actions",
                    suggestedActions = listOf(
                        SuggestedAction(id = "a2", label = "B", prompt = "Do B"),
                        SuggestedAction(id = "a3", label = "C", prompt = "Do C"),
                    ),
                ),
                index = 3,
            ),
        )
        assertEquals(
            listOf("Do A", "Do B", "Do C"),
            state.thread?.liveTurn?.suggestedActions?.map { it.prompt },
        )

        state = state.event(
            chatPatch(
                PatchEvent(kind = "compaction", title = "Compacting context…", status = "running"),
                index = 4,
            ),
        )
        assertEquals(
            CompactionNotice(label = "Compacting context…", detail = "", running = true),
            state.thread?.liveTurn?.compaction,
        )
        state = state.event(
            chatPatch(
                PatchEvent(
                    kind = "compaction",
                    title = "Context compacted",
                    detail = "185k tokens",
                    status = "compacted",
                ),
                index = 5,
            ),
        )
        assertEquals(
            CompactionNotice(label = "Context compacted", detail = "185k tokens", running = false),
            state.thread?.liveTurn?.compaction,
        )

        val todos = listOf(TodoItem(id = "t1", content = "Ship it", status = "in_progress"))
        state = state.event(chatPatch(PatchEvent(kind = "todos", todos = todos), index = 6))
        assertEquals(listOf("t1"), state.thread?.liveTurn?.todos?.map { it.id })
        assertEquals(listOf("t1"), state.thread?.latestTodos?.map { it.id })

        state = state.event(
            FabrikEvent.ChatDone(
                9L,
                CanvasChatDoneEvent(sessionId = "sess-1", turnId = "turn-1"),
            ),
        )
        assertTrue(state.thread?.liveTurn?.isDone == true)
        assertEquals(listOf("t1"), state.thread?.latestTodos?.map { it.id })

        state = state.event(
            chatPatch(
                PatchEvent(kind = "todos", todos = emptyList()),
                turnId = "turn-2",
                index = 0,
            ),
        )
        assertTrue(state.thread?.latestTodos.orEmpty().isEmpty())
    }

    @Test
    fun artifactsLoadFromSnapshotsAndRetainAcrossHistoryRefresh() {
        val artifact = CanvasChatArtifact(
            id = "cca-1",
            sessionId = "sess-1",
            messageId = "m2",
            kind = "plan",
            title = "Plan",
            path = "docs/plan.md",
        )
        var state = selectedWorkspace()
        state = state.apply(
            ChatAction.ThreadSnapshotsLoaded(
                sessionId = "sess-1",
                messages = listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "Hi")),
                artifacts = listOf(artifact),
            ),
        )
        assertEquals(listOf("cca-1"), state.thread?.artifacts?.map { it.id })

        state = state.apply(
            ChatAction.ArtifactsLoaded("sess-1", listOf(artifact.copy(revision = 2))),
        )
        assertEquals(2, state.thread?.artifacts?.single()?.revision)

        state = state.apply(
            ChatAction.HistoryRefreshed(
                sessionId = "sess-1",
                messages = listOf(ChatMessage(id = "m1", sessionId = "sess-1", role = "user", body = "Hi")),
                artifacts = null,
            ),
        )
        assertEquals(2, state.thread?.artifacts?.single()?.revision)
    }

    @Test
    fun activeTurnReplayRestoresRenderingsActionsCompactionAndTodos() {
        val turn = ActiveChatTurn(
            turnId = "turn-1",
            startedAt = "2026-12-16T10:00:00Z",
            events = listOf(
                PatchEvent(
                    kind = "html_render",
                    htmlRender = HTMLRenderRef(id = "hr_0123456789ab", title = "Chart", height = 300),
                ),
                PatchEvent(
                    kind = "suggested_actions",
                    suggestedActions = listOf(SuggestedAction(id = "a1", label = "A", prompt = "Do A")),
                ),
                PatchEvent(kind = "compaction", title = "Compacting context…", status = "running"),
                PatchEvent(
                    kind = "todos",
                    todos = listOf(TodoItem(id = "t1", content = "Ship", status = "completed")),
                ),
            ),
            lastIndex = 3,
            active = true,
        )
        val artifact = CanvasChatArtifact(id = "cca-1", sessionId = "sess-1", messageId = "m1")
        val state = selectedWorkspace().apply(
            ChatAction.ThreadSnapshotsLoaded(
                sessionId = "sess-1",
                activeTurn = turn,
                artifacts = listOf(artifact),
            ),
        )
        val thread = assertNotNull(state.thread)
        val live = assertNotNull(thread.liveTurn)
        assertEquals(listOf("hr_0123456789ab"), live.htmlRenders.map { it.id })
        assertEquals(listOf("Do A"), live.suggestedActions.map { it.prompt })
        assertEquals(CompactionNotice("Compacting context…", "", true), live.compaction)
        assertEquals(listOf("t1"), live.todos.map { it.id })
        assertEquals(listOf("t1"), thread.latestTodos.map { it.id })
        assertEquals(listOf("cca-1"), thread.artifacts.map { it.id })
        assertFalse(live.isDone)
    }
}
