package io.w4y.fabrik.feature.chat.viewmodel

import io.w4y.fabrik.core.chat.model.ProjectThreadsGroup
import io.w4y.fabrik.core.designsystem.theme.StatusTone
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.QuestionField
import io.w4y.fabrik.core.protocol.QuestionOption
import io.w4y.fabrik.core.protocol.QuestionRequest
import io.w4y.fabrik.core.protocol.QuestionWhen
import java.time.Instant
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@Suppress("TooManyFunctions")
class ChatUiHelpersTest {

    @Test
    fun filterProjectsByQueryMatchesProjectNamesAndThreadTitles() {
        val fabrik = ProjectThreadsGroup(
            project = CanvasProject(id = "p1", title = "Fabrik", repoPath = "/home/me/fabrik"),
            sessions = listOf(
                testSession("s1", title = "Fix login", provider = "opencode", model = "gpt-5"),
                testSession("s2", title = "Android drawer", provider = "claude", model = "sonnet"),
            ),
        )
        val site = ProjectThreadsGroup(
            project = CanvasProject(id = "p2", title = "Website", repoPath = "/repos/site"),
            sessions = listOf(testSession("s3", title = "Landing page", provider = "opencode", model = "gpt-5")),
        )
        val projects = listOf(fabrik, site)

        assertEquals(projects, filterProjectsByQuery(projects, "   "))

        val drawerMatch = filterProjectsByQuery(projects, "  DRAWER ")
        assertEquals(1, drawerMatch.size)
        assertEquals(listOf("s2"), drawerMatch.first().sessions.map { it.id })

        val projectMatch = filterProjectsByQuery(projects, "fabrik")
        assertEquals(1, projectMatch.size)
        assertEquals(listOf("s1", "s2"), projectMatch.first().sessions.map { it.id })

        val repoMatch = filterProjectsByQuery(projects, "site")
        assertEquals(1, repoMatch.size)
        assertEquals("p2", repoMatch.first().project.id)

        assertTrue(filterProjectsByQuery(projects, "no-such-thread").isEmpty())
    }

    @Test
    fun buildQuestionAnswerJsonSerializesSingleMultiAndTextFields() {
        val question = QuestionRequest(
            id = "q1",
            title = "Deploy",
            fields = listOf(
                QuestionField(
                    key = "env",
                    title = "Environment",
                    type = "select",
                    options = listOf(
                        QuestionOption(value = "local", label = "Local"),
                        QuestionOption(value = "remote", label = "Remote"),
                    ),
                    required = true,
                ),
                QuestionField(
                    key = "tags",
                    title = "Tags",
                    type = "multiselect",
                    options = listOf(
                        QuestionOption(value = "ui", label = "UI"),
                        QuestionOption(value = "api", label = "API"),
                        QuestionOption(value = "docs", label = "Docs"),
                    ),
                ),
                QuestionField(key = "notes", title = "Notes", type = "string"),
                QuestionField(
                    key = "host",
                    title = "Host",
                    type = "string",
                    whenCondition = listOf(
                        QuestionWhen(key = "env", op = "eq", value = JsonPrimitive("remote")),
                    ),
                ),
            ),
        )
        val json = buildQuestionAnswerJson(
            question = question,
            selections = mapOf(
                "env" to setOf("remote"),
                "tags" to setOf("docs", "ui"),
            ),
            textInputs = mapOf(
                "notes" to "  ship it  ",
                "host" to "prod.example",
            ),
        )
        val expected = FabrikJson.parseToJsonElement(
            """{"env":"remote","tags":["ui","docs"],"notes":"ship it","host":"prod.example"}""",
        )
        assertEquals(expected, FabrikJson.parseToJsonElement(json))
    }

    @Test
    fun buildQuestionAnswerJsonOmitsHiddenAndUnmetConditionalFields() {
        val question = QuestionRequest(
            id = "q2",
            fields = listOf(
                QuestionField(
                    key = "mode",
                    type = "select",
                    options = listOf(
                        QuestionOption(value = "local", label = "Local"),
                        QuestionOption(value = "remote", label = "Remote"),
                    ),
                ),
                QuestionField(
                    key = "host",
                    type = "string",
                    whenCondition = listOf(
                        QuestionWhen(key = "mode", op = "eq", value = JsonPrimitive("remote")),
                    ),
                ),
                QuestionField(key = "secret", type = "string", hidden = true),
                QuestionField(
                    key = "optional_multi",
                    type = "multiselect",
                    options = listOf(QuestionOption(value = "a", label = "A")),
                ),
            ),
        )
        val json = buildQuestionAnswerJson(
            question = question,
            selections = mapOf("mode" to setOf("local"), "optional_multi" to emptySet()),
            textInputs = mapOf("host" to "ignored.example", "secret" to "hidden-value"),
        )
        assertEquals("""{"mode":"local"}""", json)
    }

