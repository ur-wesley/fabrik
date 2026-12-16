package io.w4y.fabrik.core.protocol

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ShortPairCodeTest {
    @Test
    fun normalizeStripsAsciiWhitespaceHyphenAndMiddleDot() {
        val cases = mapOf(
            "739418" to "739418",
            "739-418" to "739418",
            " 739 418 " to "739418",
            "739\u00B7418" to "739418",
            "\t739\n-\r418 " to "739418",
            "7\t3\u000B9\u000C4-1\u00B78" to "739418",
            "000-000" to "000000",
            "999 999" to "999999",
        )
        for ((raw, expected) in cases) {
            assertEquals(expected, ShortPairCode.normalize(raw), "normalize $raw")
        }
    }

    @Test
    fun normalizeRejectsMalformedCodes() {
        val invalid = listOf(
            "",
            "73941",
            "7394189",
            "739-41a",
            "739_418",
            "739/418",
            "739.418",
            "739\u00A0418",
            "\uFF1739418",
        )
        for (raw in invalid) {
            assertNull(ShortPairCode.normalize(raw), "expected rejection for $raw")
        }
    }

    @Test
    fun formatGroupsSixDigits() {
        assertEquals("739-418", ShortPairCode.format("739418"))
        assertEquals("000-000", ShortPairCode.format("000000"))
        assertEquals("999-999", ShortPairCode.format("999999"))
        val normalized = requireNotNull(ShortPairCode.normalize(" 739 418 "))
        assertEquals("739-418", ShortPairCode.format(normalized))
    }

    @Test
    fun formatRejectsInvalidDigits() {
        val invalid = listOf("", "73941", "7394189", "739-418", "abcdef", "73941a")
        for (raw in invalid) {
            assertFailsWith<IllegalArgumentException>("format should reject $raw") {
                ShortPairCode.format(raw)
            }
        }
    }

    @Test
    fun isValidAcceptsNormalizedAndFormattedCodes() {
        assertTrue(ShortPairCode.isValid("739418"))
        assertTrue(ShortPairCode.isValid("739-418"))
        assertTrue(ShortPairCode.isValid(" 739\u00B7418 "))
        assertFalse(ShortPairCode.isValid("73941"))
        assertFalse(ShortPairCode.isValid("739-41a"))
        assertFalse(ShortPairCode.isValid("739\u00A0418"))
    }
}
