package io.w4y.fabrik.core.protocol

import java.net.URI
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotEquals
import kotlin.test.assertTrue

class PairingFixtureTest {
    private val fingerprint =
        "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"

    @Test
    fun codeProofVectorsMatchGo() {
        val root = ProtocolFixtures.json("pairing.json")
        assertEquals(ProtocolConstants.PROTOCOL_VERSION, root.int("protocol_version"))
        val vectors = root.getValue("code_proof").jsonArray
        assertTrue(vectors.isNotEmpty())
        for (element in vectors) {
            val vector = element.jsonObject
            val name = vector.string("name")
            val expected = vector.string("proof")
            val actual = CodeProof.compute(vector.string("code"), vector.string("fingerprint"))
            assertEquals(expected, actual, "code_proof $name")
        }
    }

    @Test
    fun sasVectorsMatchGo() {
        val vectors = ProtocolFixtures.json("pairing.json").getValue("sas").jsonArray
        assertTrue(vectors.isNotEmpty())
        for (element in vectors) {
            val vector = element.jsonObject
            val name = vector.string("name")
            val clientNonce = HexCodec.decode(vector.string("client_nonce_hex"))
            val serverNonce = HexCodec.decode(vector.string("server_nonce_hex"))
            val actual = SasCode.compute(clientNonce, serverNonce, vector.string("fingerprint"))
            assertEquals(vector.string("sas"), actual, "sas $name")
        }
    }

    @Test
    fun pairLinkVectorsRoundTrip() {
        val vectors = ProtocolFixtures.json("pairing.json").getValue("pair_links").jsonArray
        assertTrue(vectors.isNotEmpty())
        for (element in vectors) {
            val vector = element.jsonObject
            val name = vector.string("name")
            val expectedUrl = vector.string("wss_url")
            val expectedFingerprint = vector.string("fingerprint")
            val expectedCode = vector.string("code")
            val linkText = vector.string("link")
            val parsed = vector.obj("parsed")

            assertEquals(
                linkText,
                PairLinkParser.format(expectedUrl, expectedFingerprint, expectedCode),
                "format $name",
            )
            val link = PairLinkParser.parse(linkText)
            assertEquals(parsed.string("url"), link.wssUrl, "url $name")
            assertEquals(parsed.string("fingerprint"), link.fingerprint, "fingerprint $name")
            assertEquals(parsed.string("code"), link.code, "code $name")
            val uri = URI(parsed.string("url"))
            assertEquals(uri.host, link.host, "host $name")
            assertEquals(uri.port, link.port, "port $name")
            assertEquals(linkText, PairLinkParser.format(link), "format(link) $name")
        }
    }

    @Test
    fun codeNormalizationMatchesGo() {
        val canonical = CodeProof.compute("fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa", fingerprint)
        assertEquals(canonical, CodeProof.compute("  FBK-AAAAAAAAAAAAAAAAAAAAAAAAAA  ", fingerprint))
        assertEquals(canonical, CodeProof.compute("\tfbk-aaaaaaaaaaaaaaaaaaaaaaaaaa\n", fingerprint))
        assertNotEquals(canonical, CodeProof.compute("fbk-bbbbbbbbbbbbbbbbbbbbbbbbbb", fingerprint))
    }

    @Test
    fun hexCodecRoundTripsAndValidates() {
        val bytes = ByteArray(32) { (it * 7 + 3).toByte() }
        val encoded = HexCodec.encode(bytes)
        assertEquals(64, encoded.length)
        assertTrue(bytes.contentEquals(HexCodec.decode(encoded)))
        assertTrue(bytes.contentEquals(HexCodec.decode(encoded.uppercase())))
        assertEquals(fingerprint, HexCodec.normalizeFingerprint("  ${fingerprint.uppercase()}  "))
        assertTrue(HexCodec.isValidFingerprint(fingerprint.uppercase()))
        assertFalse(HexCodec.isValidFingerprint(fingerprint.dropLast(1)))
        assertFalse(HexCodec.isValidFingerprint("z".repeat(64)))
        assertFailsWith<IllegalArgumentException> { HexCodec.decode("abc") }
        assertFailsWith<IllegalArgumentException> { HexCodec.decode("zz") }
    }

