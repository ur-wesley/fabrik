package io.w4y.fabrik.core.network.ws

import io.w4y.fabrik.core.protocol.ByeFrame
import io.w4y.fabrik.core.protocol.CallFrame
import io.w4y.fabrik.core.protocol.CancelFrame
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HelloFrame
import io.w4y.fabrik.core.protocol.PermissionsView
import io.w4y.fabrik.core.protocol.ProtocolConstants
import io.w4y.fabrik.core.protocol.ResultFrame
import io.w4y.fabrik.core.protocol.RpcMethods
import io.w4y.fabrik.core.protocol.WireFrame
import io.w4y.fabrik.core.protocol.WireFrameCodec
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.channels.Channel
import kotlinx.serialization.json.JsonElement
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.util.concurrent.CopyOnWriteArrayList

/** Scripted server side of a MockWebServer WebSocket for session tests. */
internal class ScriptedWsServer(
    private val hello: HelloFrame = HelloFrame(
        protocol = ProtocolConstants.PROTOCOL_VERSION,
        appVersion = "2.4.0",
        serverId = "srv-1",
        bootId = "boot-1",
    ),
    private val permissions: PermissionsView = PermissionsView(
        preset = "full",
        allProjects = true,
        caps = listOf("view", "chat"),
        deviceId = "dev-1",
        deviceName = "Pixel 9",
    ),
    private val afterClientHello: (WebSocket) -> Unit = {},
    private val helloHandler: (WebSocket, HelloFrame) -> Unit = { socket, _ ->
        socket.send(WireFrameCodec.encode(hello))
    },
) : WebSocketListener() {
    val helloFrames = CopyOnWriteArrayList<HelloFrame>()
    val receivedFrames = CopyOnWriteArrayList<WireFrame>()
    val calls = Channel<CallFrame>(Channel.UNLIMITED)
    val cancels = Channel<CancelFrame>(Channel.UNLIMITED)
    val opened = CompletableDeferred<Unit>()

    @Volatile
    var webSocket: WebSocket? = null

    override fun onOpen(webSocket: WebSocket, response: Response) {
        this.webSocket = webSocket
        opened.complete(Unit)
    }

    override fun onMessage(webSocket: WebSocket, text: String) {
        val frame = try {
            WireFrameCodec.decode(text)
        } catch (_: IllegalArgumentException) {
            return
        }
        receivedFrames.add(frame)
        when (frame) {
            is HelloFrame -> {
                helloFrames.add(frame)
                helloHandler(webSocket, frame)
                afterClientHello(webSocket)
            }
            is CallFrame -> handleCall(frame)
            is CancelFrame -> cancels.trySend(frame)
            else -> Unit
        }
    }

    fun send(frame: WireFrame) {
        val socket = webSocket ?: error("server websocket is not open")
        socket.send(WireFrameCodec.encode(frame))
    }

    fun reply(id: String, value: JsonElement?) {
        send(ResultFrame(id = id, ok = true, value = value))
    }

    fun replyError(id: String, message: String) {
        send(ResultFrame(id = id, ok = false, error = message))
    }

    fun close(code: Int, reason: String) {
        webSocket?.close(code, reason)
    }

    /** Drops the server socket so the client sees the connection end. */
    fun cancelSocket() {
        webSocket?.close(1001, "drop")
    }

    fun hasPermissionsRequest(): Boolean = receivedFrames.any { frame ->
        frame is CallFrame && frame.method == RpcMethods.SERVER_PERMISSIONS
    }

    private fun handleCall(frame: CallFrame) {
        if (frame.method == RpcMethods.SERVER_PERMISSIONS) {
            val json = FabrikJson.encodeToJsonElement(PermissionsView.serializer(), permissions)
            reply(frame.id, json)
        } else {
            calls.trySend(frame)
        }
    }

    /** Convenience for tests: sends a bye frame then closes the server socket. */
    fun sayBye(reason: String, code: Int = 1000) {
        send(ByeFrame(reason = reason))
        close(code, reason)
    }
}
