package io.w4y.fabrik.android.mock

import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.CanvasBoard
import io.w4y.fabrik.core.protocol.CanvasChatArtifact
import io.w4y.fabrik.core.protocol.CanvasChatHTMLRender
import io.w4y.fabrik.core.protocol.CanvasProject
import io.w4y.fabrik.core.protocol.Capability
import io.w4y.fabrik.core.protocol.ChatMessage
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HTMLRenderRef
import io.w4y.fabrik.core.protocol.PatchEvent
import io.w4y.fabrik.core.protocol.PermissionPreset
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProviderCapabilities
import io.w4y.fabrik.core.protocol.ProviderDiscovery
import io.w4y.fabrik.core.protocol.ProviderModel
import io.w4y.fabrik.core.protocol.RecentRepo
import io.w4y.fabrik.core.protocol.RepoBinaryContent
import io.w4y.fabrik.core.protocol.RepoFileContent
import io.w4y.fabrik.core.protocol.ServerDirBrowseResult
import io.w4y.fabrik.core.protocol.ServerDirEntry
import io.w4y.fabrik.core.protocol.SuggestedAction
import io.w4y.fabrik.core.protocol.ToolExecEvent
import java.time.Instant
import java.time.temporal.ChronoUnit
import kotlinx.serialization.builtins.ListSerializer

/** Static demo content for [MockFabrikRemoteSession]: two projects, providers, rich threads and renderings. */
@Suppress("LargeClass")
internal object MockDemoFixtures {
    const val SERVER_ID = "mock-fabrik-server"

    const val FABRIK_REPO = "/home/demo/fabrik"
    const val CALPLAN_REPO = "/home/demo/calplan"
    const val FABRIK_SUBPROJECT_REPO = "/home/demo/fabrik/cli"
    /** Shared-root Git repo with zero chats and no canvas project row yet. */
    const val NOTES_REPO = "/home/demo/notes-app"
    const val ROOT_DIR = "/home/demo"
    const val PLAIN_DIR = "/home/demo/plain"

    const val FABRIK_PROJECT_ID = "proj-fabrik"
    const val CALPLAN_PROJECT_ID = "proj-calplan"
    const val FABRIK_SUBPROJECT_PROJECT_ID = "proj-fabrik-cli"

    const val FABRIK_BOARD_ID = "board-fabrik"
    const val CALPLAN_BOARD_ID = "board-calplan"

    const val SESSION_WIRING = "sess-fabrik-wiring"
    const val SESSION_DETEKT = "sess-fabrik-detekt"
    const val SESSION_CALPLAN = "sess-calplan-week"

    const val RENDER_SAMPLE_ID = "hr_0123456789ab"
    const val ARTIFACT_PLAN_ID = "cca-demo-plan"
    const val ARTIFACT_SVG_ID = "cca-demo-svg"
    const val ARTIFACT_PLAN_PATH = "docs/release-checklist.md"
    const val ARTIFACT_SVG_PATH = "docs/architecture.svg"

    const val PROVIDER_OPENCODE = "opencode"
    const val PROVIDER_CLAUDE = "claude"

    const val MODEL_GEMINI = "gemini-4-neon"
    const val MODEL_DEEPSEEK = "deepseek-1412"
    const val MODEL_CLAUDE = "claude-sonnet-4"

    fun permissions(): PermissionsView = PermissionsView(
        preset = PermissionPreset.FULL,
        allProjects = true,
        caps = Capability.PRESET_FULL,
        roots = listOf(FABRIK_REPO, CALPLAN_REPO),
        terminal = true,
        deviceId = "demo-device",
        deviceName = "Demo Phone",
    )

