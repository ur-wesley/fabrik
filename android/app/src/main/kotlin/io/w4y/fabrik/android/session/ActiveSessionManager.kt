package io.w4y.fabrik.android.session

import io.w4y.fabrik.android.mock.MockFabrikRemoteSession
import io.w4y.fabrik.core.chat.controller.ChatController
import io.w4y.fabrik.core.chat.model.ChatWorkspaceState
import io.w4y.fabrik.core.network.ws.ConnectionState
import io.w4y.fabrik.core.network.ws.FabrikConnectionConfig
import io.w4y.fabrik.core.network.ws.FabrikRemoteSession
import io.w4y.fabrik.core.network.ws.OkHttpFabrikRemoteSession
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.feature.chat.bridge.RemoteChatGateway
import io.w4y.fabrik.feature.environments.store.EnvironmentRepository
import io.w4y.fabrik.feature.environments.store.SavedEnvironment
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** Creates a transport session for one paired environment config. */
fun interface RemoteSessionFactory {
    fun create(config: FabrikConnectionConfig): FabrikRemoteSession
}

/**
 * Owns the single active remote session and its [ChatController] for the whole process.
 *
 * The manager lives in the Application container, so rotations and screen changes never drop
 * the WebSocket. Switching environments or entering the demo closes the previous controller and
 * disconnects its session first; removing the active environment clears state immediately.
 */
