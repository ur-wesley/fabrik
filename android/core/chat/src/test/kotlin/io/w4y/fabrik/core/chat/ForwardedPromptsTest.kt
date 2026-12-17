package io.w4y.fabrik.core.chat

import io.w4y.fabrik.core.chat.reducer.ChatAction
import io.w4y.fabrik.core.protocol.CanvasChatPromptForwardedEvent
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.ForwardedPromptDto
import io.w4y.fabrik.core.protocol.PermissionRequest
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class ForwardedPromptsTest {
    @Test
    fun reducerAddsPendingForwardedPermissionAndTracksRequestId() {
        val state = selectedWorkspace()

        val updated = state.event(forwardedEvent())

        val thread = assertNotNull(updated.thread)
        assertEquals(listOf("chat-action-1"), thread.pendingPermissions.map { it.id })
        assertEquals("git_pull", thread.pendingPermissions.single().action)
        assertEquals(setOf("chat-action-1"), thread.forwardedPermissionIds)
    }

    @Test
    fun reducerResolvedForwardedEventRemovesPermission() {
        val state = selectedWorkspace().event(forwardedEvent())
        assertEquals(setOf("chat-action-1"), assertNotNull(state.thread).forwardedPermissionIds)

        val resolved = state.event(forwardedEvent(resolved = true, decision = "once", permission = null))

        val thread = assertNotNull(resolved.thread)
        assertTrue(thread.pendingPermissions.isEmpty())
        assertTrue(thread.forwardedPermissionIds.isEmpty())
    }

    @Test
    fun reducerHydratesForwardedPermissionsFromListResponse() {
        val state = selectedWorkspace()
        val prompts = listOf(
            ForwardedPromptDto(
                boardId = "board-1",
                originSessionId = "sess-1",
                sourceKind = "chat_action",
                sourceId = "turn-1",
                kind = "permission",
                requestId = "chat-action-hydrate",
                permission = PermissionRequest(
                    id = "",
                    sessionId = "sess-1",
                    action = "local_build",
                    command = "build android locally",
                    message = "build android locally",
                ),
            ),
            ForwardedPromptDto(
                boardId = "board-1",
                originSessionId = "sess-1",
                kind = "question",
                requestId = "q-ignored",
            ),
        )

        val updated = state.apply(ChatAction.ForwardedPromptsLoaded("sess-1", prompts))

        val thread = assertNotNull(updated.thread)
        assertEquals(listOf("chat-action-hydrate"), thread.pendingPermissions.map { it.id })
        assertEquals(setOf("chat-action-hydrate"), thread.forwardedPermissionIds)
    }

    @Test
    fun controllerForwardedEventAddsCardAndReplyUsesForwardedRpc() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        gateway.eventsFlow.emit(forwardedEvent())
        advanceUntilIdle()

        val pending = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("chat-action-1"), pending.pendingPermissions.map { it.id })
        assertEquals(setOf("chat-action-1"), pending.forwardedPermissionIds)

        controller.replyPermission("chat-action-1", "once")
        advanceUntilIdle()

        assertTrue(gateway.calls.contains("replyForwardedPermission:board-1:sess-1:chat-action-1:once"))
        assertTrue(gateway.calls.none { it.startsWith("replyPermission:") })
        val answered = assertNotNull(controller.state.value.thread)
        assertTrue(answered.pendingPermissions.isEmpty())
        assertTrue(answered.forwardedPermissionIds.isEmpty())
        controller.close()
    }

    @Test
    fun controllerForwardedReplyMapsUnknownDecisionToReject() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        gateway.eventsFlow.emit(forwardedEvent())
        advanceUntilIdle()
        controller.replyPermission("chat-action-1", "always")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("replyForwardedPermission:board-1:sess-1:chat-action-1:always"))

        gateway.eventsFlow.emit(forwardedEvent(requestId = "chat-action-2"))
        advanceUntilIdle()
        controller.replyPermission("chat-action-2", "allow")
        advanceUntilIdle()
        assertTrue(gateway.calls.contains("replyForwardedPermission:board-1:sess-1:chat-action-2:reject"))
        controller.close()
    }

    @Test
    fun controllerResolvedForwardedEventRemovesCard() = runTest {
        val gateway = FakeChatGateway()
        val controller = bootController(gateway)
        openSession(controller)

        gateway.eventsFlow.emit(forwardedEvent())
        advanceUntilIdle()
        assertEquals(listOf("chat-action-1"), controller.state.value.thread?.pendingPermissions?.map { it.id })

        gateway.eventsFlow.emit(forwardedEvent(resolved = true, decision = "reject", permission = null))
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertTrue(thread.pendingPermissions.isEmpty())
        assertTrue(thread.forwardedPermissionIds.isEmpty())
        controller.close()
    }

    @Test
    fun controllerHydrationSurfacesPendingForwardedPermission() = runTest {
        val gateway = FakeChatGateway()
        gateway.listForwardedPromptsHandler = { boardId, sessionId ->
            if (boardId == "board-1" && sessionId == "sess-1") {
                listOf(
                    ForwardedPromptDto(
                        boardId = "board-1",
                        originSessionId = "sess-1",
                        sourceKind = "chat_action",
                        sourceId = "turn-1",
                        kind = "permission",
                        requestId = "chat-action-hydrate",
                        permission = PermissionRequest(
                            id = "chat-action-hydrate",
                            sessionId = "sess-1",
                            action = "implement",
                            command = "implement the requested change in this thread",
                            message = "implement the requested change in this thread",
                        ),
                    ),
                )
            } else {
                emptyList()
            }
        }
        val controller = bootController(gateway)
        openSession(controller)

        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(listOf("chat-action-hydrate"), thread.pendingPermissions.map { it.id })
        assertEquals(setOf("chat-action-hydrate"), thread.forwardedPermissionIds)
        assertTrue(gateway.calls.contains("listForwardedPrompts:board-1:sess-1"))
        controller.close()
    }

    @Test
    fun controllerHydrationFailureIsIgnored() = runTest {
        val gateway = FakeChatGateway()
        gateway.listForwardedPromptsHandler = { _, _ -> error("unknown method") }
        val controller = bootController(gateway)
        openSession(controller)

        val thread = assertNotNull(controller.state.value.thread)
        assertTrue(thread.pendingPermissions.isEmpty())
        assertTrue(thread.forwardedPermissionIds.isEmpty())
        controller.close()
    }

    private fun forwardedEvent(
        requestId: String = "chat-action-1",
        sessionId: String = "sess-1",
        resolved: Boolean = false,
        decision: String = "",
        permission: PermissionRequest? = PermissionRequest(
            id = "",
            sessionId = sessionId,
            action = "git_pull",
            command = "git pull --ff-only",
            message = "git pull --ff-only",
        ),
    ): FabrikEvent.ChatPromptForwarded = FabrikEvent.ChatPromptForwarded(
        seq = 1L,
        payload = CanvasChatPromptForwardedEvent(
            boardId = "board-1",
            sessionId = sessionId,
            requestId = requestId,
            sourceKind = "chat_action",
            sourceId = "turn-1",
            kind = "permission",
            permission = permission,
            resolved = resolved,
            decision = decision,
        ),
    )
}