    @Test
    fun buildQuestionAnswerJsonIncludesRequiredEmptyValues() {
        val question = QuestionRequest(
            id = "q3",
            fields = listOf(
                QuestionField(
                    key = "choice",
                    type = "select",
                    required = true,
                    options = listOf(QuestionOption(value = "a", label = "A")),
                ),
                QuestionField(
                    key = "tags",
                    type = "multiselect",
                    required = true,
                    options = listOf(QuestionOption(value = "x", label = "X")),
                ),
                QuestionField(key = "note", type = "string", required = true),
            ),
        )
        val json = buildQuestionAnswerJson(question, selections = emptyMap(), textInputs = emptyMap())
        val parsed = FabrikJson.parseToJsonElement(json).jsonObject
        assertEquals("", parsed.getValue("choice").jsonPrimitive.content)
        assertEquals(0, parsed.getValue("tags").jsonArray.size)
        assertEquals("", parsed.getValue("note").jsonPrimitive.content)
        assertFalse(isQuestionReady(question, emptyMap(), emptyMap()))
        assertTrue(
            isQuestionReady(
                question,
                selections = mapOf("choice" to setOf("a"), "tags" to setOf("x")),
                textInputs = mapOf("note" to "done"),
            ),
        )
    }

    @Test
    fun questionVisibilityHonoursHiddenAndConditionalRules() {
        val field = QuestionField(
            key = "host",
            title = "Host",
            whenCondition = listOf(QuestionWhen(key = "mode", op = "eq", value = JsonPrimitive("remote"))),
        )
        val hidden = QuestionField(key = "hidden", hidden = true)
        assertFalse(isQuestionFieldVisible(field, mapOf("mode" to setOf("local")), emptyMap()))
        assertTrue(isQuestionFieldVisible(field, mapOf("mode" to setOf("remote")), emptyMap()))
        assertTrue(isQuestionFieldVisible(field, mapOf("mode" to setOf("remote")), mapOf("host" to "x")))
        assertFalse(isQuestionFieldVisible(hidden, emptyMap(), emptyMap()))
        val multiField = QuestionField(
            key = "m",
            type = "multiselect",
            options = listOf(QuestionOption(value = "a", label = "A")),
        )
        val singleField = QuestionField(
            key = "s",
            type = "select",
            options = listOf(QuestionOption(value = "a", label = "A")),
        )
        assertTrue(isQuestionFieldMultiSelect(multiField))
        assertFalse(isQuestionFieldMultiSelect(singleField))
    }

    @Test
    fun deriveThreadTitleFallsBackFromTitleToModelProviderAndGeneric() {
        assertEquals("Fix bug", deriveThreadTitle(testSession("s1", title = "  Fix bug  ")))
        assertEquals("gpt-5", deriveThreadTitle(testSession("s2", title = " ", model = "gpt-5")))
        assertEquals("opencode", deriveThreadTitle(ACPSession(id = "s3", provider = "opencode")))
        assertEquals("New chat", deriveThreadTitle(ACPSession(id = "s4")))
    }

    @Test
    fun formatRelativeTimeHandlesRecentAndOlderTimestamps() {
        val now = Instant.parse("2026-12-16T12:00:00Z")
        assertEquals("just now", formatRelativeTime("2026-12-16T11:59:30Z", now))
        assertEquals("5m ago", formatRelativeTime("2026-12-16T11:55:00Z", now))
        assertEquals("3h ago", formatRelativeTime("2026-12-16T09:00:00Z", now))
        assertEquals("2d ago", formatRelativeTime("2026-12-14T12:00:00Z", now))
        assertEquals("just now", formatRelativeTime("2026-12-16T12:30:00Z", now))
        assertEquals("Nov 1", formatRelativeTime("2026-11-01T12:00:00Z", now))
        assertEquals("", formatRelativeTime("", now))
        assertEquals("", formatRelativeTime("not-a-timestamp", now))
    }