    @Test
    fun parseResultNormalizesUppercaseFingerprint() {
        val link = "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420" +
            "&fp=${fingerprint.uppercase()}&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"
        val parsed = PairLinkParser.parse(link)
        assertEquals(fingerprint, parsed.fingerprint)
        assertEquals("wss://100.64.0.7:7420", parsed.wssUrl)
        assertEquals("100.64.0.7", parsed.host)
        assertEquals(7420, parsed.port)
    }

    @Test
    fun pairLinksWithExtraQueryEntitiesStillParse() {
        val link = "fabrik://pair?u=wss%3A%2F%2Ffabrik.example%3A7420" +
            "&fp=$fingerprint&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa&extra=ignored"
        val parsed = PairLinkParser.parse(link)
        assertEquals("fabrik.example", parsed.host)
        assertEquals(7420, parsed.port)
    }

    @Test
    fun invalidPairLinksAreRejectedWithClearErrors() {
        val base = "u=wss%3A%2F%2F100.64.0.7%3A7420&fp=$fingerprint&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"
        val invalid = listOf(
            "",
            "not a url",
            "https://pair?$base",
            "fabrik://other?$base",
            "fabrik://pair",
            "fabrik://pair?fp=$fingerprint&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=http%3A%2F%2F100.64.0.7%3A7420&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420%2Fpath&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420%3Fx%3D1&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2Fuser%40100.64.0.7%3A7420&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=abcd" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=$fingerprint" +
                "&c=fbk-AAA",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A99999&fp=$fingerprint" +
                "&c=fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa",
            "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=$fingerprint",
        )
        for (link in invalid) {
            val error = assertFailsWith<IllegalArgumentException>("expected rejection: $link") {
                PairLinkParser.parse(link)
            }
            assertTrue(error.message.orEmpty().isNotBlank(), "empty error message for $link")
            assertIs<PairLinkParseResult.Failure>(PairLinkParser.parseResult(link))
        }
    }

    @Test
    fun approvalResponseSupportsInteractiveAndHeadlessShapes() {
        val interactive = FabrikJson.decodeFromString(
            PairApprovalResponse.serializer(),
            """{"request_id":"r-1","server_nonce":"00112233"}""",
        )
        assertTrue(interactive.isInteractive)
        assertFalse(interactive.isCodeLogged)
        assertEquals("r-1", interactive.requestId)
        assertEquals("00112233", interactive.serverNonce)

        val headless = FabrikJson.decodeFromString(
            PairApprovalResponse.serializer(),
            """{"code_logged":true}""",
        )
        assertTrue(headless.isCodeLogged)
        assertFalse(headless.isInteractive)
    }

    @Test
    fun redeemAndPollResponsesDecode() {
        val redeem = FabrikJson.decodeFromString(
            PairRedeemResponse.serializer(),
            """{"token":"fbt_abc","server_id":"srv-1"}""",
        )
        assertEquals("fbt_abc", redeem.token)
        assertEquals("srv-1", redeem.serverId)

        val poll = FabrikJson.decodeFromString(
            PairPollResponse.serializer(),
            """{"status":"approved","token":"fbt_abc","server_id":"srv-1","device":""" +
                """{"id":"device-1","name":"Pixel 9","permissions":{"preset":"work","caps":["view","chat"]}}}""",
        )
        assertEquals(PairApprovalStatus.APPROVED, poll.status)
        assertEquals("fbt_abc", poll.token)
        assertEquals("srv-1", poll.serverId)
        assertEquals("device-1", poll.device?.id)
        assertTrue(poll.device?.permissions?.has(Capability.CHAT) == true)
    }
}
