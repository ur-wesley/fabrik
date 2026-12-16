package io.w4y.fabrik.core.network.tls

import io.w4y.fabrik.core.network.TestTlsIdentity
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.TlsVersion
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFails
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class TlsPinningTest {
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

    private fun url(path: String): String = "https://127.0.0.1:${server.port}$path"

    @Test
    fun matchingFingerprintSucceedsOverTls13(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(200).setBody("pong"))
        val client = FabrikOkHttpFactory.pinned(identity.fingerprint)
        try {
            val request = Request.Builder().url(url("/health")).build()
            client.newCall(request).execute().use { response ->
                assertEquals(200, response.code)
                assertEquals("pong", response.body?.string())
            }
            val recorded = server.takeRequest()
            assertNull(recorded.getHeader("Origin"))
        } finally {
            client.dispatcher.executorService.shutdown()
            client.connectionPool.evictAll()
        }
    }

    @Test
    fun wrongFingerprintThrowsTlsPinMismatchException(): Unit = runBlocking {
        val wrong = "0".repeat(64)
        server.enqueue(MockResponse().setResponseCode(200).setBody("pong"))
        val client = FabrikOkHttpFactory.pinned(wrong)
        try {
            val request = Request.Builder().url(url("/health")).build()
            val failure = assertFails { client.newCall(request).execute().close() }
            val mismatch = LeafPinningTls.findPinMismatch(failure)
            assertNotNull(mismatch)
            assertEquals(wrong, mismatch.expected)
            assertEquals(identity.fingerprint, mismatch.actual)
        } finally {
            client.dispatcher.executorService.shutdown()
            client.connectionPool.evictAll()
        }
    }

    @Test
    fun tofuProbeCapturesLeafFingerprintAndTls13(): Unit = runBlocking {
        val result = TofuTlsProbe.probeBlocking("127.0.0.1", server.port, 5_000L)
        assertEquals(identity.fingerprint, result.fingerprint)
        assertEquals("TLSv1.3", result.protocol)
    }

    @Test
    fun tofuOkHttpClientPinsTheFirstLeaf(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(200).setBody("ok"))
        val pin = TofuPin()
        val client = FabrikOkHttpFactory.tofu(pin)
        try {
            val request = Request.Builder().url(url("/health")).build()
            client.newCall(request).execute().use { response ->
                assertEquals(200, response.code)
            }
            assertEquals(identity.fingerprint, pin.fingerprint)
        } finally {
            client.dispatcher.executorService.shutdown()
            client.connectionPool.evictAll()
        }
    }

    @Test
    fun connectionSpecRestrictsToTls13() {
        assertEquals(listOf(TlsVersion.TLS_1_3), LeafPinningTls.TLS_1_3.tlsVersions)
        val built = OkHttpClient.Builder()
            .connectionSpecs(listOf(LeafPinningTls.TLS_1_3))
            .build()
        assertEquals(1, built.connectionSpecs.size)
        assertEquals(listOf(TlsVersion.TLS_1_3), built.connectionSpecs.first().tlsVersions)
    }
}