    fun projects(now: Instant): List<CanvasProject> = listOf(
        CanvasProject(
            id = FABRIK_PROJECT_ID,
            title = "Fabrik",
            repoPath = FABRIK_REPO,
            lastOpenedAt = now.minus(8, ChronoUnit.MINUTES).toString(),
            createdAt = now.minus(45, ChronoUnit.DAYS).toString(),
        ),
        CanvasProject(
            id = CALPLAN_PROJECT_ID,
            title = "Calplan",
            repoPath = CALPLAN_REPO,
            lastOpenedAt = now.minus(3, ChronoUnit.HOURS).toString(),
            createdAt = now.minus(18, ChronoUnit.DAYS).toString(),
        ),
        // Sub-project canvas row that the desktop GUI does not list as a project.
        CanvasProject(
            id = FABRIK_SUBPROJECT_PROJECT_ID,
            title = "cli",
            repoPath = FABRIK_SUBPROJECT_REPO,
            lastOpenedAt = now.minus(1, ChronoUnit.DAYS).toString(),
            createdAt = now.minus(10, ChronoUnit.DAYS).toString(),
        ),
    )

    /** GUI workspace recents (`WorkspaceService.GetRecentRepos`): only top-level projects. */
    fun recentRepos(): List<RecentRepo> = listOf(
        RecentRepo(path = FABRIK_REPO, name = "fabrik", parent = "/home/demo"),
        RecentRepo(path = CALPLAN_REPO, name = "calplan", parent = "/home/demo"),
    )

    /**
     * `ServerInfoService.BrowseDirectories` answer for the single shared root `/home/demo`:
     * top-level Git repos plus one plain folder, including the 0-chat `notes-app`.
     */
    fun browseDirectories(dir: String): ServerDirBrowseResult {
        val clean = dir.trim()
        if (clean.isNotEmpty() && clean != ROOT_DIR) {
            return ServerDirBrowseResult(currentDir = clean, roots = listOf(ROOT_DIR), entries = emptyList())
        }
        return ServerDirBrowseResult(
            currentDir = ROOT_DIR,
            roots = listOf(ROOT_DIR),
            entries = listOf(
                ServerDirEntry(path = FABRIK_REPO, name = "fabrik", isGitRepo = true),
                ServerDirEntry(path = CALPLAN_REPO, name = "calplan", isGitRepo = true),
                ServerDirEntry(path = NOTES_REPO, name = "notes-app", isGitRepo = true),
                ServerDirEntry(path = PLAIN_DIR, name = "plain", isGitRepo = false),
            ),
        )
    }

    fun boards(now: Instant): List<CanvasBoard> = listOf(
        CanvasBoard(
            id = FABRIK_BOARD_ID,
            projectId = FABRIK_PROJECT_ID,
            title = "Main",
            createdAt = now.minus(45, ChronoUnit.DAYS).toString(),
            updatedAt = now.minus(8, ChronoUnit.MINUTES).toString(),
        ),
        CanvasBoard(
            id = CALPLAN_BOARD_ID,
            projectId = CALPLAN_PROJECT_ID,
            title = "Main",
            createdAt = now.minus(18, ChronoUnit.DAYS).toString(),
            updatedAt = now.minus(3, ChronoUnit.HOURS).toString(),
        ),
    )