    @Test
    fun connectionBannerMapsTransportStates() {
        val connected = ConnectionState.Connected("srv", "boot", PermissionsView())
        assertNull(connectionBannerInfo(ConnectionState.Disconnected))
        assertNull(connectionBannerInfo(ConnectionState.Connecting))
        assertNull(connectionBannerInfo(connected))

        val reconnecting = assertNotNull(
            connectionBannerInfo(ConnectionState.Reconnecting(2, 4_000, "timeout")),
        )
        assertEquals(StatusTone.WARNING, reconnecting.tone)
        assertEquals(ConnectionBannerAction.RECONNECT, reconnecting.action)
        assertEquals("Reconnect", reconnecting.actionLabel)
        assertTrue(reconnecting.message.contains("timeout"))
        assertTrue(reconnecting.message.contains("4s"))

        val revoked = assertNotNull(connectionBannerInfo(ConnectionState.Revoked))
        assertEquals(StatusTone.DANGER, revoked.tone)
        assertEquals(ConnectionBannerAction.ENVIRONMENTS, revoked.action)

        val pinMismatch = assertNotNull(
            connectionBannerInfo(
                ConnectionState.PinMismatch(
                    expected = "expected-1234567890abcdef",
                    actual = "actual-abcdef1234567890",
                ),
            ),
        )
        assertEquals(StatusTone.DANGER, pinMismatch.tone)
        assertEquals(ConnectionBannerAction.ENVIRONMENTS, pinMismatch.action)
        assertTrue(pinMismatch.message.contains("expected-123…"))

        val versionMismatch = assertNotNull(connectionBannerInfo(ConnectionState.VersionMismatch("2.0.0")))
        assertEquals(ConnectionBannerAction.ENVIRONMENTS, versionMismatch.action)
        assertTrue(versionMismatch.message.contains("2.0.0"))

        val failed = assertNotNull(connectionBannerInfo(ConnectionState.Failed("boom")))
        assertEquals("Connection failed", failed.title)
        assertEquals("boom", failed.message)
        assertEquals(ConnectionBannerAction.RECONNECT, failed.action)
    }

    @Test
    fun connectionStatusLabelsAndTonesCoverEveryState() {
        assertEquals("Connected", connectionStatusLabel(ConnectionState.Connected("s", "b", PermissionsView())))
        assertEquals("Connecting…", connectionStatusLabel(ConnectionState.Connecting))
        assertEquals("Disconnected", connectionStatusLabel(ConnectionState.Disconnected))
        assertEquals("Access revoked", connectionStatusLabel(ConnectionState.Revoked))
        assertEquals("Reconnecting…", connectionStatusLabel(ConnectionState.Reconnecting(1, 100, "x")))
        assertEquals("Certificate mismatch", connectionStatusLabel(ConnectionState.PinMismatch("a", "b")))
        assertEquals("Version mismatch", connectionStatusLabel(ConnectionState.VersionMismatch("1")))
        assertEquals("Connection failed", connectionStatusLabel(ConnectionState.Failed("x")))
        assertEquals(StatusTone.SUCCESS, connectionTone(ConnectionState.Connected("s", "b", PermissionsView())))
        assertEquals(StatusTone.NEUTRAL, connectionTone(ConnectionState.Disconnected))
        assertEquals(StatusTone.DANGER, connectionTone(ConnectionState.Revoked))
    }

    @Test
    fun parseAssistantActivityRebuildsThinkingToolsTodosAndBody() {
        val activity = buildJsonObject {
            put(
                "events",
                FabrikJson.parseToJsonElement(
                    """
                    [
                      {"kind":"thinking","detail":"plan first"},
                      {"kind":"tool_start","task_id":"t1","tool":"bash","tool_kind":"exec","title":"Run tests",
                       "detail":"pytest","exec":{"command":"pytest -q","output":"3 passed","exit_code":0}},
                      {"kind":"tool_end","task_id":"t1","status":"done"},
                      {"kind":"todos","todos":[{"id":"1","content":"Ship it","status":"in_progress"}]},
                      {"kind":"text","reply":"All done"}
                    ]
                    """.trimIndent(),
                ),
            )
        }
        val activityJson = activity.getValue("events").toString()
        val parts = parseAssistantActivity(
            ChatMessage(id = "a1", role = "assistant", body = "fallback", activityJson = activityJson),
        )
        assertEquals("plan first", parts.thinking)
        assertEquals("All done", parts.body)
        assertEquals(1, parts.toolSteps.size)
        val step = parts.toolSteps.first()
        assertEquals("Run tests", step.title)
        assertEquals("done", step.status)
        assertEquals("pytest -q", step.exec?.command)
        assertEquals(0, step.exec?.exitCode)
        assertEquals(1, parts.todos.size)
        assertEquals("Ship it", parts.todos.first().content)
    }

