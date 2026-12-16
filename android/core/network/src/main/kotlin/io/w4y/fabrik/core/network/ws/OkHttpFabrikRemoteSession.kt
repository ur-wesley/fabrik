package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.network.tls.FabrikOkHttpFactory
import io.w4y.fabrik.core.network.tls.LeafPinningTls
import io.w4y.fabrik.core.protocol.ByeFrame
import io.w4y.fabrik.core.protocol.ByeReasons
import io.w4y.fabrik.core.protocol.CallFrame
import io.w4y.fabrik.core.protocol.CancelFrame
import io.w4y.fabrik.core.protocol.EventFrame
import io.w4y.fabrik.core.protocol.FabrikEvent
import io.w4y.fabrik.core.protocol.FabrikEventParser
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HelloFrame
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProtocolConstants
import io.w4y.fabrik.core.protocol.ResyncFrame
import io.w4y.fabrik.core.protocol.ResultFrame
import io.w4y.fabrik.core.protocol.RpcMethods
import io.w4y.fabrik.core.protocol.WireFrame
import io.w4y.fabrik.core.protocol.WireFrameCodec
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.io.IOException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlin.random.Random

/**
 * Protocol v1 WebSocket session over leaf-pinned TLS 1.3.
 *
 * One background loop dials [config]`/v1/ws` with `Authorization: Bearer <token>`, sends the
 * mobile hello (carrying `since_seq`), validates the server hello, calls `$server.Permissions`,
 * then multiplexes calls and events. Transient failures and `bye shutdown` reconnect with bounded
 * exponential backoff + jitter (1 s..30 s); a `bye version-mismatch` that names a supported
 * protocol-v1 Fabrik server version triggers one immediate hello retry with that version; `bye
 * revoked`, a second `bye version-mismatch`, HTTP 401 and a certificate pin mismatch stop
 * reconnecting permanently.
 */