    fun providers(): List<ProviderDiscovery> = listOf(
        ProviderDiscovery(
            version = "1.2.0",
            provider = PROVIDER_OPENCODE,
            defaultModel = MODEL_GEMINI,
            binary = "opencode",
            configuredBinary = "/usr/local/bin/opencode",
            availableModels = listOf(
                ProviderModel(
                    id = MODEL_GEMINI,
                    label = "Gemini 4 Neon",
                    family = "gemini",
                    familyLabel = "Gemini",
                    reasoningLevels = listOf("low", "medium", "high"),
                    contextWindow = 1_000_000,
                    maxOutput = 65_536,
                ),
                ProviderModel(
                    id = MODEL_DEEPSEEK,
                    label = "DeepSeek 1412",
                    family = "deepseek",
                    familyLabel = "DeepSeek",
                    reasoningLevels = listOf("low", "medium"),
                    contextWindow = 128_000,
                    maxOutput = 16_384,
                ),
            ),
            totalModelsCount = 2,
            modelsCount = 2,
            capabilities = ProviderCapabilities(
                queuedMessages = true,
                activeSteering = true,
                interruptTurn = true,
                interactiveAsk = true,
                interactiveQuestions = true,
                nativeFork = true,
                compact = true,
                resumeSession = true,
            ),
            thinkingEnabled = true,
            installed = true,
            isDefault = true,
            enabled = true,
        ),
        ProviderDiscovery(
            version = "1.0.0",
            provider = PROVIDER_CLAUDE,
            defaultModel = MODEL_CLAUDE,
            binary = "claude",
            configuredBinary = "/usr/local/bin/claude",
            availableModels = listOf(
                ProviderModel(
                    id = MODEL_CLAUDE,
                    label = "Claude Sonnet 4",
                    family = "claude",
                    familyLabel = "Claude",
                    reasoningLevels = listOf("low", "medium", "high"),
                    contextWindow = 200_000,
                    maxOutput = 32_000,
                ),
            ),
            totalModelsCount = 1,
            modelsCount = 1,
            capabilities = ProviderCapabilities(
                queuedMessages = true,
                activeSteering = true,
                interruptTurn = true,
                interactiveAsk = true,
                interactiveQuestions = true,
                compact = true,
                resumeSession = true,
            ),
            thinkingEnabled = true,
            installed = true,
            enabled = true,
        ),
    )

    fun sessions(now: Instant): List<ACPSession> = listOf(
        ACPSession(
            id = SESSION_WIRING,
            title = "Wire Android remote chat",
            provider = PROVIDER_OPENCODE,
            model = MODEL_GEMINI,
            scopeJson = "{}",
            boardId = FABRIK_BOARD_ID,
            accessMode = "ask",
            thinkingLevel = "high",
            threadKind = "chat",
            lastMessageAt = now.minus(12, ChronoUnit.MINUTES).toString(),
            createdAt = now.minus(3, ChronoUnit.HOURS).toString(),
            lastTurnAt = now.minus(12, ChronoUnit.MINUTES).toString(),
            messageCount = 4,
            tokensIn = 18_420,
            tokensOut = 3_180,
            reasoningTokens = 1_240,
        ),
        ACPSession(
            id = SESSION_DETEKT,
            title = "Fix Detekt findings",
            provider = PROVIDER_CLAUDE,
            model = MODEL_CLAUDE,
            scopeJson = "{}",
            boardId = FABRIK_BOARD_ID,
            accessMode = "auto",
            thinkingLevel = "medium",
            threadKind = "chat",
            lastMessageAt = now.minus(1, ChronoUnit.DAYS).toString(),
            createdAt = now.minus(2, ChronoUnit.DAYS).toString(),
            lastTurnAt = now.minus(1, ChronoUnit.DAYS).toString(),
            messageCount = 4,
            tokensIn = 12_100,
            tokensOut = 2_450,
        ),
        ACPSession(
            id = SESSION_CALPLAN,
            title = "Plan week of Dec 15",
            provider = PROVIDER_OPENCODE,
            model = MODEL_DEEPSEEK,
            scopeJson = "{}",
            boardId = CALPLAN_BOARD_ID,
            accessMode = "ask",
            thinkingLevel = "auto",
            threadKind = "chat",
            lastMessageAt = now.minus(3, ChronoUnit.HOURS).toString(),
            createdAt = now.minus(1, ChronoUnit.DAYS).toString(),
            lastTurnAt = now.minus(3, ChronoUnit.HOURS).toString(),
            messageCount = 4,
            tokensIn = 9_320,
            tokensOut = 1_870,
        ),
    )

    fun histories(now: Instant): Map<String, List<ChatMessage>> = mapOf(
        SESSION_WIRING to wiringHistory(now),
        SESSION_DETEKT to detektHistory(now),
        SESSION_CALPLAN to calplanHistory(now),
    )

