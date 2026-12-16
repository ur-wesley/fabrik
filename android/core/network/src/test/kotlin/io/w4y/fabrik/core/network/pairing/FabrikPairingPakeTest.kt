package io.w4y.fabrik.core.network.pairing

import io.w4y.fabrik.core.network.RecordingExecutor
import io.w4y.fabrik.core.network.TestTlsIdentity
import io.w4y.fabrik.core.network.tls.FabrikOkHttpFactory
import io.w4y.fabrik.core.protocol.CodeProof
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HexCodec
import io.w4y.fabrik.core.protocol.PairApprovalResponse
import io.w4y.fabrik.core.protocol.PairLinkParser
import io.w4y.fabrik.core.protocol.PakeFinishResponse
import io.w4y.fabrik.core.protocol.PakeStartResponse
import io.w4y.fabrik.core.protocol.PublicDevice
import io.w4y.fabrik.core.protocol.Spake2P256
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Dispatcher as OkHttpDispatcher
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.Executors
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class FabrikPairingPakeTest {
    private lateinit var identity: TestTlsIdentity
    private lateinit var server: MockWebServer

    @BeforeTest
    fun setUp() {
        identity = TestTlsIdentity.create()
        server = MockWebServer()
        server.useHttps(identity.socketFactory, false)
        server.start()
    }

    @AfterTest
    fun tearDown() {
        server.shutdown()
    }

    private fun testTimeouts(): FabrikOkHttpFactory.Timeouts = FabrikOkHttpFactory.Timeouts(
        connectTimeoutMs = 2_000L,
        readTimeoutMs = 5_000L,
        writeTimeoutMs = 2_000L,
        callTimeoutMs = 10_000L,
    )

    private fun client(): FabrikPairingClient = FabrikPairingClient(
        timeouts = testTimeouts(),
        pendingPollDelayMs = 5L,
        approvalLifetimeMs = 10_000L,
        retryMinMs = 10L,
        retryMaxMs = 40L,
    )

    private fun redeemReply(): MockResponse = MockResponse().setResponseCode(200).setBody(
        """{"token":"tok-1","server_id":"srv-1","device":{"id":"dev-1","name":"Pixel 9"}}""",
    )

    @Test
    fun redeemShortCodeCompletesPakeHandshakeAndReturnsCredentials(): Unit = runBlocking {
        val dispatcher = PakeServerDispatcher(SHORT_CODE_DIGITS, identity.fingerprint)
        server.dispatcher = dispatcher

        val credentials = client().redeemShortCode(
            host = "127.0.0.1",
            port = server.port,
            shortCode = "739-418",
            deviceName = "Pixel 9",
            deviceId = "dev-1",
            knownFingerprint = identity.fingerprint,
        )

        assertEquals("tok-1", credentials.token)
        assertEquals("srv-1", credentials.serverId)
        assertEquals(identity.fingerprint, credentials.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", credentials.wssUrl)
        assertEquals("127.0.0.1", credentials.host)
        assertEquals(server.port, credentials.port)
        assertEquals("dev-1", credentials.device.id)
        assertEquals("Pixel 9", credentials.device.name)

        assertEquals(2, dispatcher.requests.size)
        assertEquals(PakeServerDispatcher.START_PATH, dispatcher.requests[0].path)
        assertEquals("POST", dispatcher.requests[0].method)
        assertNull(dispatcher.requests[0].getHeader("Origin"))
        assertEquals(PakeServerDispatcher.FINISH_PATH, dispatcher.requests[1].path)
        assertEquals("POST", dispatcher.requests[1].method)
        val startBody = dispatcher.startBodies.single()
        assertEquals("Pixel 9", startBody["device_name"]?.jsonPrimitive?.content)
        assertEquals("dev-1", startBody["device_id"]?.jsonPrimitive?.content)
        assertEquals(UNCOMPRESSED_POINT_HEX_LENGTH, startBody["client_share"]?.jsonPrimitive?.content?.length)
        val finishBody = dispatcher.finishBodies.single()
        assertEquals("pake-1", finishBody["pake_id"]?.jsonPrimitive?.content)
        assertNotNull(finishBody["client_confirm"]?.jsonPrimitive?.content)
    }

    @Test
    fun redeemShortCodeLearnsFingerprintByTofu(): Unit = runBlocking {
        server.dispatcher = PakeServerDispatcher(SHORT_CODE_DIGITS, identity.fingerprint)

        val credentials = client().redeemShortCode(
            host = "127.0.0.1",
            port = server.port,
            shortCode = "739418",
            deviceName = "Pixel 9",
            deviceId = "dev-1",
        )

        assertEquals(identity.fingerprint, credentials.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", credentials.wssUrl)
        assertEquals("tok-1", credentials.token)
    }

    @Test
    fun redeemShortCodeMapsUnauthorizedAndNotFoundToInvalidCode(): Unit = runBlocking {
        val client = client()
        server.enqueue(MockResponse().setResponseCode(401).setBody("Unauthorized"))
        assertFailsWith<PairingException.InvalidCode> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
        server.enqueue(MockResponse().setResponseCode(404).setBody("Not Found"))
        assertFailsWith<PairingException.InvalidCode> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
    }

    @Test
    fun redeemShortCodeMapsRateLimitedAndUnexpectedStatuses(): Unit = runBlocking {
        val client = client()
        server.enqueue(MockResponse().setResponseCode(429).setBody("Too Many Requests"))
        assertFailsWith<PairingException.RateLimited> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
        server.enqueue(MockResponse().setResponseCode(500).setBody("Boom"))
        assertFailsWith<PairingException.ProtocolError> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
    }

    @Test
    fun redeemShortCodeMapsFinishRateLimitedAndUnauthorized(): Unit = runBlocking {
        val client = client()
        server.dispatcher = PakeServerDispatcher(
            shortCode = SHORT_CODE_DIGITS,
            fingerprint = identity.fingerprint,
            finishFailureCode = 429,
        )
        assertFailsWith<PairingException.RateLimited> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
        server.dispatcher = PakeServerDispatcher(
            shortCode = SHORT_CODE_DIGITS,
            fingerprint = identity.fingerprint,
            finishFailureCode = 401,
        )
        assertFailsWith<PairingException.InvalidCode> {
            client.redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = SHORT_CODE_DIGITS,
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
    }

    @Test
    fun redeemShortCodeRejectsMalformedCodeLocally(): Unit = runBlocking {
        assertFailsWith<PairingException.InvalidCode> {
            client().redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = "not-a-code",
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
        assertEquals(0, server.requestCount)
    }

    @Test
    fun redeemShortCodeRejectsTamperedServerConfirm(): Unit = runBlocking {
        server.dispatcher = PakeServerDispatcher(
            shortCode = SHORT_CODE_DIGITS,
            fingerprint = identity.fingerprint,
            finishConfirm = { tamperedHex(it.serverConfirmHex) },
        )

        val failure = assertFailsWith<PairingException.ProtocolError> {
            client().redeemShortCode(
                host = "127.0.0.1",
                port = server.port,
                shortCode = "739-418",
                deviceName = "Pixel 9",
                deviceId = "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }

        assertEquals("server PAKE confirmation mismatch", failure.message)
    }

    @Test
    fun redeemShortCodeRejectsOffCurveAndMalformedServerShare(): Unit = runBlocking {
        val client = client()
        val badShares = listOf(
            "04" + "00".repeat(64),
            "zz-not-hex",
        )
        for (share in badShares) {
            server.enqueue(
                MockResponse().setResponseCode(200).setBody(
                    FabrikJson.encodeToString(
                        PakeStartResponse.serializer(),
                        PakeStartResponse(pakeId = "pake-1", serverShare = share),
                    ),
                ),
            )
            assertFailsWith<PairingException.ProtocolError>("server share $share") {
                client.redeemShortCode(
                    host = "127.0.0.1",
                    port = server.port,
                    shortCode = SHORT_CODE_DIGITS,
                    deviceName = "Pixel 9",
                    deviceId = "dev-1",
                    knownFingerprint = identity.fingerprint,
                )
            }
        }
    }

    @Test
    fun redeemShortCodeReusesOnePinnedClientForBothPakeRequests(): Unit = runBlocking {
        val executors = CopyOnWriteArrayList<RecordingExecutor>()
        val client = FabrikPairingClient(
            timeouts = testTimeouts(),
            pinnedClientFactory = { fingerprint, timeouts ->
                val recorder = RecordingExecutor(Executors.newCachedThreadPool())
                executors += recorder
                FabrikOkHttpFactory.pinned(fingerprint, timeouts).newBuilder()
                    .dispatcher(OkHttpDispatcher(recorder))
                    .build()
            },
        )
        server.dispatcher = PakeServerDispatcher(SHORT_CODE_DIGITS, identity.fingerprint)

        val credentials = client.redeemShortCode(
            host = "127.0.0.1",
            port = server.port,
            shortCode = "739-418",
            deviceName = "Pixel 9",
            deviceId = "dev-1",
            knownFingerprint = identity.fingerprint,
        )

        assertEquals("tok-1", credentials.token)
        assertEquals(1, executors.size)
        assertNotNull(executors.single().shutdownThreads.singleOrNull())
    }

    @Test
    fun redeemConsoleCodeRoutesShortCodeToPakeHandshake(): Unit = runBlocking {
        val dispatcher = PakeServerDispatcher(SHORT_CODE_DIGITS, identity.fingerprint)
        server.dispatcher = dispatcher

        val credentials = client().redeemConsoleCode(
            host = "127.0.0.1",
            port = server.port,
            code = " 739-418 ",
            deviceName = "Pixel 9",
            deviceId = "dev-1",
            knownFingerprint = identity.fingerprint,
        )

        assertEquals("tok-1", credentials.token)
        assertEquals(2, dispatcher.requests.size)
        assertEquals(PakeServerDispatcher.START_PATH, dispatcher.requests[0].path)
        assertEquals(PakeServerDispatcher.FINISH_PATH, dispatcher.requests[1].path)
    }

    @Test
    fun redeemConsoleCodeRoutesPairLinkToPairEndpoint(): Unit = runBlocking {
        server.enqueue(redeemReply())
        val link = PairLinkParser.format(
            wssUrl = "wss://127.0.0.1:${server.port}",
            fingerprint = identity.fingerprint,
            code = VALID_CODE,
        )

        val credentials = client().redeemConsoleCode(
            host = "10.0.0.9",
            port = 9999,
            code = "  $link  ",
            deviceName = "Pixel 9",
            deviceId = "dev-1",
        )

        assertEquals("tok-1", credentials.token)
        assertEquals("127.0.0.1", credentials.host)
        assertEquals(server.port, credentials.port)
        val recorded = server.takeRequest()
        assertEquals("POST", recorded.method)
        assertEquals("/v1/pair", recorded.path)
        val body = FabrikJson.parseToJsonElement(recorded.body.readUtf8()) as JsonObject
        assertEquals(
            CodeProof.compute(VALID_CODE, identity.fingerprint),
            body["proof"]?.jsonPrimitive?.content,
        )
    }

    @Test
    fun startApprovalCarriesShortCodeAvailableFlag(): Unit = runBlocking {
        val client = client()
        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                FabrikJson.encodeToString(
                    PairApprovalResponse.serializer(),
                    PairApprovalResponse(
                        requestId = "req-1",
                        serverNonce = "11".repeat(32),
                        shortCodeAvailable = true,
                    ),
                ),
            ),
        )
        val withShortCode = client.startApproval(
            host = "127.0.0.1",
            port = server.port,
            deviceName = "Pixel 9",
            deviceId = "dev-1",
            knownFingerprint = identity.fingerprint,
        ) as ApprovalStartResult.Interactive
        assertTrue(withShortCode.shortCodeAvailable)

        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                """{"request_id":"req-2","server_nonce":"${"22".repeat(32)}"}""",
            ),
        )
        val withoutShortCode = client.startApproval(
            host = "127.0.0.1",
            port = server.port,
            deviceName = "Pixel 9",
            deviceId = "dev-1",
            knownFingerprint = identity.fingerprint,
        ) as ApprovalStartResult.Interactive
        assertFalse(withoutShortCode.shortCodeAvailable)
        assertEquals(2, server.requestCount)
    }

    private fun tamperedHex(hex: String): String {
        val last = if (hex.last() == '0') '1' else '0'
        return hex.dropLast(1) + last
    }

    private class PakeServerDispatcher(
        private val shortCode: String,
        private val fingerprint: String,
        private val finishFailureCode: Int? = null,
        private val finishConfirm: (Spake2P256.ServerState) -> String = { it.serverConfirmHex },
    ) : Dispatcher() {
        val requests = CopyOnWriteArrayList<RecordedRequest>()
        val startBodies = CopyOnWriteArrayList<JsonObject>()
        val finishBodies = CopyOnWriteArrayList<JsonObject>()
        private var state: Spake2P256.ServerState? = null

        override fun dispatch(request: RecordedRequest): MockResponse {
            requests += request
            return when (request.path) {
                START_PATH -> handleStart(request)
                FINISH_PATH -> handleFinish(request)
                else -> MockResponse().setResponseCode(404)
            }
        }

        private fun handleStart(request: RecordedRequest): MockResponse {
            val body = jsonObject(request)
            startBodies += body
            val shareHex = body["client_share"]?.jsonPrimitive?.content.orEmpty()
            val serverState = try {
                Spake2P256.serverExchange(shortCode, fingerprint, HexCodec.decode(shareHex))
            } catch (_: IllegalArgumentException) {
                return MockResponse().setResponseCode(401)
            }
            state = serverState
            return MockResponse().setResponseCode(200).setBody(
                FabrikJson.encodeToString(
                    PakeStartResponse.serializer(),
                    PakeStartResponse(pakeId = "pake-1", serverShare = serverState.serverShareHex),
                ),
            )
        }

        private fun handleFinish(request: RecordedRequest): MockResponse {
            if (finishFailureCode != null) {
                return MockResponse().setResponseCode(finishFailureCode)
            }
            val body = jsonObject(request)
            finishBodies += body
            val serverState = state ?: return MockResponse().setResponseCode(404)
            val confirm = body["client_confirm"]?.jsonPrimitive?.content.orEmpty()
            if (!serverState.verifyClientConfirm(confirm)) {
                return MockResponse().setResponseCode(401)
            }
            return MockResponse().setResponseCode(200).setBody(
                FabrikJson.encodeToString(
                    PakeFinishResponse.serializer(),
                    PakeFinishResponse(
                        serverConfirm = finishConfirm(serverState),
                        token = "tok-1",
                        device = PublicDevice(id = "dev-1", name = "Pixel 9"),
                        serverId = "srv-1",
                    ),
                ),
            )
        }

        private fun jsonObject(request: RecordedRequest): JsonObject =
            FabrikJson.parseToJsonElement(request.body.readUtf8()) as JsonObject

        companion object {
            const val START_PATH = "/v1/pair/pake/start"
            const val FINISH_PATH = "/v1/pair/pake/finish"
        }
    }

    private companion object {
        const val VALID_CODE = "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val SHORT_CODE_DIGITS = "739418"
        const val UNCOMPRESSED_POINT_HEX_LENGTH = 130
    }
}
