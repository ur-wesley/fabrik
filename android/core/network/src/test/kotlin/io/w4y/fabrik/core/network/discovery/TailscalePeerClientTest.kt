package io.w4y.fabrik.core.network.discovery

import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class TailscalePeerClientTest {
    private lateinit var server: MockWebServer

    @BeforeTest
    fun setUp() {
        server = MockWebServer()
        server.start()
    }

    @AfterTest
    fun tearDown() {
        runCatching { server.shutdown() }
    }

    private fun baseUrl(): String = server.url("/").toString().trimEnd('/')

    private fun client(
        baseUrl: String = baseUrl(),
        nowMs: () -> Long = { 1_000L },
        ownIpv4s: Set<InetAddress> = emptySet(),
    ): TailscalePeerClient = TailscalePeerClient(
        baseUrl = baseUrl,
        client = OkHttpClient.Builder().build(),
        nowMs = nowMs,
        ownIpv4sProvider = { ownIpv4s },
    )

    @Test
    fun fetchesDevicesFiltersTailscaleRangeExcludesSelfAndSendsBearerHeader(): Unit = runBlocking {
        server.enqueue(
            MockResponse().setResponseCode(200).setBody(
                """{"devices":[
                    {"addresses":["100.64.0.1","fd7a:115c:a1e0::1"]},
                    {"addresses":["192.168.1.10"]},
                    {"addresses":["100.63.0.1"]},
                    {"addresses":["100.128.0.1"]},
                    {"addresses":["100.64.0.2"]},
                    {"addresses":["fd7a:115c:a1e0::2"]}
                ]}""",
            ),
        )
        val own = setOf(InetAddress.getByName("100.64.0.2"))

        val peers = client(ownIpv4s = own).fetchOnlinePeerIpv4s("tskey-api-test")

        assertEquals(listOf("100.64.0.1"), peers.map { it.hostAddress })
        val request = server.takeRequest()
        assertEquals("GET", request.method)
        assertEquals("/api/v2/tailnet/-/devices", request.path)
        assertEquals("Bearer tskey-api-test", request.getHeader("Authorization"))
    }

    @Test
    fun capsReturnedPeersAtOneHundred(): Unit = runBlocking {
        val devices = (1..150).joinToString(",") { index ->
            val third = index / 250
            val fourth = index % 250 + 1
            """{"addresses":["100.64.$third.$fourth"]}"""
        }
        server.enqueue(MockResponse().setResponseCode(200).setBody("""{"devices":[$devices]}"""))

        val peers = client().fetchOnlinePeerIpv4s("tskey-api-cap")

        assertEquals(100, peers.size)
        assertEquals("100.64.0.2", peers.first().hostAddress)
        assertEquals("100.64.0.101", peers.last().hostAddress)
    }

    @Test
    fun unauthorizedAndMalformedResponsesReturnEmptyList(): Unit = runBlocking {
        server.enqueue(MockResponse().setResponseCode(401).setBody("""{"message":"forbidden"}"""))
        assertTrue(client().fetchOnlinePeerIpv4s("tskey-api-bad").isEmpty())

        server.enqueue(MockResponse().setResponseCode(200).setBody("not json"))
        assertTrue(client().fetchOnlinePeerIpv4s("tskey-api-malformed").isEmpty())
    }

    @Test
    fun networkFailureReturnsEmptyList(): Unit = runBlocking {
        val deadPort = ServerSocket(0).use { it.localPort }
        val peers = client(baseUrl = "http://127.0.0.1:$deadPort")
            .fetchOnlinePeerIpv4s("tskey-api-offline")
        assertTrue(peers.isEmpty())
    }

    @Test
    fun cachesPeersForThirtySecondsPerApiKey(): Unit = runBlocking {
        var now = 1_000L
        server.enqueue(
            MockResponse().setResponseCode(200)
                .setBody("""{"devices":[{"addresses":["100.64.0.1"]}]}"""),
        )
        server.enqueue(
            MockResponse().setResponseCode(200)
                .setBody("""{"devices":[{"addresses":["100.64.0.2"]}]}"""),
        )
        val client = client(nowMs = { now })

        val first = client.fetchOnlinePeerIpv4s("tskey-api-cache")
        val second = client.fetchOnlinePeerIpv4s("tskey-api-cache")
        assertEquals(first, second)
        assertEquals(1, server.requestCount)

        now += 29_000L
        assertEquals(first, client.fetchOnlinePeerIpv4s("tskey-api-cache"))
        assertEquals(1, server.requestCount)

        now += 1_001L
        val refreshed = client.fetchOnlinePeerIpv4s("tskey-api-cache")
        assertEquals(listOf("100.64.0.2"), refreshed.map { it.hostAddress })
        assertEquals(2, server.requestCount)
    }
}