    fun htmlRenders(now: Instant): Map<String, CanvasChatHTMLRender> = mapOf(
        "$SESSION_WIRING::$RENDER_SAMPLE_ID" to CanvasChatHTMLRender(
            id = RENDER_SAMPLE_ID,
            sessionId = SESSION_WIRING,
            turnId = "turn-demo",
            title = "Release readiness",
            html = SAMPLE_HTML_RENDER,
            createdAt = now.minus(12, ChronoUnit.MINUTES).toString(),
            height = 320,
        ),
    )

    fun liveHtmlRender(sessionId: String, turnId: String): CanvasChatHTMLRender =
        CanvasChatHTMLRender(
            id = RENDER_SAMPLE_ID,
            sessionId = sessionId,
            turnId = turnId,
            title = "Release readiness",
            html = SAMPLE_HTML_RENDER,
            createdAt = Instant.now().toString(),
            height = 320,
        )

    fun artifacts(now: Instant): Map<String, List<CanvasChatArtifact>> = mapOf(
        SESSION_WIRING to listOf(
            CanvasChatArtifact(
                id = ARTIFACT_PLAN_ID,
                sessionId = SESSION_WIRING,
                messageId = "msg-wiring-4",
                kind = "plan",
                title = "Release checklist",
                summary = "Markdown plan with a checklist and status table",
                path = ARTIFACT_PLAN_PATH,
                absPath = "$FABRIK_REPO/$ARTIFACT_PLAN_PATH",
                scope = "repo",
                mimeType = "text/markdown",
                revision = 2,
                requestFeedback = true,
                createdAt = now.minus(14, ChronoUnit.MINUTES).toString(),
                updatedAt = now.minus(12, ChronoUnit.MINUTES).toString(),
            ),
            CanvasChatArtifact(
                id = ARTIFACT_SVG_ID,
                sessionId = SESSION_WIRING,
                messageId = "",
                kind = "diagram",
                title = "Architecture sketch",
                summary = "Session-scoped SVG artifact",
                path = ARTIFACT_SVG_PATH,
                absPath = "$FABRIK_REPO/$ARTIFACT_SVG_PATH",
                scope = "repo",
                mimeType = "image/svg+xml",
                revision = 1,
                requestFeedback = false,
                createdAt = now.minus(15, ChronoUnit.MINUTES).toString(),
                updatedAt = now.minus(13, ChronoUnit.MINUTES).toString(),
            ),
        ),
    )

    fun artifactFiles(): Map<String, RepoFileContent> = mapOf(
        ARTIFACT_PLAN_ID to RepoFileContent(
            mimeType = "text/markdown",
            absPath = "$FABRIK_REPO/$ARTIFACT_PLAN_PATH",
            content = RELEASE_CHECKLIST_MD,
            path = ARTIFACT_PLAN_PATH,
            previewKind = "markdown",
            language = "markdown",
            sizeBytes = RELEASE_CHECKLIST_MD.toByteArray().size.toLong(),
            lineCount = RELEASE_CHECKLIST_MD.lines().size,
            exists = true,
        ),
        ARTIFACT_SVG_ID to RepoFileContent(
            mimeType = "image/svg+xml",
            absPath = "$FABRIK_REPO/$ARTIFACT_SVG_PATH",
            content = ARCHITECTURE_SVG,
            path = ARTIFACT_SVG_PATH,
            previewKind = "svg",
            language = "xml",
            sizeBytes = ARCHITECTURE_SVG.toByteArray().size.toLong(),
            lineCount = ARCHITECTURE_SVG.lines().size,
            exists = true,
        ),
    )

    fun artifactBinaries(): Map<String, RepoBinaryContent> = emptyMap()

    fun liveSuggestedActions(): List<SuggestedAction> = listOf(
        SuggestedAction(
            id = "act-review",
            label = "Review diff",
            prompt = "Review the diff and call out risks",
            kind = "send",
        ),
        SuggestedAction(
            id = "act-ship",
            label = "Ship it",
            prompt = "/ship",
            kind = "slash",
        ),
        SuggestedAction(
            id = "act-tests",
            label = "Write tests",
            prompt = "Add tests for the new renderings",
            kind = "draft",
        ),
    )

