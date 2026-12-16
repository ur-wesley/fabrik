package io.w4y.fabrik.android.mock

import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.model.SendState
import io.w4y.fabrik.core.designsystem.markdown.stripSuggestedActionFences
import io.w4y.fabrik.core.network.rpc.FabrikChatApi
import io.w4y.fabrik.feature.chat.bridge.RemoteChatGateway
import io.w4y.fabrik.feature.chat.viewmodel.parseAssistantActivity
import io.w4y.fabrik.feature.chat.viewmodel.repoBasename
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class MockFabrikRemoteSessionIntegrationTest {

    private fun TestScope.boot(): ChatController {
        val session = MockFabrikRemoteSession(stepDelayMs = STEP_DELAY_MS)
        val controller = ChatController(RemoteChatGateway(session), this)
        session.connect()
        controller.bindEnvironment("demo", "Demo Environment")
        advanceUntilIdle()
        return controller
    }

    @Test
    fun loadsDemoWorkspaceProvidersAndRichHistory() = runTest {
        val controller = boot()
        val state = controller.state.value
        assertEquals("demo", state.environmentId)
        assertEquals("Demo Environment", state.environmentName)
        assertTrue(state.isConnected)
        assertTrue(state.canChat)
        assertTrue(state.canEdit)
        val repos = state.projects.map { repoBasename(it.project.repoPath.orEmpty()) }
        assertEquals(listOf("fabrik", "calplan", "notes-app"), repos)
        assertEquals(listOf("opencode", "claude"), state.providers.map { it.provider })

        controller.loadModels("opencode")
        controller.loadModels("claude")
        advanceUntilIdle()
        assertEquals(
            listOf("gemini-4-neon", "deepseek-1412"),
            controller.state.value.modelsByProvider["opencode"]?.map { it.id },
        )
        assertEquals(
            listOf("claude-sonnet-4"),
            controller.state.value.modelsByProvider["claude"]?.map { it.id },
        )

        controller.selectSession("sess-fabrik-wiring")
        advanceUntilIdle()
        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(4, thread.messages.size)
        assertFalse(thread.isLoadingHistory)
        val assistant = assertNotNull(thread.messages.firstOrNull { it.role == "assistant" })
        val parts = parseAssistantActivity(assistant)
        assertTrue(parts.thinking.isNotBlank())
        assertEquals(2, parts.toolSteps.size)
        assertTrue(parts.body.contains("```kotlin"))
        assertTrue(parts.body.contains("ActiveSessionManager"))
        controller.close()
    }

    @Test
    fun hidesDemoSubprojectThatTheDesktopGuiDoesNotList() = runTest {
        val session = MockFabrikRemoteSession(stepDelayMs = STEP_DELAY_MS)
        val api = FabrikChatApi(session)
        assertTrue(api.listProjects().any { it.repoPath == MockDemoFixtures.FABRIK_SUBPROJECT_REPO })
        assertEquals(
            listOf(MockDemoFixtures.FABRIK_REPO, MockDemoFixtures.CALPLAN_REPO),
            api.listRecentRepos().map { it.path },
        )
        assertEquals(
            listOf(
                MockDemoFixtures.FABRIK_REPO,
                MockDemoFixtures.CALPLAN_REPO,
                MockDemoFixtures.NOTES_REPO,
            ),
            api.discoverRootRepos().map { it.path },
        )

        val controller = ChatController(RemoteChatGateway(session), this)
        session.connect()
        controller.bindEnvironment("demo", "Demo Environment")
        advanceUntilIdle()

        assertEquals(
            listOf(
                MockDemoFixtures.FABRIK_REPO,
                MockDemoFixtures.CALPLAN_REPO,
                MockDemoFixtures.NOTES_REPO,
            ),
            controller.state.value.projects.map { it.project.repoPath },
        )
        assertTrue(
            controller.state.value.projects.none {
                it.project.repoPath == MockDemoFixtures.FABRIK_SUBPROJECT_REPO
            },
        )
        controller.close()
    }

    @Test
    fun discoversZeroChatNotesRepoAndStartsChatThere() = runTest {
        val controller = boot()
        val group = assertNotNull(
            controller.state.value.projects.firstOrNull {
                it.project.repoPath == MockDemoFixtures.NOTES_REPO
            },
        )
        assertEquals("notes-app", group.project.title)
        assertTrue(group.sessions.isEmpty())
        assertFalse(group.isLoading)

        controller.createNewChat(
            repoPath = MockDemoFixtures.NOTES_REPO,
            provider = "opencode",
            model = "gemini-4-neon",
        )
        advanceUntilIdle()

        val updated = assertNotNull(
            controller.state.value.projects.firstOrNull {
                it.project.repoPath == MockDemoFixtures.NOTES_REPO
            },
        )
        val startedSession = assertNotNull(controller.state.value.selectedSessionId)
        assertTrue(updated.sessions.any { it.id == startedSession })
        assertNotNull(controller.state.value.thread)
        controller.close()
    }

    @Test
    fun createsThreadStreamsThinkingToolsAndMarkdownIntoHistory() = runTest {
        val controller = boot()
        controller.createNewChat(
            repoPath = "/home/demo/fabrik",
            provider = "opencode",
            model = "gemini-4-neon",
            thinkingLevel = "high",
            accessMode = "ask",
        )
        advanceUntilIdle()
        val newSession = assertNotNull(controller.state.value.thread)
        assertEquals("gemini-4-neon", newSession.session.model)
        assertTrue(controller.state.value.selectedSessionId != null)

        controller.updateDraft("Build a release checklist")
        controller.sendMessage()
        runCurrent()
        val live = assertNotNull(controller.state.value.thread?.liveTurn)
        assertTrue(live.thinkingText.isNotBlank())
        assertFalse(live.isDone)

        advanceUntilIdle()
        val thread = assertNotNull(controller.state.value.thread)
        assertEquals(SendState.Idle, thread.sendState)
        assertTrue(thread.messages.any { it.role == "user" && it.body == "Build a release checklist" })
        val assistant = assertNotNull(thread.messages.lastOrNull { it.role == "assistant" })
        val parts = parseAssistantActivity(assistant)
        assertTrue(parts.thinking.isNotBlank())
        assertEquals(2, parts.toolSteps.size)
        assertTrue(parts.toolSteps.all { it.status == "done" })
        assertTrue(parts.body.contains("```kotlin"))
        assertTrue(parts.body.contains("Fabrik demo"))
        controller.close()
    }

    @Test
    fun permissionPromptWaitsForReplyBeforeCompleting() = runTest {
        val controller = boot()
        controller.selectSession("sess-fabrik-wiring")
        advanceUntilIdle()

        controller.updateDraft("Please approve the release build")
        controller.sendMessage()
        advanceUntilIdle()

        val pendingThread = assertNotNull(controller.state.value.thread)
        val live = assertNotNull(pendingThread.liveTurn)
        assertFalse(live.isDone)
        val request = pendingThread.pendingPermissions.single()
        assertTrue(request.id.isNotBlank())
        assertTrue(request.command.contains("gradlew"))
        assertTrue(pendingThread.sendState is SendState.Sending)

        controller.replyPermission(request.id, "once")
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertTrue(thread.pendingPermissions.isEmpty())
        assertEquals(SendState.Idle, thread.sendState)
        val assistant = assertNotNull(thread.messages.lastOrNull { it.role == "assistant" })
        val parts = parseAssistantActivity(assistant)
        assertTrue(parts.body.contains("Permission was granted"))
        assertTrue(parts.body.contains("```kotlin"))
        controller.close()
    }

    @Test
    fun questionPromptWaitsForAnswerBeforeCompleting() = runTest {
        val controller = boot()
        controller.selectSession("sess-fabrik-wiring")
        advanceUntilIdle()

        controller.updateDraft("I have a question about the deployment target")
        controller.sendMessage()
        advanceUntilIdle()

        val pendingThread = assertNotNull(controller.state.value.thread)
        val live = assertNotNull(pendingThread.liveTurn)
        assertFalse(live.isDone)
        val question = pendingThread.pendingQuestions.single()
        assertTrue(question.id.isNotBlank())
        assertEquals(listOf("target"), question.fields.map { it.key })
        assertEquals(2, question.fields.first().options.size)
        assertTrue(pendingThread.sendState is SendState.Sending)

        controller.replyQuestion(question.id, "{\"target\":\"staging\"}")
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        assertTrue(thread.pendingQuestions.isEmpty())
        assertEquals(SendState.Idle, thread.sendState)
        val assistant = assertNotNull(thread.messages.lastOrNull { it.role == "assistant" })
        assertTrue(parseAssistantActivity(assistant).body.contains("Answer recorded"))
        controller.close()
    }

    @Test
    fun loadsDemoRenderingsArtifactsAndSuggestedActions() = runTest {
        val controller = boot()
        controller.selectSession(MockDemoFixtures.SESSION_WIRING)
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        val lastAssistant = assertNotNull(thread.messages.lastOrNull { it.role == "assistant" })
        val parts = parseAssistantActivity(lastAssistant)
        assertEquals(MockDemoFixtures.RENDER_SAMPLE_ID, parts.htmlRenders.single().id)
        assertTrue(parts.suggestedActions.isNotEmpty())

        val stripped = stripSuggestedActionFences(parts.body)
        assertTrue(stripped.cleanMarkdown.contains("| Surface | Status |"))
        assertTrue(stripped.cleanMarkdown.contains("[!TIP]"))
        assertTrue(stripped.extractedActions.isNotEmpty())

        assertEquals(
            listOf(MockDemoFixtures.ARTIFACT_PLAN_ID, MockDemoFixtures.ARTIFACT_SVG_ID),
            thread.artifacts.map { it.id },
        )
        val render = assertNotNull(
            controller.readHtmlRender(MockDemoFixtures.SESSION_WIRING, MockDemoFixtures.RENDER_SAMPLE_ID),
        )
        assertTrue(render.html.contains("Release readiness"))
        val plan = assertNotNull(
            controller.readArtifact(MockDemoFixtures.SESSION_WIRING, MockDemoFixtures.ARTIFACT_PLAN_ID),
        )
        assertTrue(plan.content.contains("# Release checklist"))
        assertEquals("markdown", plan.previewKind)
        val svg = assertNotNull(
            controller.readArtifact(MockDemoFixtures.SESSION_WIRING, MockDemoFixtures.ARTIFACT_SVG_ID),
        )
        assertTrue(svg.content.contains("<svg"))
        assertEquals("svg", svg.previewKind)
        controller.close()
    }

    @Test
    fun streamedDemoTurnPersistsSuggestedActionsAndRender() = runTest {
        val controller = boot()
        controller.selectSession(MockDemoFixtures.SESSION_WIRING)
        advanceUntilIdle()

        controller.updateDraft("Show a chart for release readiness")
        controller.sendMessage()
        advanceUntilIdle()

        val thread = assertNotNull(controller.state.value.thread)
        val assistant = assertNotNull(thread.messages.lastOrNull { it.role == "assistant" })
        val parts = parseAssistantActivity(assistant)
        assertEquals(MockDemoFixtures.RENDER_SAMPLE_ID, parts.htmlRenders.single().id)
        assertTrue(parts.suggestedActions.isNotEmpty())
        assertNotNull(
            controller.readHtmlRender(MockDemoFixtures.SESSION_WIRING, MockDemoFixtures.RENDER_SAMPLE_ID),
        )
        controller.close()
    }

    private companion object {
        const val STEP_DELAY_MS = 100L
    }
}