    @Test
    fun parseAssistantActivityReadsRenderingsSuggestionsAndCompaction() {
        val activityJson = """
            [
              {"kind":"html_render","html_render":{"id":"hr_0123456789ab","title":"Chart","height":300}},
              {"kind":"suggested_actions","suggested_actions":[
                {"id":"a1","label":"Ship","prompt":"Ship it","kind":"send"},
                {"id":"a2","label":"Draft","prompt":"Draft a plan","kind":"draft"}
              ]},
              {"kind":"compaction","title":"Context compacted","detail":"185k tokens","status":"compacted"},
              {"kind":"text","reply":"Done"}
            ]
        """.trimIndent()
        val parts = parseAssistantActivity(
            ChatMessage(id = "a3", role = "assistant", body = "Done", activityJson = activityJson),
        )
        assertEquals(listOf("hr_0123456789ab"), parts.htmlRenders.map { it.id })
        assertEquals(300, parts.htmlRenders.single().height)
        assertEquals(listOf("Ship", "Draft"), parts.suggestedActions.map { it.label })
        assertEquals("Context compacted", parts.compaction?.label)
        assertEquals("185k tokens", parts.compaction?.detail)
        assertEquals(false, parts.compaction?.running)
        assertEquals("Done", parts.body)
    }

    @Test
    fun parseAssistantActivityFallsBackToStoredBody() {
        val parts = parseAssistantActivity(ChatMessage(id = "a2", role = "assistant", body = "plain reply"))
        assertEquals("plain reply", parts.body)
        assertTrue(parts.thinking.isEmpty())
        assertTrue(parts.toolSteps.isEmpty())
        assertTrue(parts.todos.isEmpty())
    }

    @Test
    fun labelsForThinkingAndAccessModes() {
        assertEquals("Off", thinkingLevelLabel("off"))
        assertEquals("High", thinkingLevelLabel("HIGH"))
        assertEquals("Auto", thinkingLevelLabel(""))
        assertEquals("Read only", accessModeLabel("read-only"))
        assertEquals("Ask", accessModeLabel(""))
        assertEquals("Full", accessModeLabel("full"))
        assertEquals("fabrik", repoBasename("/home/me/fabrik/"))
        assertEquals("fabrik", repoBasename("C:\\repos\\fabrik"))
        val project = CanvasProject(id = "p", title = "Fabrik", repoPath = "/home/me/fabrik")
        assertEquals("fabrik", projectDisplayName(project))
    }

    @Test
    fun formatShortModelLabelStripsProviderPrefix() {
        assertEquals("gpt-5", formatShortModelLabel("gpt-5"))
        assertEquals("gpt-5", formatShortModelLabel("openai/gpt-5"))
        assertEquals("claude-sonnet-4", formatShortModelLabel("openrouter/anthropic/claude-sonnet-4"))
        assertEquals("deepseek-v4-flash", formatShortModelLabel("opencode-go/deepseek-v4-flash"))
        assertEquals("Model", formatShortModelLabel("   "))
    }

    @Test
    fun composerPlaceholderUsesThreadTitleOrGenericPrompt() {
        assertEquals("Message Fix login…", composerPlaceholder(testSession("s1", title = "Fix login")))
        assertEquals("Ask anything…", composerPlaceholder(testSession("s2", title = "")))
        assertEquals("Ask anything…", composerPlaceholder(testSession("s3", title = "New chat")))
    }
}

private fun testSession(
    id: String,
    title: String = "",
    provider: String = "opencode",
    model: String = "gpt-5",
): ACPSession = ACPSession(id = id, title = title, provider = provider, model = model)