    private fun wiringHistory(now: Instant): List<ChatMessage> = listOf(
        message(
            id = "msg-wiring-1",
            sessionId = SESSION_WIRING,
            role = "user",
            body = "Wire the Android app to the fabrik://pair deep link and keep the WebSocket " +
                "alive across rotation.",
            at = now.minus(96, ChronoUnit.MINUTES),
        ),
        message(
            id = "msg-wiring-2",
            sessionId = SESSION_WIRING,
            role = "assistant",
            body = WIRING_REPLY,
            at = now.minus(92, ChronoUnit.MINUTES),
            activity = toolActivity(
                thinking = "I'll inspect MainActivity, add a router for fabrik://pair and keep one " +
                    "session owner outside the activity.",
                tool = "read",
                toolKind = "read",
                title = "Read MainActivity.kt",
                detail = "Inspecting the current entry point",
            ) + toolActivity(
                thinking = "Now I'll verify the debug build still compiles.",
                tool = "exec",
                toolKind = "exec",
                title = "Run debug build",
                detail = "Compiling the app module",
                command = "./gradlew :app:assembleDebug",
            ),
        ),
        message(
            id = "msg-wiring-3",
            sessionId = SESSION_WIRING,
            role = "user",
            body = "Does the demo environment work completely offline?",
            at = now.minus(16, ChronoUnit.MINUTES),
        ),
        message(
            id = "msg-wiring-4",
            sessionId = SESSION_WIRING,
            role = "assistant",
            body = RENDER_REPLY,
            at = now.minus(12, ChronoUnit.MINUTES),
            activity = listOf(
                PatchEvent(
                    kind = "html_render",
                    htmlRender = HTMLRenderRef(
                        id = RENDER_SAMPLE_ID,
                        title = "Release readiness",
                        height = 320,
                    ),
                ),
                PatchEvent(
                    kind = "suggested_actions",
                    suggestedActions = liveSuggestedActions(),
                ),
            ),
        ),
    )

    private fun detektHistory(now: Instant): List<ChatMessage> = listOf(
        message(
            id = "msg-detekt-1",
            sessionId = SESSION_DETEKT,
            role = "user",
            body = "Detekt reports TooManyFunctions. Which functions should move out first?",
            at = now.minus(27, ChronoUnit.HOURS),
        ),
        message(
            id = "msg-detekt-2",
            sessionId = SESSION_DETEKT,
            role = "assistant",
            body = DETEKT_REPLY,
            at = now.minus(27, ChronoUnit.HOURS).plusSeconds(80),
            activity = toolActivity(
                thinking = "The mock session mixes RPC dispatch with streaming logic; splitting " +
                    "handlers into small private functions keeps the class readable.",
                tool = "search",
                toolKind = "search",
                title = "Search TooManyFunctions suppressions",
                detail = "Checking existing suppressions across android/",
            ),
        ),
        message(
            id = "msg-detekt-3",
            sessionId = SESSION_DETEKT,
            role = "user",
            body = "Great, run the full check afterwards.",
            at = now.minus(25, ChronoUnit.HOURS),
        ),
        message(
            id = "msg-detekt-4",
            sessionId = SESSION_DETEKT,
            role = "assistant",
            body = "Ran `detekt` across all seven modules — zero issues. The build is clean.",
            at = now.minus(24, ChronoUnit.HOURS),
        ),
    )

