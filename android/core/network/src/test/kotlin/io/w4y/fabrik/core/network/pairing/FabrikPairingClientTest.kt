package io.w4y.fabrik.core.network.pairing

import io.w4y.fabrik.core.network.RecordingExecutor
import io.w4y.fabrik.core.network.TestTlsIdentity
import io.w4y.fabrik.core.network.tls.FabrikOkHttpFactory
import io.w4y.fabrik.core.protocol.CodeProof
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HexCodec
import io.w4y.fabrik.core.protocol.PairApprovalResponse
import io.w4y.fabrik.core.protocol.PairLink
import io.w4y.fabrik.core.protocol.PairPollResponse
import io.w4y.fabrik.core.protocol.PublicDevice
import io.w4y.fabrik.core.protocol.SasCode
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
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
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class FabrikPairingClientTest {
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

    private fun client(): FabrikPairingClient = FabrikPairingClient(
        timeouts = FabrikOkHttpFactory.Timeouts(
            connectTimeoutMs = 2_000L,
            readTimeoutMs = 5_000L,
            writeTimeoutMs = 2_000L,
            callTimeoutMs = 10_000L,
        ),
        pendingPollDelayMs = 5L,
        approvalLifetimeMs = 10_000L,
        retryMinMs = 10L,
        retryMaxMs = 40L,
    )

    private fun pairLink(fingerprint: String = identity.fingerprint): PairLink = PairLink(
        wssUrl = "wss://127.0.0.1:${server.port}",
        host = "127.0.0.1",
        port = server.port,
        fingerprint = fingerprint,
        code = VALID_CODE,
    )

    private fun redeemReply(): MockResponse = MockResponse().setResponseCode(200).setBody(
        """{"token":"tok-1","server_id":"srv-1","device":{"id":"dev-1","name":"Pixel 9",""" +
            """"permissions":{"preset":"work","caps":["view","chat"]}}}""",
    )

    @Test
    fun redeemPairLinkSendsCodeProofAndReturnsCredentials(): Unit = runBlocking {
        server.enqueue(redeemReply())
        val credentials = client().redeemPairLink(pairLink(), "Pixel 9", "dev-1")

        assertEquals("tok-1", credentials.token)
        assertEquals("srv-1", credentials.serverId)
        assertEquals(identity.fingerprint, credentials.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", credentials.wssUrl)
        assertEquals("127.0.0.1", credentials.host)
        assertEquals(server.port, credentials.port)
        assertEquals("Pixel 9", credentials.device.name)
        assertEquals("dev-1", credentials.device.id)

        val recorded = server.takeRequest()
        assertEquals("POST", recorded.method)
        assertEquals("/v1/pair", recorded.path)
        assertNull(recorded.getHeader("Origin"))
        val body = jsonBody(recorded)
        assertEquals(CodeProof.compute(VALID_CODE, identity.fingerprint), body["proof"]?.jsonPrimitive?.content)
        assertEquals("Pixel 9", body["device_name"]?.jsonPrimitive?.content)
        assertEquals("dev-1", body["device_id"]?.jsonPrimitive?.content)
        assertNull(body["code"])
    }

    @Test
    fun redeemPairLinkMapsForbiddenAndRateLimited(): Unit = runBlocking {
        val client = client()
        server.enqueue(MockResponse().setResponseCode(403).setBody("Forbidden"))
        assertFailsWith<PairingException.InvalidCode> {
            client.redeemPairLink(pairLink(), "Pixel 9", "dev-1")
        }
        server.enqueue(MockResponse().setResponseCode(429).setBody("Too Many Requests"))
        assertFailsWith<PairingException.RateLimited> {
            client.redeemPairLink(pairLink(), "Pixel 9", "dev-1")
        }
    }

    @Test
    fun redeemPairLinkWrongPinFailsWithPinMismatch(): Unit = runBlocking {
        val wrong = "f".repeat(64)
        server.enqueue(redeemReply())
        val failure = assertFailsWith<PairingException.PinMismatch> {
            client().redeemPairLink(pairLink(fingerprint = wrong), "Pixel 9", "dev-1")
        }
        assertEquals(wrong, failure.expected)
        assertEquals(identity.fingerprint, failure.actual)
    }

    @Test
    fun redeemConsoleCodeLearnsFingerprintByTofu(): Unit = runBlocking {
        server.enqueue(redeemReply())
        val credentials = client().redeemConsoleCode("127.0.0.1", server.port, VALID_CODE, "Pixel 9", "dev-1")

        assertEquals(identity.fingerprint, credentials.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", credentials.wssUrl)
        assertEquals("tok-1", credentials.token)
        val body = jsonBody(server.takeRequest())
        assertEquals(
            CodeProof.compute(VALID_CODE, identity.fingerprint),
            body["proof"]?.jsonPrimitive?.content,
        )
    }

    @Test
    fun redeemConsoleCodeWithKnownFingerprintRejectsWrongPin(): Unit = runBlocking {
        val wrong = "9".repeat(64)
        server.enqueue(redeemReply())
        val failure = assertFailsWith<PairingException.PinMismatch> {
            client().redeemConsoleCode(
                "127.0.0.1",
                server.port,
                VALID_CODE,
                "Pixel 9",
                "dev-1",
                knownFingerprint = wrong,
            )
        }
        assertEquals(wrong, failure.expected)
        assertEquals(identity.fingerprint, failure.actual)
    }

    @Test
    fun redeemConsoleCodeRejectsMalformedCodeLocally(): Unit = runBlocking {
        assertFailsWith<PairingException.InvalidCode> {
            client().redeemConsoleCode("127.0.0.1", server.port, "not-a-code", "Pixel 9", "dev-1")
        }
        assertEquals(0, server.requestCount)
    }

    @Test
    fun startApprovalInteractiveComputesSas(): Unit = runBlocking {
        val serverNonceHex = "11".repeat(32)
        val reply = FabrikJson.encodeToString(
            PairApprovalResponse.serializer(),
            PairApprovalResponse(requestId = "req-1", serverNonce = serverNonceHex),
        )
        server.enqueue(MockResponse().setResponseCode(200).setBody(reply))

        val result = client().startApproval(
            "127.0.0.1",
            server.port,
            "Pixel 9",
            "dev-1",
            knownFingerprint = identity.fingerprint,
        )
        val interactive = result as ApprovalStartResult.Interactive
        assertEquals("req-1", interactive.requestId)
        assertEquals(identity.fingerprint, interactive.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", interactive.wssUrl)

        val body = jsonBody(server.takeRequest())
        val clientNonceHex = assertNotNull(body["client_nonce"]?.jsonPrimitive?.content)
        val clientNonce = HexCodec.decode(clientNonceHex)
        assertEquals(32, clientNonce.size)
        val expectedSas = SasCode.compute(clientNonce, HexCodec.decode(serverNonceHex), identity.fingerprint)
        assertEquals(expectedSas, interactive.sasCode)
        assertEquals("Pixel 9", body["device_name"]?.jsonPrimitive?.content)
        assertEquals("dev-1", body["device_id"]?.jsonPrimitive?.content)
    }

    @Test
    fun startApprovalUsesTofuWhenFingerprintUnknown(): Unit = runBlocking {
        val reply = FabrikJson.encodeToString(
            PairApprovalResponse.serializer(),
            PairApprovalResponse(requestId = "req-2", serverNonce = "22".repeat(32)),
        )
        server.enqueue(MockResponse().setResponseCode(200).setBody(reply))
        val result = client().startApproval("127.0.0.1", server.port, "Pixel 9", "dev-1")
        val interactive = result as ApprovalStartResult.Interactive
        assertEquals(identity.fingerprint, interactive.fingerprint)
        assertEquals("req-2", interactive.requestId)
    }

    @Test
    fun startApprovalConsoleCodeLoggedOnAccepted(): Unit = runBlocking {
        val reply = FabrikJson.encodeToString(
            PairApprovalResponse.serializer(),
            PairApprovalResponse(codeLogged = true),
        )
        server.enqueue(MockResponse().setResponseCode(202).setBody(reply))
        val result = client().startApproval(
            "127.0.0.1",
            server.port,
            "Pixel 9",
            "dev-1",
            knownFingerprint = identity.fingerprint,
        )
        val logged = result as ApprovalStartResult.ConsoleCodeLogged
        assertEquals("127.0.0.1", logged.host)
        assertEquals(server.port, logged.port)
        assertEquals(identity.fingerprint, logged.fingerprint)
        assertEquals("wss://127.0.0.1:${server.port}", logged.wssUrl)
    }

    @Test
    fun startApprovalNotImplementedIsUnavailable(): Unit = runBlocking {
        server.enqueue(
            MockResponse().setResponseCode(501).setBody("""{"error":"approval_unavailable"}"""),
        )
        val result = client().startApproval(
            "127.0.0.1",
            server.port,
            "Pixel 9",
            "dev-1",
            knownFingerprint = identity.fingerprint,
        )
        assertEquals(ApprovalStartResult.Unavailable("approval_unavailable"), result)
    }

    @Test
    fun startApprovalNotImplementedWithCodeLoggedIsConsoleCode(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(501).setBody("""{"code_logged":true}"""))
        val result = client().startApproval(
            "127.0.0.1",
            server.port,
            "Pixel 9",
            "dev-1",
            knownFingerprint = identity.fingerprint,
        )
        assertTrue(result is ApprovalStartResult.ConsoleCodeLogged)
    }

    @Test
    fun startApprovalRateLimited(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(429).setBody("Too Many Requests"))
        assertFailsWith<PairingException.RateLimited> {
            client().startApproval(
                "127.0.0.1",
                server.port,
                "Pixel 9",
                "dev-1",
                knownFingerprint = identity.fingerprint,
            )
        }
    }

    @Test
    fun awaitApprovalPollsPendingUntilApproved(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(200).setBody(pollJson(PairPollResponse(status = "pending"))))
        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                pollJson(
                    PairPollResponse(
                        status = "approved",
                        token = "tok-9",
                        serverId = "srv-1",
                        device = PublicDevice(id = "dev-1", name = "Pixel 9"),
                    ),
                ),
            ),
        )
        val pending = ApprovalStartResult.Interactive(
            requestId = "req-1",
            sasCode = "123 456",
            fingerprint = identity.fingerprint,
            wssUrl = "wss://127.0.0.1:${server.port}",
        )
        val credentials = client().awaitApproval(pending)

        assertEquals("tok-9", credentials.token)
        assertEquals("srv-1", credentials.serverId)
        assertEquals("dev-1", credentials.device.id)
        assertEquals(identity.fingerprint, credentials.fingerprint)
        assertEquals("127.0.0.1", credentials.host)
        assertEquals(server.port, credentials.port)

        val first = server.takeRequest()
        assertEquals("GET", first.method)
        assertEquals("/v1/pair/request/req-1", first.path)
        assertEquals("/v1/pair/request/req-1", server.takeRequest().path)
    }

    @Test
    fun awaitApprovalMapsDeniedExpiredAndGone(): Unit = runBlocking {
        val pending = ApprovalStartResult.Interactive(
            requestId = "req-1",
            sasCode = "123 456",
            fingerprint = identity.fingerprint,
            wssUrl = "wss://127.0.0.1:${server.port}",
        )
        val client = client()
        server.enqueue(MockResponse().setBody(pollJson(PairPollResponse(status = "denied"))))
        assertFailsWith<PairingException.Denied> { client.awaitApproval(pending) }

        server.enqueue(MockResponse().setBody(pollJson(PairPollResponse(status = "expired"))))
        assertFailsWith<PairingException.Expired> { client.awaitApproval(pending) }

        server.enqueue(MockResponse().setResponseCode(404).setBody("""{"status":"unknown"}"""))
        assertFailsWith<PairingException.Expired> { client.awaitApproval(pending) }
    }

    @Test
    fun awaitApprovalWrongPinFailsWithPinMismatch(): Unit = runBlocking {
        val wrong = "a".repeat(64)
        val pending = ApprovalStartResult.Interactive(
            requestId = "req-1",
            sasCode = "123 456",
            fingerprint = wrong,
            wssUrl = "wss://127.0.0.1:${server.port}",
        )
        val failure = assertFailsWith<PairingException.PinMismatch> { client().awaitApproval(pending) }
        assertEquals(wrong, failure.expected)
        assertEquals(identity.fingerprint, failure.actual)
    }

    @Test
    fun awaitApprovalIsCancellable(): Unit = runBlocking {
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse =
                MockResponse().setResponseCode(200).setBody(pollJson(PairPollResponse(status = "pending")))
        }
        val pending = ApprovalStartResult.Interactive(
            requestId = "req-1",
            sasCode = "123 456",
            fingerprint = identity.fingerprint,
            wssUrl = "wss://127.0.0.1:${server.port}",
        )
        val job = launch(Dispatchers.Default) { client().awaitApproval(pending) }
        withTimeout(5_000L) {
            while (server.requestCount < 1) delay(10L)
        }
        withTimeout(5_000L) { job.cancelAndJoin() }
        assertTrue(job.isCancelled)
    }

    @Test
    fun pairingAndClientReleaseRunOffCallerThread(): Unit = runBlocking {
        val callerThread = Thread.currentThread()
        val recorders = CopyOnWriteArrayList<RecordingExecutor>()
        val client = FabrikPairingClient(
            timeouts = FabrikOkHttpFactory.Timeouts(
                connectTimeoutMs = 2_000L,
                readTimeoutMs = 5_000L,
                writeTimeoutMs = 2_000L,
                callTimeoutMs = 10_000L,
            ),
            pendingPollDelayMs = 5L,
            approvalLifetimeMs = 10_000L,
            retryMinMs = 10L,
            retryMaxMs = 40L,
            pinnedClientFactory = { fingerprint, timeouts ->
                val recorder = RecordingExecutor(Executors.newCachedThreadPool())
                recorders += recorder
                FabrikOkHttpFactory.pinned(fingerprint, timeouts).newBuilder()
                    .dispatcher(OkHttpDispatcher(recorder))
                    .build()
            },
        )

        server.enqueue(redeemReply())
        client.redeemPairLink(pairLink(), "Pixel 9", "dev-1")

        server.enqueue(MockResponse().setResponseCode(200).setBody(pollJson(PairPollResponse(status = "pending"))))
        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                pollJson(PairPollResponse(status = "approved", token = "tok-9", serverId = "srv-1")),
            ),
        )
        client.awaitApproval(
            ApprovalStartResult.Interactive(
                requestId = "req-1",
                sasCode = "123 456",
                fingerprint = identity.fingerprint,
                wssUrl = "wss://127.0.0.1:${server.port}",
            ),
        )

        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                FabrikJson.encodeToString(
                    PairApprovalResponse.serializer(),
                    PairApprovalResponse(requestId = "req-2", serverNonce = "22".repeat(32)),
                ),
            ),
        )
        client.startApproval(
            "127.0.0.1",
            server.port,
            "Pixel 9",
            "dev-1",
            knownFingerprint = identity.fingerprint,
        )

        assertEquals(3, recorders.size)
        for (recorder in recorders) {
            val shutdownThread = recorder.shutdownThreads.singleOrNull()
            assertNotNull(shutdownThread, "pairing client did not release its OkHttp client")
            assertTrue(
                shutdownThread !== callerThread,
                "OkHttp client was released on the caller thread ${callerThread.name}",
            )
        }
    }

    private fun pollJson(reply: PairPollResponse): String =
        FabrikJson.encodeToString(PairPollResponse.serializer(), reply)

    private fun jsonBody(request: RecordedRequest): JsonObject =
        FabrikJson.parseToJsonElement(request.body.readUtf8()) as JsonObject

    private companion object {
        const val VALID_CODE = "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"
    }
}
