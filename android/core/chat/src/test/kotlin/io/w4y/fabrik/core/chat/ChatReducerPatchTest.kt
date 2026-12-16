package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.model.ToolStepState
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.TodoItem
import io.w4y.fabrik.core.protocol.ToolEditEvent
import io.w4y.fabrik.core.protocol.ToolExecEvent
import io.w4y.fabrik.core.protocol.ToolLocation
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatReducerPatchTest {
    private fun liveTextWork(state: io.w4y.fabrik.core.chat.model.ChatWorkspaceState) =
        assertNotNull(state.thread?.liveTurn)

    @Test
    fun textAndThinkingPatchesAppendInOrder() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "A", index = 0))
        state = state.event(textPatch(reply = "B", index = 1))
        state = state.event(chatPatch(patch = PatchEvent(kind = "thinking", reply = "think"), index = 2))
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "thinking", reply = "ignored", detail = "more"), index = 3),
        )

        val live = liveTextWork(state)
        assertEquals("AB", live.streamingText)
        assertEquals("thinkmore", live.thinkingText)
        assertEquals(3, live.lastIndex)
    }

    @Test
    fun toolLifecycleMergesStartAndEndByTaskId() {
        var state = selectedWorkspace()
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "tool_start",
                    taskId = "tool-1",
                    tool = "read",
                    toolKind = "read",
                    title = "Read README.md",
                    status = "running",
                    locations = listOf(ToolLocation(path = "README.md", startLine = 1, endLine = 20)),
                ),
                index = 0,
            ),
        )
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "tool_end",
                    taskId = "tool-1",
                    tool = "read",
                    title = "Read README.md",
                    status = "completed",
                    detail = "ok",
                    edit = ToolEditEvent(path = "README.md", operation = "update", adds = 1, dels = 1, diff = "@@"),
                ),
                index = 1,
            ),
        )

        val steps = liveTextWork(state).toolSteps
        assertEquals(1, steps.size)
        val step = steps.first()
        assertEquals("tool-1", step.id)
        assertEquals("tool-1", step.taskId)
        assertEquals("read", step.tool)
        assertEquals("read", step.toolKind)
        assertEquals("Read README.md", step.title)
        assertEquals("completed", step.status)
        assertEquals("ok", step.detail)
        assertEquals("README.md", step.edit?.path)
        assertEquals(1, step.edit?.adds)
        assertEquals(1, step.locations.size)
        assertEquals(20, step.locations.first().endLine)
    }

    @Test
    fun toolWithoutTaskIdUsesFallbackKeyAndMergesOnEnd() {
        var state = selectedWorkspace()
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "tool_start", tool = "grep", title = "Search"), index = 0),
        )
        state = state.event(
            chatPatch(
                patch = PatchEvent(kind = "tool_end", tool = "grep", title = "Search", status = "done"),
                index = 1,
            ),
        )

        val steps = liveTextWork(state).toolSteps
        assertEquals(1, steps.size)
        assertEquals("tool:grep:Search:", steps.first().id)
        assertNull(steps.first().taskId)
        assertEquals("done", steps.first().status)
    }

    @Test
    fun toolEndWithoutTaskIdMatchesRunningFallbackStepAndAppliesExec() {
        var state = selectedWorkspace()
        state = state.event(chatPatch(patch = PatchEvent(kind = "tool_start", tool = "bash", title = "Run"), index = 0))
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "tool_end",
                    tool = "bash",
                    title = "Run command",
                    exec = ToolExecEvent(command = "ls", exitCode = 0, output = "a.txt"),
                ),
                index = 1,
            ),
        )

        val steps = liveTextWork(state).toolSteps
        assertEquals(1, steps.size)
        assertEquals("done", steps.first().status)
        assertEquals("ls", steps.first().exec?.command)
        assertNull(steps.first().taskId)
    }

    @Test
    fun todosPatchReplacesWholeList() {
        var state = selectedWorkspace()
        state = state.event(
            chatPatch(
                patch = PatchEvent(
                    kind = "todos",
                    todos = listOf(TodoItem(id = "t1", content = "One"), TodoItem(id = "t2", content = "Two")),
                ),
                index = 0,
            ),
        )
        assertEquals(listOf("t1", "t2"), liveTextWork(state).todos.map { it.id })

        state = state.event(
            chatPatch(
                patch = PatchEvent(kind = "todos", todos = listOf(TodoItem(id = "t3", content = "Three"))),
                index = 1,
            ),
        )
        assertEquals(listOf("t3"), liveTextWork(state).todos.map { it.id })
    }

    @Test
    fun permissionPendingReplacesSameIdAndNonPendingRemovesIt() {
        var state = selectedWorkspace()
        val first = PermissionRequest(id = "perm-1", sessionId = "sess-1", action = "execute", message = "old")
        val updated = first.copy(message = "new")
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "permission", status = "pending", permission = first), index = 0),
        )
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "permission", status = "pending", permission = updated), index = 1),
        )
        assertEquals(listOf("new"), state.thread?.pendingPermissions?.map { it.message })

        state = state.event(
            chatPatch(patch = PatchEvent(kind = "permission", status = "answered", permission = updated), index = 2),
        )
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
    }

    @Test
    fun permissionCancelledByTaskIdOnlyRemovesPendingRequest() {
        var state = selectedWorkspace()
        val request = PermissionRequest(id = "perm-2", sessionId = "sess-1")
        state = state.event(
            chatPatch(
                patch = PatchEvent(kind = "permission", status = "pending", taskId = "perm-2", permission = request),
                index = 0,
            ),
        )
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "permission", status = "cancelled", taskId = "perm-2"), index = 1),
        )
        assertTrue(state.thread?.pendingPermissions.orEmpty().isEmpty())
    }

    @Test
    fun questionPendingAndNonPendingLifecycle() {
        var state = selectedWorkspace()
        val question = QuestionRequest(id = "q-1", sessionId = "sess-1", title = "Where?")
        state = state.event(
            chatPatch(
                patch = PatchEvent(kind = "question", status = "pending", taskId = "q-1", question = question),
                index = 0,
            ),
        )
        assertEquals(listOf("q-1"), state.thread?.pendingQuestions?.map { it.id })
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "question", status = "replied", taskId = "q-1"), index = 1),
        )
        assertTrue(state.thread?.pendingQuestions.orEmpty().isEmpty())
    }

    @Test
    fun errorPatchSurfacesInlineWhileActivityAndUnknownKindsOnlyAdvanceIndex() {
        var state = selectedWorkspace()
        state = state.event(textPatch(reply = "kept", index = 0))
        state = state.event(
            chatPatch(patch = PatchEvent(kind = "error", title = "Provider failed", detail = "timeout"), index = 1),
        )
        state = state.event(chatPatch(patch = PatchEvent(kind = "activity", title = "working"), index = 2))
        state = state.event(chatPatch(patch = PatchEvent(kind = "future_kind", title = "ignored"), index = 3))

        val live = liveTextWork(state)
        assertEquals("timeout", live.inlineError)
        assertEquals("kept", live.streamingText)
        assertEquals(emptyList<ToolStepState>(), live.toolSteps)
        assertEquals(3, live.lastIndex)
    }
}
