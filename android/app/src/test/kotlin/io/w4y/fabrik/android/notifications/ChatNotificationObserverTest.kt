package io.w4y.fabrik.android.notifications

import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasChatDoneEvent
import io.w4y.fabrik.core.protocol.CanvasChatErrorEvent
import io.w4y.fabrik.core.protocol.CanvasChatPatchEvent
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionRequest
import io.w4y.fabrik.core.protocol.QuestionRequest
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ChatNotificationObserverTest {
    private data class Call(
        val sessionId: String,
        val title: String,
        val kind: NotificationEventKind,
        val message: String,
    )

    private class Fixture(
        initialPreferences: NotificationPreferences = NotificationPreferences(),
        isForeground: Boolean = false,
        hasSession: Boolean = true,
    ) {
        val store = InMemoryNotificationPreferencesStore(initialPreferences)
        val foreground = MutableStateFlow(isForeground)
        val workspace = MutableStateFlow(workspaceState(hasSession))
        val calls = mutableListOf<Call>()
        var nowEpochMs: Long = 1_000_000L
        val observer = ChatNotificationObserver(
            preferencesStore = store,
            isAppForeground = foreground,
            workspaceState = workspace,
            sink = ChatNotificationSink { sessionId, title, kind, message ->
                calls += Call(sessionId, title, kind, message)
            },
            nowEpochMs = { nowEpochMs },
        )
    }

    @Test
    fun chatDoneFiresInBackgroundWithFriendlyThreadTitle() {
        val fixture = Fixture()
        fixture.observer.handleEvent(doneEvent())
        assertEquals(1, fixture.calls.size)
        val call = fixture.calls.single()
        assertEquals(SESSION_ID, call.sessionId)
        assertEquals("Wire Android remote chat", call.title)
        assertEquals(NotificationEventKind.REPLY_DONE, call.kind)
        assertEquals(ChatNotificationObserver.MESSAGE_REPLY_READY, call.message)
    }

    @Test
    fun chatDoneIsSuppressedWhenAppIsForegrounded() {
        val fixture = Fixture(isForeground = true)
        fixture.observer.handleEvent(doneEvent())
        assertTrue(fixture.calls.isEmpty())
    }

    @Test
    fun pendingPermissionAndQuestionFireAndDedupeByIdenticalId() {
        val fixture = Fixture()
        fixture.observer.handleEvent(permissionPatch(id = "perm-1", status = "pending"))
        fixture.observer.handleEvent(permissionPatch(id = "perm-1", status = "pending"))

        fixture.observer.handleEvent(questionPatch(id = "question-1", status = "pending"))
        fixture.observer.handleEvent(questionPatch(id = "question-1", status = "pending"))
        fixture.observer.handleEvent(questionPatch(id = "question-2", status = "pending"))

        assertEquals(3, fixture.calls.size)
        assertEquals(
            listOf(
                ChatNotificationObserver.MESSAGE_WAITING_APPROVAL,
                ChatNotificationObserver.MESSAGE_WAITING_ANSWER,
                ChatNotificationObserver.MESSAGE_WAITING_ANSWER,
            ),
            fixture.calls.map { it.message },
        )
        assertTrue(fixture.calls.all { it.kind == NotificationEventKind.NEEDS_ATTENTION })
    }

    @Test
    fun nonPendingPromptPatchesDoNotNotify() {
        val fixture = Fixture()
        fixture.observer.handleEvent(permissionPatch(id = "perm-1", status = "done"))
        fixture.observer.handleEvent(questionPatch(id = "question-1", status = "done"))
        assertTrue(fixture.calls.isEmpty())
    }

    @Test
    fun nonRejectedChatErrorNotifiesAndRejectedErrorIsIgnored() {
        val fixture = Fixture()
        fixture.observer.handleEvent(errorEvent(rejected = true))
        assertTrue(fixture.calls.isEmpty())

        fixture.observer.handleEvent(errorEvent(rejected = false, seq = 2L))
        val call = fixture.calls.single()
        assertEquals(NotificationEventKind.TURN_ERROR, call.kind)
        assertEquals(ChatNotificationObserver.MESSAGE_TURN_FAILED, call.message)
    }

    @Test
    fun suppressedWhileSnoozedAndResumesAfterSnoozeExpires() {
        val fixture = Fixture()
        fixture.store.snoozeFor(durationMs = 10_000L, nowEpochMs = fixture.nowEpochMs)
        fixture.nowEpochMs = 1_009_999L
        fixture.observer.handleEvent(doneEvent())
        assertTrue(fixture.calls.isEmpty())

        fixture.nowEpochMs = 1_010_000L
        fixture.observer.handleEvent(doneEvent(seq = 2L))
        assertEquals(1, fixture.calls.size)
    }

    @Test
    fun suppressedWhenNotificationsDisabled() {
        val fixture = Fixture(initialPreferences = NotificationPreferences(enabled = false))
        fixture.observer.handleEvent(doneEvent())
        fixture.observer.handleEvent(errorEvent())
        fixture.observer.handleEvent(permissionPatch())
        assertTrue(fixture.calls.isEmpty())
    }

    @Test
    fun perKindTogglesGateOnlyTheirOwnKind() {
        val fixture = Fixture(
            initialPreferences = NotificationPreferences(
                notifyReplyDone = false,
                notifyNeedsAttention = false,
                notifyTurnError = true,
            ),
        )
        fixture.observer.handleEvent(doneEvent())
        fixture.observer.handleEvent(permissionPatch())
        assertTrue(fixture.calls.isEmpty())

        fixture.observer.handleEvent(errorEvent())
        assertEquals(1, fixture.calls.size)
        assertEquals(NotificationEventKind.TURN_ERROR, fixture.calls.single().kind)
    }

    @Test
    fun fallsBackToFabrikChatWhenSessionIsMissingFromWorkspace() {
        val fixture = Fixture(hasSession = false)
        fixture.observer.handleEvent(doneEvent())
        assertEquals(ChatNotificationObserver.FALLBACK_TITLE, fixture.calls.single().title)
    }

    @Test
    fun ignoresUnrelatedEvents() {
        val fixture = Fixture()
        fixture.observer.handleEvent(
            FabrikEvent.Unknown(seq = 9L, name = "canvas-chat-queue", data = null),
        )
        assertTrue(fixture.calls.isEmpty())
    }

    @Test
    fun alertsStillFireAfterOsPermissionPromptWasRequested() {
        val fixture = Fixture(
            initialPreferences = NotificationPreferences(hasRequestedOsPermission = true),
        )
        fixture.observer.handleEvent(doneEvent())
        assertEquals(1, fixture.calls.size)
        assertEquals(NotificationEventKind.REPLY_DONE, fixture.calls.single().kind)
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun observeCollectsEventsFromFlow() = runTest {
        val fixture = Fixture()
        val flow = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = 8)
        val job = fixture.observer.observe(this, flow)
        runCurrent()
        flow.emit(doneEvent())
        advanceUntilIdle()
        assertEquals(1, fixture.calls.size)
        assertEquals(NotificationEventKind.REPLY_DONE, fixture.calls.single().kind)
        job.cancel()
    }

    private fun doneEvent(seq: Long = 1L): FabrikEvent.ChatDone = FabrikEvent.ChatDone(
        seq = seq,
        payload = CanvasChatDoneEvent(sessionId = SESSION_ID, title = "Server title"),
    )

    private fun errorEvent(rejected: Boolean = false, seq: Long = 1L): FabrikEvent.ChatError =
        FabrikEvent.ChatError(
            seq = seq,
            payload = CanvasChatErrorEvent(
                sessionId = SESSION_ID,
                error = "boom",
                rejected = rejected,
            ),
        )

    private fun permissionPatch(
        id: String = "perm-1",
        status: String = "pending",
        seq: Long = 1L,
    ): FabrikEvent.ChatPatch = FabrikEvent.ChatPatch(
        seq = seq,
        payload = CanvasChatPatchEvent(
            sessionId = SESSION_ID,
            event = PatchEvent(
                kind = "permission",
                status = status,
                permission = PermissionRequest(id = id, sessionId = SESSION_ID, action = "Run build"),
            ),
        ),
    )

    private fun questionPatch(
        id: String = "question-1",
        status: String = "pending",
        seq: Long = 1L,
    ): FabrikEvent.ChatPatch = FabrikEvent.ChatPatch(
        seq = seq,
        payload = CanvasChatPatchEvent(
            sessionId = SESSION_ID,
            event = PatchEvent(
                kind = "question",
                status = status,
                question = QuestionRequest(id = id, sessionId = SESSION_ID, title = "Which target?"),
            ),
        ),
    )
}

private fun workspaceState(hasSession: Boolean): ChatWorkspaceState = ChatWorkspaceState(
    projects = if (!hasSession) {
        emptyList()
    } else {
        listOf(
            ProjectThreadsGroup(
                project = CanvasProject(id = "proj-1", title = "Fabrik"),
                sessions = listOf(
                    ACPSession(
                        id = SESSION_ID,
                        title = "Wire Android remote chat",
                        provider = "opencode",
                        model = "gemini-4-neon",
                    ),
                ),
            ),
        )
    },
)

private const val SESSION_ID = "sess-notify-1"