class OkHttpFabrikRemoteSession(
    private val config: FabrikConnectionConfig,
    client: OkHttpClient? = null,
    scope: CoroutineScope? = null,
    maxInFlight: Int = DEFAULT_MAX_IN_FLIGHT,
    private val reconnectMinMs: Long = DEFAULT_RECONNECT_MIN_MS,
    private val reconnectMaxMs: Long = DEFAULT_RECONNECT_MAX_MS,
    private val random: Random = Random.Default,
    private val clientFactory: (FabrikConnectionConfig) -> OkHttpClient = { cfg ->
        FabrikOkHttpFactory.pinned(cfg.fingerprint, FabrikOkHttpFactory.Timeouts.WEB_SOCKET)
    },
) : FabrikRemoteSession {
    init {
        require(config.wssUrl.startsWith("wss://", ignoreCase = true)) {
            "wssUrl must start with wss://"
        }
        require(maxInFlight > 0) { "maxInFlight must be positive" }
        require(reconnectMinMs > 0 && reconnectMaxMs >= reconnectMinMs) {
            "reconnect bounds must satisfy 0 < min <= max"
        }
    }

    private val ownsClient: Boolean = client == null
    private val client: OkHttpClient = client ?: clientFactory(config)
    private val ownsScope: Boolean = scope == null
    private val scope: CoroutineScope = scope ?: CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val wsEndpoint: String = config.wssUrl.trimEnd('/') + "/v1/ws"
    private val callSlots = Semaphore(maxInFlight)
    private val pendingCalls = ConcurrentHashMap<String, PendingCall>()
    private val callIds = AtomicLong(0)
    private val lastSeq = AtomicLong(0)
    private val retryAttempt = AtomicInteger(0)
    private val reconnectSignal = Channel<Unit>(Channel.CONFLATED)

    @Volatile
    private var loopJob: Job? = null

    @Volatile
    private var currentConnection: WsConnection? = null

    @Volatile
    private var everConnected: Boolean = false

    @Volatile
    private var lastBootId: String = ""

    @Volatile
    private var negotiatedAppVersion: String = config.appVersion

    @Volatile
    private var versionFallbackUsed: Boolean = false

    private val _connectionState = MutableStateFlow<ConnectionState>(ConnectionState.Disconnected)
    override val connectionState: StateFlow<ConnectionState> = _connectionState

    private val _events = MutableSharedFlow<FabrikEvent>(extraBufferCapacity = EVENT_BUFFER_CAPACITY)
    override val events: SharedFlow<FabrikEvent> = _events

    private val _resyncSignals = MutableSharedFlow<ResyncReason>(
        extraBufferCapacity = RESYNC_BUFFER_CAPACITY,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    override val resyncSignals: SharedFlow<ResyncReason> = _resyncSignals

    override fun connect() {
        if (loopJob?.isActive == true) return
        negotiatedAppVersion = config.appVersion
        versionFallbackUsed = false
        reconnectSignal.tryReceive()
        _connectionState.value = ConnectionState.Connecting
        loopJob = scope.launch { runConnectionLoop() }
    }

    override fun disconnect() {
        val job = loopJob
        loopJob = null
        job?.cancel()
        val connection = currentConnection
        currentConnection = null
        cancelConnection(connection)
        failAllPending("disconnected")
        _connectionState.value = ConnectionState.Disconnected
    }

    /**
     * Cancels [connection] off the caller's thread: WebSocket cancellation closes the underlying
     * TLS socket, which writes close_notify and must not run on the Android main thread.
     */
    private fun cancelConnection(connection: WsConnection?) {
        if (connection == null) return
        val executor = client.dispatcher.executorService
        runCatching { executor.execute { connection.cancel() } }
    }

    /**
     * Disconnects and releases every resource this session owns: its coroutine scope, the OkHttp
     * connection pool and the dispatcher executor. A caller-supplied client or scope is left alone.
     */
    override fun close() {
        disconnect()
        reconnectSignal.close()
        if (ownsScope) scope.cancel()
        if (ownsClient) {
            // Closing pooled TLS sockets writes close_notify, which is network I/O and throws
            // NetworkOnMainThreadException when the UI tears a session down. Run it off-thread.
            val executor = client.dispatcher.executorService
            runCatching {
                executor.execute {
                    client.connectionPool.evictAll()
                    executor.shutdown()
                }
            }
        }
    }

    /** Test seam: true once [close] has released the resources owned by this session. */
    internal fun ownedResourcesReleased(): Boolean =
        (!ownsClient || (
            client.dispatcher.executorService.isShutdown &&
                client.connectionPool.connectionCount() == 0
            )) &&
            (!ownsScope || !scope.isActive)

    override fun reconnectNow() {
        if (loopJob?.isActive != true) {
            connect()
            return
        }
        retryAttempt.set(0)
        reconnectSignal.trySend(Unit)
        val connection = currentConnection
        currentConnection = null
        cancelConnection(connection)
        failAllPending("reconnecting")
    }

    override suspend fun callJson(method: String, args: JsonArray): JsonElement? {
        val value = invokeRaw(method, args)
        return if (value == null || value is JsonNull) null else value
    }

    override suspend fun <T> call(method: String, args: JsonArray, deserializer: KSerializer<T>): T {
        val value = invokeRaw(method, args) ?: JsonNull
        return try {
            FabrikJson.decodeFromJsonElement(deserializer, value)
        } catch (e: SerializationException) {
            throw RpcException(method, "could not decode result: ${e.message}", e)
        } catch (e: IllegalArgumentException) {
            throw RpcException(method, "could not decode result: ${e.message}", e)
        }
    }

    private suspend fun invokeRaw(method: String, args: JsonArray): JsonElement? {
        callSlots.acquire()
        try {
            val connection = currentConnection ?: failCall(method, "not connected")
            val id = "c-${callIds.incrementAndGet()}"
            val deferred = CompletableDeferred<ResultFrame>()
            pendingCalls[id] = PendingCall(method, deferred)
            if (currentConnection !== connection) {
                pendingCalls.remove(id)
                failCall(method, "connection lost")
            }
            if (!connection.send(CallFrame(id = id, method = method, args = args))) {
                pendingCalls.remove(id)
                failCall(method, "connection closed")
            }
            val frame = try {
                deferred.await()
            } catch (e: CancellationException) {
                pendingCalls.remove(id)
                connection.send(CancelFrame(id = id))
                throw e
            } finally {
                pendingCalls.remove(id)
            }
            if (!frame.ok) failCall(method, frame.error ?: "RPC failed")
            return frame.value
        } finally {
            callSlots.release()
        }
    }

    private fun failCall(method: String, message: String): Nothing =
        throw RpcException(method, message)

    private suspend fun runConnectionLoop() {
        retryAttempt.set(0)
        while (currentCoroutineContext().isActive) {
            _connectionState.value = ConnectionState.Connecting
            val result = attemptSession()
            when (result) {
                is SessionResult.Terminal -> {
                    _connectionState.value = result.state
                    return
                }
                is SessionResult.RetryImmediately -> {
                    continue
                }
                is SessionResult.Retryable -> {
                    if (result.uptimeMs >= STABLE_AFTER_MS) retryAttempt.set(0)
                    val attempt = retryAttempt.incrementAndGet()
                    val waitMs = backoffDelayMs(attempt)
                    _connectionState.value = ConnectionState.Reconnecting(attempt, waitMs, result.message)
                    waitForWakeup(waitMs)
                }
            }
        }
    }

    @Suppress("TooGenericExceptionCaught", "SwallowedException")
    private suspend fun attemptSession(): SessionResult = try {
        runSessionOnce()
    } catch (e: CancellationException) {
        throw e
    } catch (e: TerminalConnectionException) {
        SessionResult.Terminal(e.state)
    } catch (e: ImmediateRetryException) {
        SessionResult.RetryImmediately
    } catch (e: IOException) {
        SessionResult.Retryable(e.message ?: "connection failed", 0L)
    } catch (e: Exception) {
        SessionResult.Retryable(e.message ?: "unexpected connection error: ${e.javaClass.simpleName}", 0L)
    }

    private suspend fun runSessionOnce(): SessionResult {
        val prepared = prepareSession()
        val connection = prepared.connection
        currentConnection = connection
        val connectedAtNanos = System.nanoTime()
        return coroutineScope {
            try {
                _connectionState.value = ConnectionState.Connected(
                    serverId = prepared.hello.serverId,
                    bootId = prepared.hello.bootId,
                    permissions = prepared.permissions,
                )
                everConnected = true
                prepared.signals.forEach { _resyncSignals.emit(it) }
                val ended = CompletableDeferred<SessionEnd>()
                launch { readLoop(connection, prepared.bufferedFrames, prepared.suppressResync, ended) }
                when (val end = ended.await()) {
                    is SessionEnd.Terminal -> SessionResult.Terminal(end.state)
                    is SessionEnd.Retryable -> SessionResult.Retryable(end.message, elapsedMs(connectedAtNanos))
                    is SessionEnd.RetryImmediately -> SessionResult.RetryImmediately
                }
            } finally {
                currentConnection = null
                connection.cancel()
                failAllPending("connection lost")
            }
        }
    }

    private suspend fun prepareSession(): PreparedSession {
        val connection = openSocket()
        try {
            val hello = exchangeHello(connection)
            val permissionsReply = fetchPermissions(connection)
            val plan = planResync(hello)
            return PreparedSession(
                connection = connection,
                hello = hello,
                permissions = permissionsReply.permissions,
                bufferedFrames = permissionsReply.bufferedFrames,
                suppressResync = plan.suppressFirstResync,
                signals = plan.signals,
            )
        } catch (e: CancellationException) {
            connection.cancel()
            throw e
        } catch (e: IOException) {
            connection.cancel()
            throw e
        }
    }

    private fun planResync(hello: HelloFrame): ResyncPlan {
        val signals = mutableListOf<ResyncReason>()
        var suppressFirstResync = false
        val previousBootId = lastBootId
        val bootChanged = previousBootId.isNotEmpty() &&
            hello.bootId.isNotEmpty() &&
            hello.bootId != previousBootId
        when {
            bootChanged -> {
                lastSeq.set(0)
                signals += ResyncReason.BOOT_ID_CHANGED
                suppressFirstResync = true
            }
            !everConnected -> signals += ResyncReason.INITIAL_CONNECT
            lastSeq.get() == 0L -> signals += ResyncReason.RECONNECTED_NO_SEQ
        }
        if (hello.bootId.isNotEmpty()) lastBootId = hello.bootId
        return ResyncPlan(signals, suppressFirstResync)
    }

    private suspend fun openSocket(): WsConnection {
        val incoming = Channel<SocketEvent>(Channel.UNLIMITED)
        val opened = AtomicReference<WebSocket?>(null)
        val webSocket = suspendCancellableCoroutine<WebSocket> { cont ->
            val request = Request.Builder()
                .url(wsEndpoint)
                .header("Authorization", "Bearer ${config.token}")
                .build()
            val listener = object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    opened.set(webSocket)
                    if (cont.isActive) {
                        cont.resume(webSocket)
                    } else {
                        webSocket.cancel()
                    }
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    val frame = try {
                        WireFrameCodec.decode(text)
                    } catch (_: IllegalArgumentException) {
                        return
                    }
                    incoming.trySend(SocketEvent.Frame(frame))
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    webSocket.close(code, reason)
                    incoming.trySend(SocketEvent.Closed(code, reason))
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    incoming.trySend(SocketEvent.Closed(code, reason))
                    incoming.close()
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    if (!cont.isActive) {
                        incoming.trySend(SocketEvent.Failure(t))
                        incoming.close()
                        return
                    }
                    cont.resumeWithException(classifyDialFailure(t, response))
                }
            }
            val call = client.newWebSocket(request, listener)
            cont.invokeOnCancellation {
                call.cancel()
                opened.get()?.cancel()
            }
        }
        return WsConnection(webSocket, incoming)
    }

    private suspend fun exchangeHello(connection: WsConnection): HelloFrame {
        val hello = HelloFrame(
            protocol = ProtocolConstants.PROTOCOL_VERSION,
            appVersion = negotiatedAppVersion,
            clientKind = ProtocolConstants.CLIENT_KIND_MOBILE,
            sinceSeq = lastSeq.get(),
        )
        if (!connection.send(hello)) throw IOException("failed to send hello")
        val event = withTimeoutOrNull(HELLO_TIMEOUT_MS) { connection.receive() }
            ?: throw IOException("timed out waiting for server hello")
        return framesHello(event)
    }

    private fun framesHello(event: SocketEvent): HelloFrame = when (event) {
        is SocketEvent.Frame -> decodeServerHello(event.frame)
        is SocketEvent.Closed -> throw IOException("connection closed before server hello")
        is SocketEvent.Failure -> throw classifyFailure(event.error)
    }

    private fun decodeServerHello(frame: WireFrame): HelloFrame = when (frame) {
        is HelloFrame -> validateServerHello(frame)
        is ByeFrame -> throw byeToException(frame)
        else -> throw IOException("server sent an unexpected frame before hello")
    }

    private fun validateServerHello(frame: HelloFrame): HelloFrame {
        if (frame.protocol != ProtocolConstants.PROTOCOL_VERSION) {
            throw TerminalConnectionException(
                ConnectionState.VersionMismatch(frame.appVersion),
                "server speaks protocol ${frame.protocol}",
            )
        }
        return frame
    }

    private suspend fun fetchPermissions(connection: WsConnection): PermissionsReply {
        val id = "setup-${callIds.incrementAndGet()}"
        val call = CallFrame(
            id = id,
            method = RpcMethods.SERVER_PERMISSIONS,
            args = JsonArray(emptyList()),
        )
        if (!connection.send(call)) throw IOException("failed to request permissions")
        val reply = withTimeoutOrNull(PERMISSIONS_TIMEOUT_MS) { awaitPermissionsReply(connection, id) }
            ?: throw IOException("timed out waiting for permissions")
        return decodePermissionsReply(reply)
    }

    private fun decodePermissionsReply(reply: PermissionsResult): PermissionsReply {
        if (!reply.frame.ok) {
            throw TerminalConnectionException(
                ConnectionState.Failed(reply.frame.error ?: "permissions request denied"),
                "permissions request failed",
            )
        }
        return PermissionsReply(decodePermissions(reply.frame), reply.bufferedFrames)
    }

    private suspend fun awaitPermissionsReply(connection: WsConnection, id: String): PermissionsResult {
        val buffered = mutableListOf<WireFrame>()
        while (true) {
            val event = connection.receive() ?: throw IOException("connection closed before permissions reply")
            val result = handshakeResult(event, id, buffered)
            if (result != null) return result
        }
    }

    private fun handshakeResult(
        event: SocketEvent,
        id: String,
        buffered: MutableList<WireFrame>,
    ): PermissionsResult? = when (event) {
        is SocketEvent.Frame -> frameResult(event.frame, id, buffered)
        else -> throw socketEventFailure(event)
    }

    private fun frameResult(
        frame: WireFrame,
        id: String,
        buffered: MutableList<WireFrame>,
    ): PermissionsResult? = when (frame) {
        is ResultFrame -> if (frame.id == id) PermissionsResult(frame, buffered) else null
        is EventFrame, is ResyncFrame -> {
            buffered.add(frame)
            null
        }
        else -> throw unexpectedHandshakeFrame(frame)
    }

    private fun socketEventFailure(event: SocketEvent): IOException = when (event) {
        is SocketEvent.Closed -> IOException("connection closed before permissions reply")
        is SocketEvent.Failure -> classifyFailure(event.error)
        is SocketEvent.Frame -> IOException("unexpected handshake frame: ${event.frame.type}")
    }

    private fun unexpectedHandshakeFrame(frame: WireFrame): IOException =
        if (frame is ByeFrame) {
            byeToException(frame)
        } else {
            IOException("server sent an unexpected frame before permissions: ${frame.type}")
        }

    private fun decodePermissions(frame: ResultFrame): PermissionsView {
        val value = frame.value ?: throw permissionsFailure("server returned no permissions", null)
        return decodePermissionsValue(value)
    }

    private fun permissionsFailure(message: String, cause: Throwable?): TerminalConnectionException =
        TerminalConnectionException(ConnectionState.Failed(message), message, cause)

    private fun decodePermissionsValue(value: JsonElement): PermissionsView = try {
        FabrikJson.decodeFromJsonElement(PermissionsView.serializer(), value)
    } catch (e: SerializationException) {
        throw permissionsFailure("invalid permissions reply: ${e.message}", e)
    } catch (e: IllegalArgumentException) {
        throw permissionsFailure("invalid permissions reply: ${e.message}", e)
    }

    private suspend fun readLoop(
        connection: WsConnection,
        bufferedFrames: List<WireFrame>,
        suppressFirstResync: Boolean,
        ended: CompletableDeferred<SessionEnd>,
    ) {
        try {
            deliverFramesUntilEnd(connection, bufferedFrames, suppressFirstResync, ended)
        } finally {
            if (!ended.isCompleted) ended.complete(SessionEnd.Retryable("connection closed"))
            connection.cancel()
        }
    }

    private suspend fun deliverFramesUntilEnd(
        connection: WsConnection,
        bufferedFrames: List<WireFrame>,
        suppressFirstResync: Boolean,
        ended: CompletableDeferred<SessionEnd>,
    ) {
        var suppressNext = suppressFirstResync
        for (frame in bufferedFrames) {
            val end = processFrame(frame, suppressNext)
            suppressNext = false
            if (end != null) {
                ended.complete(end)
                return
            }
        }
        while (true) {
            val event = connection.receive()
            if (event == null) {
                ended.complete(SessionEnd.Retryable("connection closed"))
                return
            }
            val end = handleSocketEvent(event, suppressNext)
            suppressNext = false
            if (end != null) {
                ended.complete(end)
                return
            }
        }
    }

    private suspend fun handleSocketEvent(event: SocketEvent, suppressResync: Boolean): SessionEnd? = when (event) {
        is SocketEvent.Frame -> processFrame(event.frame, suppressResync)
        is SocketEvent.Closed -> SessionEnd.Retryable("connection closed")
        is SocketEvent.Failure -> failureEnd(event.error)
    }

    private suspend fun processFrame(frame: WireFrame, suppressResync: Boolean): SessionEnd? = when (frame) {
        is EventFrame -> {
            if (frame.seq > lastSeq.get()) lastSeq.set(frame.seq)
            _events.emit(FabrikEventParser.parse(frame))
            null
        }
        is ResyncFrame -> {
            lastSeq.set(frame.lastSeq)
            if (!suppressResync) _resyncSignals.emit(ResyncReason.SERVER_RESYNC)
            null
        }
        is ResultFrame -> {
            deliverResult(frame)
            null
        }
        is ByeFrame -> endForBye(frame)
        else -> null
    }

    private fun deliverResult(frame: ResultFrame) {
        val pending = pendingCalls.remove(frame.id) ?: return
        pending.deferred.complete(frame)
    }

    private fun endForBye(frame: ByeFrame): SessionEnd = when (frame.reason) {
        ByeReasons.REVOKED -> SessionEnd.Terminal(ConnectionState.Revoked)
        ByeReasons.VERSION_MISMATCH -> versionMismatchEnd(frame.appVersion)
        ByeReasons.SHUTDOWN -> SessionEnd.Retryable("server shutdown")
        else -> SessionEnd.Retryable("server closed connection: ${frame.reason}")
    }

    private fun versionMismatchEnd(rawServerVersion: String?): SessionEnd {
        val serverVersion = rawServerVersion?.trim().orEmpty()
        val canNegotiate = !versionFallbackUsed &&
            serverVersion.isNotEmpty() &&
            serverVersion != negotiatedAppVersion &&
            isSupportedFabrikServerVersion(serverVersion)
        if (canNegotiate) {
            negotiatedAppVersion = serverVersion
            versionFallbackUsed = true
            return SessionEnd.RetryImmediately
        }
        return SessionEnd.Terminal(ConnectionState.VersionMismatch(serverVersion))
    }

    private fun byeToException(frame: ByeFrame): IOException = when (val end = endForBye(frame)) {
        is SessionEnd.Terminal -> TerminalConnectionException(
            end.state,
            "server closed connection: ${frame.reason}",
        )
        is SessionEnd.Retryable -> IOException(end.message)
        is SessionEnd.RetryImmediately -> ImmediateRetryException(negotiatedAppVersion)
    }

    private fun classifyDialFailure(error: Throwable, response: Response?): IOException {
        if (response?.code == HTTP_UNAUTHORIZED) {
            return TerminalConnectionException(ConnectionState.Revoked, "server rejected this device token")
        }
        return classifyFailure(error)
    }

    private fun classifyFailure(error: Throwable): IOException {
        val mismatch = LeafPinningTls.findPinMismatch(error)
        if (mismatch != null) {
            return TerminalConnectionException(
                ConnectionState.PinMismatch(config.fingerprint, mismatch.actual),
                "TLS leaf pin mismatch",
            )
        }
        return if (error is IOException) error else IOException(error.message ?: "websocket failure", error)
    }

    private fun failureEnd(error: Throwable): SessionEnd {
        val mismatch = LeafPinningTls.findPinMismatch(error)
        return if (mismatch != null) {
            SessionEnd.Terminal(ConnectionState.PinMismatch(config.fingerprint, mismatch.actual))
        } else {
            SessionEnd.Retryable(error.message ?: "socket failure")
        }
    }

    private fun failAllPending(reason: String) {
        val pending = pendingCalls.values.toList()
        pendingCalls.clear()
        for (call in pending) {
            call.deferred.completeExceptionally(ConnectionLostException(call.method, reason))
        }
    }

    private fun backoffDelayMs(attempt: Int): Long {
        val shift = (attempt - 1).coerceIn(0, MAX_BACKOFF_SHIFT)
        val factor = 1L shl shift
        val base = if (factor > reconnectMaxMs / reconnectMinMs) {
            reconnectMaxMs
        } else {
            (reconnectMinMs * factor).coerceAtMost(reconnectMaxMs)
        }
        val jittered = (base * (0.8 + 0.4 * random.nextDouble())).toLong()
        return jittered.coerceIn(reconnectMinMs, reconnectMaxMs)
    }

    private suspend fun waitForWakeup(waitMs: Long) {
        withTimeoutOrNull(waitMs.coerceAtLeast(1L)) { reconnectSignal.receive() }
    }

    private fun elapsedMs(startNanos: Long): Long = (System.nanoTime() - startNanos) / NANOS_PER_MILLI

    private companion object {
        const val DEFAULT_MAX_IN_FLIGHT = 64
        const val DEFAULT_RECONNECT_MIN_MS = 1_000L
        const val DEFAULT_RECONNECT_MAX_MS = 30_000L
        const val STABLE_AFTER_MS = 10_000L
        const val HELLO_TIMEOUT_MS = 10_000L
        const val PERMISSIONS_TIMEOUT_MS = 15_000L
        const val EVENT_BUFFER_CAPACITY = 64
        const val RESYNC_BUFFER_CAPACITY = 16
        const val HTTP_UNAUTHORIZED = 401
        const val MAX_BACKOFF_SHIFT = 30
        const val NANOS_PER_MILLI = 1_000_000L
    }
}

