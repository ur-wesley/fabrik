package io.w4y.fabrik.core.network.rpc

import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.ResyncReason
import io.w4y.fabrik.core.network.ws.RpcException
import io.w4y.fabrik.core.protocol.ACPSession
import io.w4y.fabrik.core.protocol.ChatQueueItem
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.RpcMethods
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

@Suppress("LargeClass", "TooManyFunctions")
class FabrikChatApiTest {
    @Test
    fun projectsBoardsAndCreateBoardEncodeArgs(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json(
                """[{"id":"p1","title":"Repo","repo_path":"/work/repo",""" +
                    """"last_opened_at":"2026-01-01T00:00:00Z"}]""",
            )
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) { args ->
            assertEquals("p1", args.single().jsonPrimitive.content)
            json("""[{"id":"b1","project_id":"p1","title":"Main"}]""")
        }
        fake.on(RpcMethods.CanvasService.CREATE_BOARD) { args ->
            val projectId = args[0].jsonPrimitive.content
            val title = args[1].jsonPrimitive.content
            json("""{"id":"b2","project_id":"$projectId","title":"$title"}""")
        }
        val api = FabrikChatApi(fake)

        val projects = api.listProjects()
        assertEquals("p1", projects.single().id)
        assertEquals("/work/repo", projects.single().repoPath)
        val boards = api.listBoards("p1")
        assertEquals("Main", boards.single().title)
        val created = api.createBoard("p1", "Main")
        assertEquals("b2", created.id)
        assertEquals("Main", created.title)
        assertEquals(
            listOf("p1", "Main"),
            fake.calls.last().args.map { it.jsonPrimitive.content },
        )
        assertEquals(3, fake.calls.size)
    }

    @Test
    fun workspaceRecentReposDecodeGuiProjectList(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.WorkspaceService.GET_RECENT_REPOS) { args ->
            assertTrue(args.isEmpty())
            json(
                """[{"path":"C:\\Arbeit\\fabrik","name":"fabrik","parent":"C:\\Arbeit"},""" +
                    """{"path":"/home/me/calplan","name":"calplan","parent":"/home/me"}]""",
            )
        }
        val api = FabrikChatApi(fake)

        val repos = api.listRecentRepos()
        assertEquals(listOf("C:\\Arbeit\\fabrik", "/home/me/calplan"), repos.map { it.path })
        assertEquals("fabrik", repos.first().name)
        assertEquals("C:\\Arbeit", repos.first().parent)
        assertEquals(RpcMethods.WorkspaceService.GET_RECENT_REPOS, fake.calls.single().method)
    }

    @Test
    fun browseDirectoriesEncodesArgsAndDecodesSnakeCaseListing(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) { args ->
            assertEquals("", args[0].jsonPrimitive.content)
            assertEquals("false", args[1].jsonPrimitive.content)
            json(
                """{"current_dir":"/home/me","parent_dir":"/home","roots":["/home/me"],""" +
                    """"entries":[{"path":"/home/me/app","name":"app","is_git_repo":true},""" +
                    """{"path":"/home/me/plain","name":"plain","is_git_repo":false}]}""",
            )
        }
        val api = FabrikChatApi(fake)

        val listing = api.browseDirectories()

        assertEquals("/home/me", listing.currentDir)
        assertEquals("/home", listing.parentDir)
        assertEquals(listOf("/home/me"), listing.roots)
        assertEquals(listOf("app", "plain"), listing.entries.map { it.name })
        assertTrue(listing.entries.first().isGitRepo)
        assertFalse(listing.entries.last().isGitRepo)
        assertCall(fake, RpcMethods.ServerInfoService.BROWSE_DIRECTORIES, "", "false")
    }

    @Test
    fun discoverRootReposReadsSingleRootGitReposDeduped(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) {
            json(
                """{"current_dir":"C:/Arbeit","roots":["C:/Arbeit"],"entries":[""" +
                    """{"path":"C:\\Arbeit\\notes-app","name":"notes-app","is_git_repo":true},""" +
                    """{"path":"c:/arbeit/NOTES-APP","name":"dup","is_git_repo":true},""" +
                    """{"path":"C:\\Arbeit\\plain","name":"plain","is_git_repo":false}]}""",
            )
        }
        val repos = FabrikChatApi(fake).discoverRootRepos()

        assertEquals(listOf("C:\\Arbeit\\notes-app"), repos.map { it.path })
        assertEquals("notes-app", repos.single().name)
        assertEquals("C:/Arbeit", repos.single().parent)
        assertEquals(1, fake.calls.size)
    }

    @Test
    fun discoverRootReposProbesEveryRootOnMultiRootServer(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        val dirs = mutableListOf<String>()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) { args ->
            val dir = args[0].jsonPrimitive.content
            dirs += dir
            when (dir) {
                "" -> json(
                    """{"current_dir":"","parent_dir":"","roots":["/root-a","/root-b"],""" +
                        """"entries":[{"path":"/root-a","name":"a","is_git_repo":false},""" +
                        """{"path":"/root-b","name":"b","is_git_repo":false}]}""",
                )
                "/root-a" -> json(
                    """{"current_dir":"/root-a","roots":["/root-a","/root-b"],""" +
                        """"entries":[{"path":"/root-a/alpha","name":"alpha","is_git_repo":true},""" +
                        """{"path":"/root-a/plain","name":"plain","is_git_repo":false}]}""",
                )
                else -> json(
                    """{"current_dir":"/root-b","roots":["/root-a","/root-b"],""" +
                        """"entries":[{"path":"/root-a/alpha","name":"alpha","is_git_repo":true},""" +
                        """{"path":"/root-b/beta","name":"beta","is_git_repo":true}]}""",
                )
            }
        }

        val repos = FabrikChatApi(fake).discoverRootRepos()

        assertEquals(setOf("", "/root-a", "/root-b"), dirs.toSet())
        assertEquals(listOf("/root-a/alpha", "/root-b/beta"), repos.map { it.path })
    }

    @Test
    fun discoverRootReposReturnsEmptyOnFailureAndKeepsWorkingRoots(): Unit = runBlocking {
        val failing = FakeRemoteSession()
        failing.onUnknown(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES)
        assertTrue(FabrikChatApi(failing).discoverRootRepos().isEmpty())

        val partial = FakeRemoteSession()
        partial.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) { args ->
            when (args[0].jsonPrimitive.content) {
                "" -> json("""{"current_dir":"","roots":["/a","/b"],"entries":[]}""")
                "/a" -> throw RpcException(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES, "browse failed")
                else -> json(
                    """{"current_dir":"/b","roots":["/a","/b"],""" +
                        """"entries":[{"path":"/b/repo","name":"repo","is_git_repo":true}]}""",
                )
            }
        }

        assertEquals(listOf("/b/repo"), FabrikChatApi(partial).discoverRootRepos().map { it.path })
    }

    @Test
    fun discoverRootReposMarksSingleRootContainerAndPrefersGitOrFabrikChildren(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) {
            json(
                """{"current_dir":"/workspace","roots":["/workspace"],"entries":[""" +
                    """{"path":"/workspace/my-project","name":"my-project","is_git_repo":true},""" +
                    """{"path":"/workspace/notes","name":"notes","is_git_repo":false,"has_fabrik":true},""" +
                    """{"path":"/workspace/plain","name":"plain","is_git_repo":false}]}""",
            )
        }
        val discovery = FabrikChatApi(fake).discoverRootReposWithContainers()

        assertEquals(
            listOf("/workspace/my-project", "/workspace/notes"),
            discovery.repos.map { it.path },
        )
        assertEquals(setOf("/workspace"), discovery.containerRoots)
        assertEquals(discovery.repos, FabrikChatApi(fake).discoverRootRepos())
    }

    @Test
    fun discoverRootReposDiscoversNonGitChildFoldersOnContainerRoot(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) {
            json(
                """{"current_dir":"/workspace","roots":["/workspace"],"entries":[""" +
                    """{"path":"/workspace/my-app","name":"my-app","is_git_repo":false},""" +
                    """{"path":"/workspace/node_modules","name":"node_modules","is_git_repo":false},""" +
                    """{"path":"/workspace/dist","name":"dist","is_git_repo":false},""" +
                    """{"path":"/workspace/.hidden","name":".hidden","is_git_repo":false}]}""",
            )
        }
        val discovery = FabrikChatApi(fake).discoverRootReposWithContainers()

        assertEquals(listOf("/workspace/my-app"), discovery.repos.map { it.path })
        assertEquals("my-app", discovery.repos.single().name)
        assertEquals(setOf("/workspace"), discovery.containerRoots)
    }

    @Test
    fun discoverRootReposFallsBackToRootItselfWhenNoProjectChildren(): Unit = runBlocking {
        val noiseOnly = FakeRemoteSession()
        noiseOnly.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) {
            json(
                """{"current_dir":"/workspace","roots":["/workspace"],"entries":[""" +
                    """{"path":"/workspace/node_modules","name":"node_modules","is_git_repo":false},""" +
                    """{"path":"/workspace/build","name":"build","is_git_repo":false}]}""",
            )
        }
        val noiseDiscovery = FabrikChatApi(noiseOnly).discoverRootReposWithContainers()
        assertEquals(listOf("/workspace"), noiseDiscovery.repos.map { it.path })
        assertTrue(noiseDiscovery.containerRoots.isEmpty())

        val emptyRoot = FakeRemoteSession()
        emptyRoot.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) {
            json("""{"current_dir":"/repo","roots":["/repo"],"entries":[]}""")
        }
        val rootDiscovery = FabrikChatApi(emptyRoot).discoverRootReposWithContainers()
        assertEquals(listOf("/repo"), rootDiscovery.repos.map { it.path })
        assertTrue(rootDiscovery.containerRoots.isEmpty())
    }

    @Test
    fun discoverRootReposKeepsMultiRootGitRepoRootsWithoutProbingChildren(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        val dirs = mutableListOf<String>()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) { args ->
            val dir = args[0].jsonPrimitive.content
            dirs += dir
            assertEquals("", dir)
            json(
                """{"current_dir":"","parent_dir":"","roots":["C:/arbeit/fabrik","C:/Arbeit/easycore"],""" +
                    """"entries":[{"path":"C:\\arbeit\\fabrik","name":"fabrik","is_git_repo":true},""" +
                    """{"path":"C:\\Arbeit\\easycore","name":"easycore","is_git_repo":true}]}""",
            )
        }
        val discovery = FabrikChatApi(fake).discoverRootReposWithContainers()

        assertEquals(listOf("C:\\arbeit\\fabrik", "C:\\Arbeit\\easycore"), discovery.repos.map { it.path })
        assertEquals(listOf(""), dirs)
        assertTrue(discovery.containerRoots.isEmpty())
    }

    @Test
    fun discoverRootReposMarksMultiRootContainerAndProbesItsChildren(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.BROWSE_DIRECTORIES) { args ->
            val dir = args[0].jsonPrimitive.content
            when (dir) {
                "" -> json(
                    """{"current_dir":"","roots":["C:/Arbeit","C:/repos"],"entries":[""" +
                        """{"path":"C:\\Arbeit","name":"Arbeit","is_git_repo":false},""" +
                        """{"path":"C:\\repos","name":"repos","is_git_repo":true}]}""",
                )
                "C:\\Arbeit" -> json(
                    """{"current_dir":"C:\\Arbeit","roots":["C:/Arbeit","C:/repos"],"entries":[""" +
                        """{"path":"C:\\Arbeit\\fabrik","name":"fabrik","is_git_repo":true},""" +
                        """{"path":"C:\\Arbeit\\easycore","name":"easycore","is_git_repo":true},""" +
                        """{"path":"C:\\Arbeit\\app","name":"app","is_git_repo":false,"has_fabrik":true}]}""",
                )
                else -> error("unexpected browse dir: $dir")
            }
        }
        val discovery = FabrikChatApi(fake).discoverRootReposWithContainers()

        assertEquals(
            listOf("C:\\Arbeit\\fabrik", "C:\\Arbeit\\easycore", "C:\\Arbeit\\app", "C:\\repos"),
            discovery.repos.map { it.path },
        )
        assertEquals(setOf("C:/Arbeit"), discovery.containerRoots)
    }

    @Test
    fun startSessionSendsAllOptionsAndDefaults(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.START_WITH_OPTIONS) { args ->
            json(
                """{"id":"s1","board_id":"${args[0].jsonPrimitive.content}",""" +
                    """"provider":"${args[1].jsonPrimitive.content}",""" +
                    """"model":"${args[2].jsonPrimitive.content}",""" +
                    """"agent":"${args[4].jsonPrimitive.content}",""" +
                    """"thinking_level":"${args[5].jsonPrimitive.content}",""" +
                    """"access_mode":"${args[6].jsonPrimitive.content}"}""",
            )
        }
        val api = FabrikChatApi(fake)

        val session = api.startSession(
            boardId = "b1",
            provider = "opencode",
            model = "m1",
            scopeJson = """{"repo":"/r"}""",
            agent = "build",
            thinkingLevel = "high",
            accessMode = "edit",
        )
        assertEquals("s1", session.id)
        assertEquals("build", session.agent)
        assertEquals("high", session.thinkingLevel)
        assertEquals("edit", session.accessMode)
        val fullArgs = fake.calls.last().args
        assertEquals(RpcMethods.ChatService.START_WITH_OPTIONS, fake.calls.last().method)
        assertEquals(
            listOf("b1", "opencode", "m1", """{"repo":"/r"}""", "build", "high", "edit"),
            fullArgs.map { it.jsonPrimitive.content },
        )

        api.startSession("b1", "opencode", "m1")
        assertEquals(
            listOf("b1", "opencode", "m1", "{}", "", "", ""),
            fake.calls.last().args.map { it.jsonPrimitive.content },
        )
    }

    @Test
    fun sessionLifecycleRpcsEncodeArgs(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.LIST_ACTIVE_SESSIONS) {
            json("""[{"session_id":"s1","board_id":"b1","repo_path":"/repo","title":"Live","provider":"opencode"}]""")
        }
        fake.on(RpcMethods.ChatService.LIST_SESSIONS) { args ->
            assertEquals("b1", args.single().jsonPrimitive.content)
            jsonArray(ACPSession(id = "s1", boardId = "b1", title = "One"))
        }
        fake.on(RpcMethods.ChatService.GET_SESSION) { args ->
            jsonObject(sessionWithTitle(args[0].jsonPrimitive.content, "Fetched"))
        }
        fake.on(RpcMethods.ChatService.RENAME) { args ->
            jsonObject(sessionWithTitle(args[0].jsonPrimitive.content, args[1].jsonPrimitive.content))
        }
        fake.on(RpcMethods.ChatService.ARCHIVE) { args ->
            val archivedAt = if (args[1].jsonPrimitive.content == "true") "2026-01-02T00:00:00Z" else ""
            jsonObject(ACPSession(id = args[0].jsonPrimitive.content, archivedAt = archivedAt))
        }
        fake.on(RpcMethods.ChatService.CLOSE) { args ->
            jsonObject(ACPSession(id = args[0].jsonPrimitive.content))
        }
        fake.on(RpcMethods.ChatService.FORK) { args ->
            jsonObject(ACPSession(id = "forked", parentSessionId = args[0].jsonPrimitive.content))
        }
        fake.on(RpcMethods.ChatService.COMPACT) { args ->
            jsonObject(ACPSession(id = args[0].jsonPrimitive.content))
        }
        val api = FabrikChatApi(fake)

        assertEquals("s1", api.listActiveSessions().single().sessionId)
        assertEquals("One", api.listSessions("b1").single().title)
        assertEquals("Fetched", api.getSession("s1").title)
        assertEquals("Renamed", api.renameSession("s1", "Renamed").title)
        assertEquals("2026-01-02T00:00:00Z", api.archiveSession("s1").archivedAt)
        assertEquals("", api.archiveSession("s1", archived = false).archivedAt)
        assertEquals("s1", api.closeSession("s1").id)
        assertEquals("forked", api.forkSession("s1", "m1").id)
        assertEquals("s1", api.compactSession("s1").id)

        val tail = fake.calls.takeLast(9)
        assertEquals(
            listOf("s1", "m1"),
            tail.first { it.method == RpcMethods.ChatService.FORK }.args.map { it.jsonPrimitive.content },
        )
        assertCall(fake, RpcMethods.ChatService.RENAME, "s1", "Renamed")
        assertEquals(
            listOf(listOf("s1", "true"), listOf("s1", "false")),
            fake.calls.filter { it.method == RpcMethods.ChatService.ARCHIVE }
                .map { call -> call.args.map { it.jsonPrimitive.content } },
        )
        assertCall(fake, RpcMethods.ChatService.CLOSE, "s1")
        assertCall(fake, RpcMethods.ChatService.COMPACT, "s1")
    }

    @Test
    fun providersModelsAndDiscoveryDecode(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.ACP_DISCOVERY) {
            json(
                """[{"provider":"opencode","default_model":"m1","available_models":[] ,""" +
                    """"capabilities":{"queued_messages":true,"active_steering":true},""" +
                    """"installed":true,"enabled":true}]""",
            )
        }
        fake.on(RpcMethods.ChatService.LIST_MODELS) { args ->
            assertEquals("opencode", args.single().jsonPrimitive.content)
            json("""[{"id":"m1","label":"Model One","reasoning_levels":["low","high"]}]""")
        }
        fake.on(RpcMethods.ChatService.SET_PROVIDER) { args ->
            jsonObject(
                ACPSession(
                    id = args[0].jsonPrimitive.content,
                    provider = args[1].jsonPrimitive.content,
                    model = args[2].jsonPrimitive.content,
                ),
            )
        }
        fake.on(RpcMethods.ChatService.SET_THINKING) { args ->
            jsonObject(
                ACPSession(id = args[0].jsonPrimitive.content, thinkingLevel = args[1].jsonPrimitive.content),
            )
        }
        fake.on(RpcMethods.ChatService.SET_AGENT) { args ->
            jsonObject(ACPSession(id = args[0].jsonPrimitive.content, agent = args[1].jsonPrimitive.content))
        }
        fake.on(RpcMethods.ChatService.SET_ACCESS_MODE) { args ->
            jsonObject(
                ACPSession(id = args[0].jsonPrimitive.content, accessMode = args[1].jsonPrimitive.content),
            )
        }
        val api = FabrikChatApi(fake)

        val discovery = api.acpDiscovery().single()
        assertEquals("opencode", discovery.provider)
        assertTrue(discovery.capabilities.queuedMessages)
        assertTrue(discovery.capabilities.activeSteering)
        val models = api.listModels("opencode")
        assertEquals("Model One", models.single().label)
        assertEquals(listOf("low", "high"), models.single().reasoningLevels)
        assertEquals("m2", api.setProvider("s1", "opencode", "m2").model)
        assertEquals("high", api.setThinking("s1", "high").thinkingLevel)
        assertEquals("build", api.setAgent("s1", "build").agent)
        assertEquals("edit", api.setAccessMode("s1", "edit").accessMode)
        assertCall(fake, RpcMethods.ChatService.SET_PROVIDER, "s1", "opencode", "m2")
        assertCall(fake, RpcMethods.ChatService.SET_THINKING, "s1", "high")
        assertCall(fake, RpcMethods.ChatService.SET_AGENT, "s1", "build")
        assertCall(fake, RpcMethods.ChatService.SET_ACCESS_MODE, "s1", "edit")
    }

    @Test
    fun chatStreamQueueAndPromptRpcs(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.HISTORY) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals(50, args[1].jsonPrimitive.content.toInt())
            json("""[{"id":"m1","session_id":"s1","role":"user","body":"hi","created_at":"2026-01-01T00:00:00Z"}]""")
        }
        fake.on(RpcMethods.ChatService.ACTIVE_TURN) {
            json("""{"turn_id":"t1","active":true,"last_index":2,"events":[{"kind":"agent","reply":"x"}]}""")
        }
        fake.on(RpcMethods.ChatService.SEND_STREAM) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("hello", args[1].jsonPrimitive.content)
            json(
                """{"events":[{"kind":"agent","reply":"hi"}],"replies":["hi"],""" +
                    """"session":{"id":"s1","title":"T"},"artifacts_changed":true}""",
            )
        }
        fake.on(RpcMethods.ChatService.LIST_QUEUE) {
            json(
                """{"session_id":"s1","items":[{"id":"q1","session_id":"s1","body":"later","position":1}],""" +
                    """"paused":false,"started_id":"","can_steer":true}""",
            )
        }
        fake.on(RpcMethods.ChatService.ENQUEUE) { args ->
            FabrikJson.encodeToJsonElement(
                ChatQueueItem.serializer(),
                ChatQueueItem(
                    id = "q2",
                    sessionId = args[0].jsonPrimitive.content,
                    body = args[1].jsonPrimitive.content,
                    attachmentsJson = args[2].jsonPrimitive.content,
                ),
            )
        }
        fake.on(RpcMethods.ChatService.STEER_DIRECT) {
            json("""{"mode":"live_injected","start_now":false}""")
        }
        fake.onNull(
            RpcMethods.ChatService.INTERRUPT,
            RpcMethods.ChatService.CANCEL,
            RpcMethods.ChatService.REMOVE_QUEUED,
            RpcMethods.ChatService.RESUME_QUEUE,
            RpcMethods.ChatService.REPLY_PERMISSION,
            RpcMethods.ChatService.REPLY_QUESTION,
            RpcMethods.ChatService.REJECT_QUESTION,
        )
        val api = FabrikChatApi(fake)

        val history = api.history("s1")
        assertEquals("hi", history.single().body)
        val turn = api.activeTurn("s1")
        assertTrue(turn.active)
        assertEquals(1, turn.events.size)
        val send = api.sendStream("s1", "hello")
        assertEquals(listOf("hi"), send.replies)
        assertEquals("s1", send.session.id)
        assertTrue(send.artifactsChanged)
        val queue = api.listQueue("s1")
        assertEquals("later", queue.items.single().body)
        assertTrue(queue.canSteer)
        val item = api.enqueue("s1", "later", """[{"path":"a"}]""")
        assertEquals("q2", item.id)
        assertCall(fake, RpcMethods.ChatService.ENQUEUE, "s1", "later", """[{"path":"a"}]""")
        val steer = api.steerDirect("s1", "steer me")
        assertEquals("live_injected", steer.mode)
        assertCall(fake, RpcMethods.ChatService.STEER_DIRECT, "s1", "steer me", "[]")

        api.interrupt("s1")
        api.cancel("s1")
        api.removeQueued("s1", "q2")
        api.resumeQueue("s1")
        api.replyPermission("s1", "req-1", "allow")
        api.replyQuestion("s1", "form-1", """{"a":"b"}""")
        api.rejectQuestion("s1", "form-1")
        assertCall(fake, RpcMethods.ChatService.INTERRUPT, "s1")
        assertCall(fake, RpcMethods.ChatService.CANCEL, "s1")
        assertCall(fake, RpcMethods.ChatService.REMOVE_QUEUED, "s1", "q2")
        assertCall(fake, RpcMethods.ChatService.RESUME_QUEUE, "s1")
        assertCall(fake, RpcMethods.ChatService.REPLY_PERMISSION, "s1", "req-1", "allow", "")
        assertCall(fake, RpcMethods.ChatService.REPLY_QUESTION, "s1", "form-1", """{"a":"b"}""")
        assertCall(fake, RpcMethods.ChatService.REJECT_QUESTION, "s1", "form-1")
    }

    @Test
    fun forwardedPromptCallsEncodeBoardSessionAndOutcome(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.LIST_FORWARDED_PROMPTS) { args ->
            assertEquals("b1", args[0].jsonPrimitive.content)
            assertEquals("s1", args[1].jsonPrimitive.content)
            json(
                """[{"board_id":"b1","origin_session_id":"s1","source_kind":"chat_action",""" +
                    """"source_id":"turn-1","kind":"permission","request_id":"chat-action-1",""" +
                    """"permission":{"id":"chat-action-1","session_id":"s1","action":"git_pull",""" +
                    """"command":"git pull --ff-only","message":"git pull --ff-only"},""" +
                    """"created_at":"2026-12-17T10:00:00Z"}]""",
            )
        }
        fake.onNull(RpcMethods.ChatService.REPLY_FORWARDED_PERMISSION)
        val api = FabrikChatApi(fake)

        val prompts = api.listForwardedPrompts("b1", "s1")
        assertEquals("chat-action-1", prompts.single().requestId)
        assertEquals("git_pull", prompts.single().permission?.action)
        api.replyForwardedPermission("b1", "s1", "chat-action-1", "once")

        assertCall(fake, RpcMethods.ChatService.LIST_FORWARDED_PROMPTS, "b1", "s1")
        assertCall(
            fake,
            RpcMethods.ChatService.REPLY_FORWARDED_PERMISSION,
            "b1",
            "s1",
            "chat-action-1",
            "once",
        )
    }

    @Test
    fun steerDirectFallsBackToEnqueueAndSteerOnUnknownMethod(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.onUnknown(RpcMethods.ChatService.STEER_DIRECT)
        fake.on(RpcMethods.ChatService.ENQUEUE) { args ->
            FabrikJson.encodeToJsonElement(
                ChatQueueItem.serializer(),
                ChatQueueItem(
                    id = "q9",
                    sessionId = args[0].jsonPrimitive.content,
                    body = args[1].jsonPrimitive.content,
                    attachmentsJson = args[2].jsonPrimitive.content,
                ),
            )
        }
        fake.onNull(RpcMethods.ChatService.STEER)
        val outcome = FabrikChatApi(fake).steerDirect("s1", "steer me", """[{"path":"a"}]""")
        assertEquals("queued", outcome.mode)
        assertFalse(outcome.startNow)
        assertEquals(
            listOf(
                RpcMethods.ChatService.STEER_DIRECT,
                RpcMethods.ChatService.ENQUEUE,
                RpcMethods.ChatService.STEER,
            ),
            fake.calls.map { it.method },
        )
        assertEquals(
            listOf("s1", "steer me", """[{"path":"a"}]"""),
            fake.calls[1].args.map { it.jsonPrimitive.content },
        )
        assertEquals(
            listOf("s1", "q9"),
            fake.calls[2].args.map { it.jsonPrimitive.content },
        )
    }

    @Test
    fun ensureProjectBoardUsesDirectRpcWhenSupported(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.ENSURE_PROJECT_BOARD) { args ->
            assertEquals("/repo", args.single().jsonPrimitive.content)
            json("""{"id":"b1","project_id":"p1","title":"Main"}""")
        }
        val board = FabrikChatApi(fake).ensureProjectBoard("/repo")
        assertEquals("b1", board.id)
        assertEquals(listOf(RpcMethods.ChatService.ENSURE_PROJECT_BOARD), fake.calls.map { it.method })
    }

    @Test
    fun ensureProjectBoardFallsBackToCanvasRpcs(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.onUnknown(RpcMethods.ChatService.ENSURE_PROJECT_BOARD)
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json("""[{"id":"p1","title":"Repo","repo_path":"C:\\work\\repo"}]""")
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) { args ->
            assertEquals("p1", args.single().jsonPrimitive.content)
            json("[]")
        }
        fake.on(RpcMethods.CanvasService.CREATE_BOARD) { args ->
            json(
                """{"id":"b-new","project_id":"${args[0].jsonPrimitive.content}",""" +
                    """"title":"${args[1].jsonPrimitive.content}"}""",
            )
        }
        val board = FabrikChatApi(fake).ensureProjectBoard("C:/work/repo/")
        assertEquals("b-new", board.id)
        assertEquals("Main", board.title)
        assertEquals(
            listOf(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.LIST_BOARDS,
                RpcMethods.CanvasService.CREATE_BOARD,
            ),
            fake.calls.map { it.method },
        )
        assertEquals(listOf("p1", "Main"), fake.calls.last().args.map { it.jsonPrimitive.content })
    }

    @Test
    fun ensureProjectBoardFallbackReusesExistingBoard(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.onUnknown(RpcMethods.ChatService.ENSURE_PROJECT_BOARD)
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json("""[{"id":"p1","title":"Repo","repo_path":"/repo"}]""")
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) {
            json("""[{"id":"b1","project_id":"p1","title":"Existing"}]""")
        }
        val board = FabrikChatApi(fake).ensureProjectBoard("/repo")
        assertEquals("b1", board.id)
        assertEquals(
            listOf(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.LIST_BOARDS,
            ),
            fake.calls.map { it.method },
        )
    }

    @Test
    fun ensureProjectBoardPropagatesNonUnknownErrors(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.ENSURE_PROJECT_BOARD) {
            throw RpcException(RpcMethods.ChatService.ENSURE_PROJECT_BOARD, "permission_denied: capability chat")
        }
        assertFailsWith<RpcException> { FabrikChatApi(fake).ensureProjectBoard("/repo") }
        assertEquals(1, fake.calls.size)
    }

    @Test
    fun ensureProjectBoardLegacyCreatesMissingCanvasProject(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.onUnknown(RpcMethods.ChatService.ENSURE_PROJECT_BOARD)
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json("""[{"id":"p-main","title":"fabrik","repo_path":"C:\\Arbeit\\fabrik"}]""")
        }
        fake.on(RpcMethods.CanvasService.CREATE_PROJECT) { args ->
            assertEquals("cli", args[0].jsonPrimitive.content)
            assertEquals("C:\\Arbeit\\fabrik\\cli", args[1].jsonPrimitive.content)
            json("""{"id":"p-new","title":"cli","repo_path":"C:\\Arbeit\\fabrik\\cli"}""")
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) { args ->
            assertEquals("p-new", args.single().jsonPrimitive.content)
            json("[]")
        }
        fake.on(RpcMethods.CanvasService.CREATE_BOARD) { args ->
            json(
                """{"id":"b-new","project_id":"${args[0].jsonPrimitive.content}",""" +
                    """"title":"${args[1].jsonPrimitive.content}"}""",
            )
        }
        val board = FabrikChatApi(fake).ensureProjectBoard("C:\\Arbeit\\fabrik\\cli")
        assertEquals("b-new", board.id)
        assertEquals("Main", board.title)
        assertEquals(
            listOf(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.CREATE_PROJECT,
                RpcMethods.CanvasService.LIST_BOARDS,
                RpcMethods.CanvasService.CREATE_BOARD,
            ),
            fake.calls.map { it.method },
        )
    }

    @Test
    fun listProjectSessionsUsesDirectRpcWhenSupported(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.LIST_PROJECT_SESSIONS) { args ->
            assertEquals("/repo", args.single().jsonPrimitive.content)
            jsonArray(ACPSession(id = "s1", title = "Direct"))
        }
        val sessions = FabrikChatApi(fake).listProjectSessions("/repo")
        assertEquals("Direct", sessions.single().title)
        assertEquals(listOf(RpcMethods.ChatService.LIST_PROJECT_SESSIONS), fake.calls.map { it.method })
    }

    @Test
    fun listProjectSessionsFallsBackListsFiltersArchivedAndSorts(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.onUnknown(RpcMethods.ChatService.LIST_PROJECT_SESSIONS)
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json(
                """[{"id":"p1","title":"Repo","repo_path":"/repo"},""" +
                    """{"id":"p2","title":"Other","repo_path":"/other"}]""",
            )
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) { args ->
            assertEquals("p1", args.single().jsonPrimitive.content)
            json(
                """[{"id":"b1","project_id":"p1","title":"Main"},""" +
                    """{"id":"b2","project_id":"p1","title":"Second"}]""",
            )
        }
        fake.on(RpcMethods.ChatService.LIST_SESSIONS) { args ->
            when (args.single().jsonPrimitive.content) {
                "b1" -> jsonArray(
                    ACPSession(
                        id = "s-old",
                        title = "Old",
                        createdAt = "2026-01-01T00:00:00Z",
                    ),
                    ACPSession(
                        id = "s-new",
                        title = "New",
                        createdAt = "2026-01-01T00:00:00Z",
                        lastTurnAt = "2026-01-03T00:00:00Z",
                    ),
                    ACPSession(
                        id = "s-archived",
                        title = "Archived",
                        archivedAt = "2026-01-02T00:00:00Z",
                        lastTurnAt = "2026-01-05T00:00:00Z",
                    ),
                )
                else -> jsonArray(
                    ACPSession(
                        id = "s-mid",
                        title = "Mid",
                        createdAt = "2026-01-01T00:00:00Z",
                        lastMessageAt = "2026-01-02T00:00:00Z",
                    ),
                )
            }
        }
        val sessions = FabrikChatApi(fake).listProjectSessions("/repo")
        assertEquals(listOf("s-new", "s-mid", "s-old"), sessions.map { it.id })
        assertEquals(
            listOf(
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.LIST_BOARDS,
                RpcMethods.ChatService.LIST_SESSIONS,
                RpcMethods.ChatService.LIST_SESSIONS,
            ),
            fake.calls.map { it.method },
        )
        assertEquals(
            listOf("b1", "b2"),
            fake.calls.filter { it.method == RpcMethods.ChatService.LIST_SESSIONS }
                .map { it.args.single().jsonPrimitive.content },
        )
    }

    @Test
    fun legacyFallbacksTriggerOnExactRemoteserverUnknownMethodError(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.ENSURE_PROJECT_BOARD) {
            throw RpcException(RpcMethods.ChatService.ENSURE_PROJECT_BOARD, "unknown method")
        }
        fake.on(RpcMethods.ChatService.LIST_PROJECT_SESSIONS) {
            throw RpcException(RpcMethods.ChatService.LIST_PROJECT_SESSIONS, "unknown method")
        }
        fake.on(RpcMethods.CanvasService.LIST_PROJECTS) {
            json("""[{"id":"p1","title":"Repo","repo_path":"/repo"}]""")
        }
        fake.on(RpcMethods.CanvasService.LIST_BOARDS) {
            json("""[{"id":"b1","project_id":"p1","title":"Main"}]""")
        }
        fake.on(RpcMethods.ChatService.LIST_SESSIONS) {
            jsonArray(ACPSession(id = "s1", boardId = "b1", title = "Legacy"))
        }
        val api = FabrikChatApi(fake)

        val board = api.ensureProjectBoard("/repo")
        assertEquals("b1", board.id)
        val sessions = api.listProjectSessions("/repo")
        assertEquals("Legacy", sessions.single().title)

        assertEquals(
            listOf(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.LIST_BOARDS,
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
                RpcMethods.CanvasService.LIST_PROJECTS,
                RpcMethods.CanvasService.LIST_BOARDS,
                RpcMethods.ChatService.LIST_SESSIONS,
            ),
            fake.calls.map { it.method },
        )
    }

    @Test
    fun legacyFallbacksPropagatePermissionDeniedErrors(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.ENSURE_PROJECT_BOARD) {
            throw RpcException(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                "permission_denied: capability chat",
            )
        }
        fake.on(RpcMethods.ChatService.LIST_PROJECT_SESSIONS) {
            throw RpcException(
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
                "permission_denied: project not permitted",
            )
        }
        val api = FabrikChatApi(fake)

        val boardFailure = assertFailsWith<RpcException> { api.ensureProjectBoard("/repo") }
        assertTrue(boardFailure.message.contains("permission_denied"))
        val sessionsFailure = assertFailsWith<RpcException> { api.listProjectSessions("/repo") }
        assertTrue(sessionsFailure.message.contains("permission_denied"))
        assertEquals(
            listOf(
                RpcMethods.ChatService.ENSURE_PROJECT_BOARD,
                RpcMethods.ChatService.LIST_PROJECT_SESSIONS,
            ),
            fake.calls.map { it.method },
        )
    }

    @Test
    fun unknownMethodPredicateMatchesOnlyUnknownMethodServerErrors() {
        assertTrue(RpcException("ChatService.X", "unknown method").isUnknownMethod)
        assertTrue(RpcException("ChatService.X", "remoteserver: unknown method").isUnknownMethod)
        assertTrue(RpcException("\$server.X", "permission_denied: unknown method").isUnknownMethod)
        assertFalse(RpcException("ChatService.X", "permission_denied: capability chat").isUnknownMethod)
        assertFalse(RpcException("ChatService.X", "permission_denied: project not permitted").isUnknownMethod)
        assertFalse(RpcException("ChatService.X", "permission_denied: project <none>").isUnknownMethod)
    }

    @Test
    fun renderingsAndArtifactsRpcsEncodeArgsAndDecode() = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ChatService.READ_HTML_RENDER) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("hr_0123456789ab", args[1].jsonPrimitive.content)
            json(
                """{"id":"hr_0123456789ab","session_id":"s1","turn_id":"t1","title":"Trend",""" +
                    """"html":"<p>42</p>","created_at":"2026-01-01T00:00:00Z","height":320}""",
            )
        }
        fake.on(RpcMethods.ChatService.LIST_ARTIFACTS) { args ->
            assertEquals("s1", args.single().jsonPrimitive.content)
            json(
                """[{"id":"cca-1","session_id":"s1","message_id":"m1","kind":"doc","title":"Plan",""" +
                    """"summary":"A plan","path":"docs/plan.md","abs_path":"/repo/docs/plan.md",""" +
                    """"scope":"repo","mime_type":"text/markdown","revision":2,""" +
                    """"request_feedback":true,"created_at":"2026-01-01T00:00:00Z",""" +
                    """"updated_at":"2026-01-02T00:00:00Z"}]""",
            )
        }
        fake.on(RpcMethods.ChatService.READ_ARTIFACT) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("cca-1", args[1].jsonPrimitive.content)
            json(
                """{"mime_type":"text/markdown","abs_path":"/repo/docs/plan.md",""" +
                    """"content":"# Plan","path":"docs/plan.md","preview_kind":"markdown",""" +
                    """"language":"markdown","size_bytes":6,"line_count":1,"exists":true}""",
            )
        }
        fake.on(RpcMethods.ChatService.READ_ARTIFACT_BINARY) { args ->
            assertEquals("s1", args[0].jsonPrimitive.content)
            assertEquals("cca-2", args[1].jsonPrimitive.content)
            json(
                """{"path":"img.png","abs_path":"/repo/img.png","mime_type":"image/png",""" +
                    """"preview_kind":"image","data_base64":"AQID","size_bytes":3,"exists":true}""",
            )
        }
        val api = FabrikChatApi(fake)

        val render = api.readHtmlRender("s1", "hr_0123456789ab")
        assertEquals("hr_0123456789ab", render.id)
        assertEquals("t1", render.turnId)
        assertEquals("<p>42</p>", render.html)
        assertEquals(320, render.height)

        val artifact = api.listArtifacts("s1").single()
        assertEquals("cca-1", artifact.id)
        assertEquals("m1", artifact.messageId)
        assertEquals("/repo/docs/plan.md", artifact.absPath)
        assertEquals(2, artifact.revision)
        assertTrue(artifact.requestFeedback)

        val file = api.readArtifact("s1", "cca-1")
        assertEquals("# Plan", file.content)
        assertEquals("docs/plan.md", file.path)
        assertEquals("markdown", file.previewKind)
        assertEquals(1, file.lineCount)
        assertTrue(file.exists)

        val binary = api.readArtifactBinary("s1", "cca-2")
        assertEquals("AQID", binary.dataBase64)
        assertEquals("image", binary.previewKind)
        assertEquals(3L, binary.sizeBytes)
        assertFalse(binary.tooLarge)
    }

    @Test
    fun serverInfoPermissionsAndRevokeSelf(): Unit = runBlocking {
        val fake = FakeRemoteSession()
        fake.on(RpcMethods.ServerInfoService.INFO) {
            json(
                """{"hostname":"studio","os":"linux","arch":"amd64","app_version":"2.4.0",""" +
                    """"roots":["/home/user/fabrik"],"terminal":true,"sandbox":false}""",
            )
        }
        fake.on(RpcMethods.SERVER_PERMISSIONS) {
            json("""{"preset":"work","all_projects":false,"projects":["/repo"],"caps":["view","chat"]}""")
        }
        var revokeFailures = 0
        fake.on(RpcMethods.SERVER_REVOKE_SELF) {
            revokeFailures += 1
            when (revokeFailures) {
                1 -> null
                2 -> throw RpcException(RpcMethods.SERVER_REVOKE_SELF, "connection lost")
                else -> throw RpcException(RpcMethods.SERVER_REVOKE_SELF, "permission_denied")
            }
        }
        val api = FabrikChatApi(fake)

        val info = api.serverInfo()
        assertEquals("studio", info.hostname)
        assertEquals("2.4.0", info.appVersion)
        assertEquals(listOf("/home/user/fabrik"), info.roots)
        val permissions = api.permissions()
        assertEquals("work", permissions.preset)
        assertTrue(permissions.has("chat"))
        assertTrue(fake.calls.last().args.isEmpty())

        api.revokeSelf()
        api.revokeSelf()
        assertFailsWith<RpcException> { api.revokeSelf() }
    }

    private fun assertCall(fake: FakeRemoteSession, method: String, vararg expectedArgs: String) {
        val call = fake.calls.lastOrNull { it.method == method }
        assertNotNull(call, "expected a call to $method")
        assertEquals(expectedArgs.toList(), call.args.map { it.jsonPrimitive.content })
    }

    private fun json(text: String): JsonElement = FabrikJson.parseToJsonElement(text)

    private fun jsonArray(vararg sessions: ACPSession): JsonElement =
        JsonArray(sessions.map { FabrikJson.encodeToJsonElement(ACPSession.serializer(), it) })

    private fun jsonObject(session: ACPSession): JsonElement =
        FabrikJson.encodeToJsonElement(ACPSession.serializer(), session)

    private fun sessionWithTitle(id: String, title: String): ACPSession = ACPSession(id = id, title = title)

    private class FakeRemoteSession : FabrikRemoteSession {
        val calls = mutableListOf<RecordedCall>()
        private val handlers = mutableMapOf<String, (JsonArray) -> JsonElement?>()

        override val connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
        override val events = MutableSharedFlow<FabrikEvent>()
        override val resyncSignals = MutableSharedFlow<ResyncReason>()

        fun on(method: String, handler: (JsonArray) -> JsonElement?) {
            handlers[method] = handler
        }

        fun onNull(vararg methods: String) {
            for (method in methods) on(method) { null }
        }

        fun onUnknown(method: String) {
            on(method) { throw RpcException(method, "unknown method") }
        }

        override fun connect() {
            // No-op for the fake.
        }

        override fun disconnect() {
            // No-op for the fake.
        }

        override fun reconnectNow() {
            // No-op for the fake.
        }

        override suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T {
            val element = callJson(method, args)
            return FabrikJson.decodeFromJsonElement(deserializer, element ?: JsonNull)
        }

        override suspend fun callJson(method: String, args: JsonArray): JsonElement? {
            calls += RecordedCall(method, args)
            val handler = handlers[method] ?: throw RpcException(method, "unknown method")
            return handler(args)
        }
    }

    private data class RecordedCall(val method: String, val args: JsonArray)
}