class ActiveSessionManager(
    private val repository: EnvironmentRepository,
    private val sessionFactory: RemoteSessionFactory,
    private val scope: CoroutineScope,
    private val appVersion: String = DEFAULT_APP_VERSION,
    private val demoSessionFactory: () -> FabrikRemoteSession = { MockFabrikRemoteSession() },
) {
    private val _connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)

    /** Transport state of the active session, or Disconnected when idle. */
    val connectionState: StateFlow<ConnectionState> = _connectionState.asStateFlow()

    private val _workspaceState = MutableStateFlow(ChatWorkspaceState())

    /** Chat workspace state of the active controller, or an empty workspace when idle. */
    val workspaceState: StateFlow<ChatWorkspaceState> = _workspaceState.asStateFlow()

    private val _isDemoMode = MutableStateFlow(false)

    /** True while the built-in offline demo environment is active. */
    val isDemoMode: StateFlow<Boolean> = _isDemoMode.asStateFlow()

    private val _activeEnvironmentId = MutableStateFlow<String?>(null)

    /** Id of the connected environment, `"demo"` in demo mode, or null when idle. */
    val activeEnvironmentId: StateFlow<String?> = _activeEnvironmentId.asStateFlow()

    private val _isAppForeground = MutableStateFlow(false)

    /** True while any Fabrik activity is started and visible to the user. */
    val isAppForeground: StateFlow<Boolean> = _isAppForeground.asStateFlow()

    private val _events = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = EVENT_BUFFER)

    /** Broadcast events from the currently active session, for observers such as notifications. */
    val events: SharedFlow<FabrikEvent> = _events.asSharedFlow()

    /** The current transport session, if any. */
    var activeSession: FabrikRemoteSession? = null
        private set

    /** The current chat controller, if any. */
    var activeController: ChatController? = null
        private set

    private var sessionCollectorJob: Job? = null
    private var workspaceCollectorJob: Job? = null
    private var eventRelayJob: Job? = null
    private var pendingSessionSelection: String? = null

    /**
     * Connects to a saved environment over pinned TLS, replacing any active session.
     *
     * Re-selecting the already-active environment is a no-op that keeps the live WebSocket and
     * selected thread intact. Returns false when the stored token is missing.
     */
    fun connectToEnvironment(env: SavedEnvironment): Boolean {
        if (_activeEnvironmentId.value == env.id && activeSession != null && !_isDemoMode.value) {
            return true
        }
        val config = repository.loadConnectionConfig(env.id, appVersion)
        if (config == null) {
            teardown()
            return false
        }
        repository.select(env.id)
        val session = sessionFactory.create(config)
        activate(session = session, envId = env.id, envName = env.name, demo = false)
        return true
    }

    /** Switches to the built-in in-memory demo environment. Fully offline. */
    fun connectToDemo() {
        activate(
            session = demoSessionFactory(),
            envId = DEMO_ENV_ID,
            envName = DEMO_ENV_NAME,
            demo = true,
        )
    }

    /**
     * Called when the app enters the foreground. Marks the app visible, reconnects an active real
     * session that is disconnected or waiting in backoff, and never touches host work or drafts.
     */
    fun onAppForeground() {
        _isAppForeground.value = true
        val session = activeSession ?: return
        if (_isDemoMode.value) return
        val state = session.connectionState.value
        if (state == ConnectionState.Disconnected || state is ConnectionState.Reconnecting) {
            session.reconnectNow()
        }
    }

    /** Called when no Fabrik activity is visible, so background notifications may fire. */
    fun onAppBackgrounded() {
        _isAppForeground.value = false
    }

    /**
     * Selects [sessionId] in the active controller, e.g. when opened from a notification.
     * While a cold-start connection is still handshaking, the selection waits for Connected so
     * the thread snapshot loads against a live socket.
     */
    fun selectSession(sessionId: String) {
        val controller = activeController ?: return
        if (_connectionState.value is ConnectionState.Connected) {
            pendingSessionSelection = null
            controller.selectSession(sessionId)
        } else {
            pendingSessionSelection = sessionId
        }
    }

    /** Disconnects and clears state when the active environment is removed. */
    fun onEnvironmentRemoved(envId: String) {
        if (activeSession == null) return
        if (_activeEnvironmentId.value == envId) teardown()
    }

    /** Asks the active session to retry immediately (used by the chat reconnect banner). */
    fun reconnectNow() {
        activeSession?.reconnectNow()
    }

    /** Disconnects the active session and clears all exposed state. */
    fun disconnectAll() {
        teardown()
    }

    /** Releases the active session and collector jobs. */
    fun close() {
        teardown()
    }

    private fun activate(
        session: FabrikRemoteSession,
        envId: String,
        envName: String,
        demo: Boolean,
    ) {
        teardown()
        activeSession = session
        _activeEnvironmentId.value = envId
        _isDemoMode.value = demo
        _connectionState.value = session.connectionState.value
        val gateway = RemoteChatGateway(session)
        val controller = ChatController(gateway, scope)
        activeController = controller
        controller.bindEnvironment(envId, envName)
        relaySessionEvents(session)
        session.connect()
        _connectionState.value = session.connectionState.value
        _workspaceState.value = controller.state.value
        collectSession(session, controller)
        collectWorkspace(controller)
    }

    private fun relaySessionEvents(session: FabrikRemoteSession) {
        eventRelayJob = scope.launch {
            session.events.collect { event ->
                if (activeSession === session) _events.emit(event)
            }
        }
    }

    private fun collectSession(session: FabrikRemoteSession, controller: ChatController) {
        sessionCollectorJob = scope.launch {
            var previous: ConnectionState? = null
            session.connectionState.collect { state ->
                if (activeSession !== session) return@collect
                _connectionState.value = state
                if (state is ConnectionState.Connected && previous !is ConnectionState.Connected) {
                    controller.dismissError(null)
                    pendingSessionSelection?.let { sessionId ->
                        pendingSessionSelection = null
                        controller.selectSession(sessionId)
                    }
                }
                previous = state
            }
        }
    }

    private fun collectWorkspace(controller: ChatController) {
        workspaceCollectorJob = scope.launch {
            controller.state.collect { state ->
                if (activeController === controller) _workspaceState.value = state
            }
        }
    }

    private fun teardown() {
        pendingSessionSelection = null
        eventRelayJob?.cancel()
        eventRelayJob = null
        workspaceCollectorJob?.cancel()
        workspaceCollectorJob = null
        sessionCollectorJob?.cancel()
        sessionCollectorJob = null
        activeController?.close()
        activeController = null
        activeSession?.close()
        activeSession = null
        _activeEnvironmentId.value = null
        _isDemoMode.value = false
        _connectionState.value = ConnectionState.Disconnected
        _workspaceState.value = ChatWorkspaceState()
    }

    private companion object {
        const val DEMO_ENV_ID = "demo"
        const val DEMO_ENV_NAME = "Demo Environment"
        const val DEFAULT_APP_VERSION = "1.0.0"
        const val EVENT_BUFFER = 64
    }
}

/** Production factory using [OkHttpFabrikRemoteSession] over leaf-pinned TLS. */
fun defaultRemoteSessionFactory(): RemoteSessionFactory =
    RemoteSessionFactory { config -> OkHttpFabrikRemoteSession(config) }