private class WsConnection(
    private val webSocket: WebSocket,
    private val incoming: Channel<SocketEvent>,
) {
    fun send(frame: WireFrame): Boolean = webSocket.send(WireFrameCodec.encode(frame))

    suspend fun receive(): SocketEvent? = incoming.receiveCatching().getOrNull()

    fun cancel() {
        webSocket.cancel()
    }
}

private sealed interface SocketEvent {
    data class Frame(val frame: WireFrame) : SocketEvent

    data class Closed(val code: Int, val reason: String) : SocketEvent

    data class Failure(val error: Throwable) : SocketEvent
}

private sealed interface SessionEnd {
    data class Terminal(val state: ConnectionState) : SessionEnd

    data class Retryable(val message: String) : SessionEnd

    data object RetryImmediately : SessionEnd
}

private sealed interface SessionResult {
    data class Terminal(val state: ConnectionState) : SessionResult

    data class Retryable(val message: String, val uptimeMs: Long) : SessionResult

    data object RetryImmediately : SessionResult
}

private class PendingCall(
    val method: String,
    val deferred: CompletableDeferred<ResultFrame>,
)

private data class ResyncPlan(
    val signals: List<ResyncReason>,
    val suppressFirstResync: Boolean,
)

private data class PermissionsResult(
    val frame: ResultFrame,
    val bufferedFrames: List<WireFrame>,
)

