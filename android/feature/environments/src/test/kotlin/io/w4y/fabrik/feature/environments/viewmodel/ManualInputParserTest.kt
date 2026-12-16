package io.w4y.fabrik.feature.environments.viewmodel

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs

class ManualInputParserTest {
    @Test
    fun parsesBareHostPort() {
        val result = ManualInputParser.parse("100.64.0.1:7420")
        assertEquals(ManualInputParseResult.Endpoint("100.64.0.1", 7420, explicitPort = true), result)
    }

    @Test
    fun defaultsMissingPortTo7420() {
        assertEquals(
            ManualInputParseResult.Endpoint("100.64.0.1", 7420, explicitPort = false),
            ManualInputParser.parse("100.64.0.1"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("tailscale-box", 7420, explicitPort = false),
            ManualInputParser.parse("wss://tailscale-box"),
        )
    }

    @Test
    fun reportsExplicitPortForNamesAndIps() {
        assertEquals(
            ManualInputParseResult.Endpoint("my-pc", 7420, explicitPort = false),
            ManualInputParser.parse("my-pc"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("my-pc", 9001, explicitPort = true),
            ManualInputParser.parse("my-pc:9001"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("100.64.1.2", 7420, explicitPort = false),
            ManualInputParser.parse("100.64.1.2"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("100.64.1.2", 8443, explicitPort = true),
            ManualInputParser.parse("100.64.1.2:8443"),
        )
    }

    @Test
    fun acceptsWssAndHttpsSchemes() {
        assertEquals(
            ManualInputParseResult.Endpoint("100.64.0.1", 7443, explicitPort = true),
            ManualInputParser.parse("wss://100.64.0.1:7443"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("100.64.0.1", 8443, explicitPort = true),
            ManualInputParser.parse("HTTPS://100.64.0.1:8443"),
        )
    }

    @Test
    fun parsesBracketedIpv6() {
        assertEquals(
            ManualInputParseResult.Endpoint("fd7a::1", 7420, explicitPort = true),
            ManualInputParser.parse("[fd7a::1]:7420"),
        )
        assertEquals(
            ManualInputParseResult.Endpoint("fd7a::1", 7420, explicitPort = false),
            ManualInputParser.parse("[fd7a::1]"),
        )
    }

    @Test
    fun acceptsPastedPairLink() {
        val raw = "  fabrik://pair?u=wss%3A%2F%2F100.64.0.1%3A7420&fp=ab&c=fbk-abc  "
        assertEquals(ManualInputParseResult.PairLink(raw.trim()), ManualInputParser.parse(raw))
    }

    @Test
    fun rejectsEmptyUnsupportedSchemeAndBadPorts() {
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("   "))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("ws://100.64.0.1:7420"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("http://100.64.0.1:7420"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("100.64.0.1:70000"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("100.64.0.1:abc"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("not a host"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("100.64.0.1:7420/path"))
        assertIs<ManualInputParseResult.Failure>(ManualInputParser.parse("user@100.64.0.1:7420"))
    }
}