    private fun calplanHistory(now: Instant): List<ChatMessage> = listOf(
        message(
            id = "msg-calplan-1",
            sessionId = SESSION_CALPLAN,
            role = "user",
            body = "Draft a focus plan for the week with two deep-work blocks per day.",
            at = now.minus(4, ChronoUnit.HOURS),
        ),
        message(
            id = "msg-calplan-2",
            sessionId = SESSION_CALPLAN,
            role = "assistant",
            body = CALPLAN_REPLY,
            at = now.minus(3, ChronoUnit.HOURS).plusSeconds(45),
            activity = toolActivity(
                thinking = "I'll check the calendar constraints and propose a realistic weekly plan.",
                tool = "exec",
                toolKind = "exec",
                title = "Inspect calendar export",
                detail = "Reading events for the week of Dec 15",
                command = "calplan export --week 2026-12-14",
            ),
        ),
        message(
            id = "msg-calplan-3",
            sessionId = SESSION_CALPLAN,
            role = "user",
            body = "Move Thursday's review block to the afternoon.",
            at = now.minus(3, ChronoUnit.HOURS),
        ),
        message(
            id = "msg-calplan-4",
            sessionId = SESSION_CALPLAN,
            role = "assistant",
            body = "Done — the Thursday review now sits from 14:00 to 15:30, with a 30 minute " +
                "buffer before the status sync.",
            at = now.minus(3, ChronoUnit.HOURS).plusSeconds(30),
        ),
    )

    private fun message(
        id: String,
        sessionId: String,
        role: String,
        body: String,
        at: Instant,
        activity: List<PatchEvent> = emptyList(),
    ): ChatMessage = ChatMessage(
        id = id,
        sessionId = sessionId,
        role = role,
        body = body,
        activityJson = activity.takeIf { it.isNotEmpty() }?.let { patches ->
            FabrikJson.encodeToString(ListSerializer(PatchEvent.serializer()), patches)
        },
        createdAt = at.toString(),
    )

    private fun toolActivity(
        thinking: String,
        tool: String,
        toolKind: String,
        title: String,
        detail: String,
        command: String? = null,
    ): List<PatchEvent> = listOf(
        PatchEvent(kind = "thinking", detail = thinking),
        PatchEvent(
            kind = "tool_start",
            taskId = "task-$tool-1",
            tool = tool,
            toolKind = toolKind,
            title = title,
            detail = detail,
            status = "running",
            exec = command?.let { ToolExecEvent(command = it, cwd = "/home/demo", running = true) },
        ),
        PatchEvent(
            kind = "tool_end",
            taskId = "task-$tool-1",
            tool = tool,
            toolKind = toolKind,
            title = title,
            status = "done",
            exec = command?.let {
                ToolExecEvent(command = it, cwd = "/home/demo", exitCode = 0, output = "ok")
            },
        ),
    )

    private val WIRING_REPLY = """
        I wired the deep link and session lifecycle:

        1. **Deep links** — `DeepLinkRouter` accepts only `fabrik://pair`.
        2. **Session owner** — `FabrikApplication` keeps one `SupervisorJob` scope.
        3. **Navigation** — two routes: `Environments` and `Chat`.

        ```kotlin
        class ActiveSessionManager(
            private val repository: EnvironmentRepository,
            private val scope: CoroutineScope,
        ) {
            fun onAppForeground() = activeSession?.reconnectNow()
        }
        ```

        The debug build is ready to try against the demo environment.
    """.trimIndent()

    private val RENDER_REPLY = """
        Yes. `MockFabrikRemoteSession` implements the full `FabrikRemoteSession` interface in memory,
        so chat, streaming, permissions and renderings all work without a server.

        | Surface | Status | Checks |
        | :--- | :---: | ---: |
        | Deep links | Done | 4 |
        | Inline renderings | Ready | 12 |
        | Artifacts | Ready | 6 |

        > [!TIP]
        > Tap **Source** or **Expand** on the visual above. Cards resize automatically and follow the active theme.

        ```mermaid
        flowchart LR
          Phone[Android app] --> Host[Fabrik server]
          Host --> Tools[Agents and tools]
        ```

        ```actions
        [{"id":"demo-a1","label":"Test the live stream","prompt":"Build a release checklist","kind":"send"},
         {"id":"demo-a2","label":"Review risks","prompt":"List the top release risks","kind":"draft"}]
        ```
    """.trimIndent()

    private val DETEKT_REPLY = """
        Split the dispatch table and keep the streaming loop in its own private methods:

        ```kotlin
        private val handlers: Map<String, suspend (JsonArray) -> JsonElement?> = mapOf(
            RpcMethods.ChatService.SEND_STREAM to { args -> encode(streamTurn(args)) },
            RpcMethods.ChatService.HISTORY to { args -> encode(history(args)) },
        )
        ```

        That keeps every function under the complexity thresholds without raising them.
    """.trimIndent()