private data class PermissionsReply(
    val permissions: PermissionsView,
    val bufferedFrames: List<WireFrame>,
)

private data class PreparedSession(
    val connection: WsConnection,
    val hello: HelloFrame,
    val permissions: PermissionsView,
    val bufferedFrames: List<WireFrame>,
    val suppressResync: Boolean,
    val signals: List<ResyncReason>,
)

private class TerminalConnectionException(
    val state: ConnectionState,
    message: String,
    cause: Throwable? = null,
) : IOException(message, cause)

/** Signals that the hello should be re-sent immediately with the server-reported version. */
private class ImmediateRetryException(negotiatedAppVersion: String) :
    IOException("negotiating app version $negotiatedAppVersion")

private val FABRIK_SERVER_VERSION = Regex("""^[vV]?(\d+)\.(\d+)(?:\.(\d+))?(?:[-+].*)?$""")

/**
 * True when [version] names a protocol-v1 Fabrik server this client can speak to: `dev` or a
 * semver string whose major version is 3 (e.g. `3.3.0`, `v3.3.0`, `3.4.0-rc1`).
 */
internal fun isSupportedFabrikServerVersion(version: String): Boolean {
    val trimmed = version.trim()
    if (trimmed == "dev") return true
    val match = FABRIK_SERVER_VERSION.matchEntire(trimmed) ?: return false
    return match.groupValues[1] == SUPPORTED_SERVER_MAJOR
}

private const val SUPPORTED_SERVER_MAJOR = "3"
