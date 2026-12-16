package io.w4y.fabrik.android.links

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class DeepLinkAndExternalLinkTest {
    private val pairCode = "fbk-" + "a".repeat(26)
    private val validLink = "fabrik://pair?u=wss%3A%2F%2F100.64.0.10%3A7420" +
        "&fp=" + "ab".repeat(32) + "&c=$pairCode"

    @Test
    fun deepLinkRouterAcceptsPairLinksAndTrimsWhitespace() {
        assertEquals(validLink, DeepLinkRouter.filterPairLink("  $validLink  "))
        val upper = validLink.replace("fabrik://pair", "FABRIK://PAIR")
        assertEquals(upper, DeepLinkRouter.filterPairLink(upper))
    }

    @Test
    fun deepLinkRouterIgnoresUnrelatedIntentsAndSchemes() {
        assertNull(DeepLinkRouter.filterPairLink(null))
        assertNull(DeepLinkRouter.filterPairLink(""))
        assertNull(DeepLinkRouter.filterPairLink("   "))
        assertNull(DeepLinkRouter.filterPairLink("https://example.com/pair?x=1"))
        assertNull(DeepLinkRouter.filterPairLink("fabrik://connect?x=1"))
        assertNull(DeepLinkRouter.filterPairLink("fabrik://pairing?x=1"))
        assertNull(DeepLinkRouter.filterPairLink("not a uri"))
        assertNull(DeepLinkRouter.extractPairLink(null))
    }

    @Test
    fun externalLinkPolicyAllowsOnlyHttpAndHttps() {
        assertTrue(ExternalLinkPolicy.isSafeExternalUrl("https://fabrik.dev/docs"))
        assertTrue(ExternalLinkPolicy.isSafeExternalUrl("http://localhost:7420/health?ok=1#top"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("javascript:alert(1)"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("file:///etc/passwd"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("content://io.w4y.fabrik/file"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("intent://scan/#Intent;scheme=zxing;end"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl(""))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("   "))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("https://"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("ftp://example.com/file"))
        assertFalse(ExternalLinkPolicy.isSafeExternalUrl("//example.com/no-scheme"))
    }
}