    private val CALPLAN_REPLY = """
        Here is the weekly plan:

        - **Monday / Wednesday / Friday** — two 90 minute deep-work blocks (09:00 and 14:00).
        - **Tuesday / Thursday** — one deep-work block plus a review block.
        - **Buffer** — 30 minutes between blocks for notes and email.

        ```text
        09:00-10:30  Deep work 1
        10:30-11:00  Buffer
        14:00-15:30  Deep work 2
        ```
    """.trimIndent()

    private val SAMPLE_HTML_RENDER = """
        <style>
          * { box-sizing: border-box; }
          .stats { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
          .tile { border: 1px solid var(--border); background: var(--card); border-radius: var(--radius); padding: 12px; }
          .label { font-size: 12px; color: var(--muted-foreground); }
          .value { font-size: 24px; font-weight: 600; color: var(--foreground); margin-top: 2px; }
          .progress { height: 10px; border-radius: 999px; background: var(--muted); overflow: hidden; margin-top: 12px; }
          .fill { height: 100%; width: 72%; background: var(--chart-1); transition: width 200ms ease; }
          button { margin-top: 12px; border: 1px solid var(--accent-surface); background: var(--accent-surface); color: var(--accent-surface-foreground); border-radius: 999px; padding: 8px 12px; font: inherit; }
        </style>
        <div class="stats">
          <div class="tile"><div class="label">Checks</div><div class="value" id="checks">18</div></div>
          <div class="tile"><div class="label">Coverage</div><div class="value">72%</div></div>
          <div class="tile"><div class="label">Open tasks</div><div class="value" id="tasks">3</div></div>
        </div>
        <div class="tile" style="margin-top: 10px;">
          <div class="label">Release readiness</div>
          <div class="progress"><div class="fill" id="fill"></div></div>
          <button id="run" type="button">Run another check</button>
        </div>
        <script>
          (function () {
            var checks = 18;
            var tasks = 3;
            var fill = 72;
            var button = document.getElementById('run');
            button.addEventListener('click', function () {
              checks += 1;
              fill = Math.min(100, fill + 4);
              if (tasks > 0 && checks % 2 === 0) { tasks -= 1; }
              document.getElementById('checks').textContent = String(checks);
              document.getElementById('tasks').textContent = String(tasks);
              document.getElementById('fill').style.width = fill + '%';
              button.textContent = 'Checks: ' + checks;
            });
          })();
        </script>
    """.trimIndent()

    private val RELEASE_CHECKLIST_MD = """
        # Release checklist

        | Step | Status |
        | :--- | :---: |
        | Pair device | Done |
        | Inline renders | Done |
        | Artifact previews | Ready |

        - [x] Wire the remote protocol
        - [ ] Tag the release

        > [!NOTE]
        > This artifact is rendered natively inside the Android app.
    """.trimIndent()

    private val ARCHITECTURE_SVG = """
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 240" role="img" aria-label="Architecture sketch">
          <style>
            text { font-family: sans-serif; font-size: 16px; fill: #f4f4f5; }
            .box { fill: rgba(56, 189, 248, 0.16); stroke: #38bdf8; stroke-width: 2; }
            .edge { stroke: #a1a1aa; stroke-width: 2; fill: none; }
          </style>
          <rect class="box" x="24" y="88" width="150" height="64" rx="12"/>
          <text x="55" y="126">Android app</text>
          <rect class="box" x="245" y="88" width="150" height="64" rx="12"/>
          <text x="270" y="126">WebSocket</text>
          <rect class="box" x="466" y="88" width="150" height="64" rx="12"/>
          <text x="493" y="126">Fabrik host</text>
          <path class="edge" d="M174 120 H245"/>
          <path class="edge" d="M395 120 H466"/>
        </svg>
    """.trimIndent()
}
