package io.w4y.fabrik.core.network.discovery

import java.net.InetAddress
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class TailscaleNetworkTest {
    @Test
    fun parsesOnlyCgnatIpv4Literals() {
        assertEquals("100.64.0.1", TailscaleNetwork.parseTailscaleIpv4("100.64.0.1")?.hostAddress)
        assertNotNull(TailscaleNetwork.parseTailscaleIpv4("100.127.255.254"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("100.63.255.255"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("100.128.0.1"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("192.168.1.5"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("my-pc"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("100.64.1"))
        assertNull(TailscaleNetwork.parseTailscaleIpv4("100.64.1.999"))
        assertTrue(TailscaleNetwork.isTailscaleIpv4Host("100.64.1.2"))
        assertFalse(TailscaleNetwork.isTailscaleIpv4Host("10.0.0.1"))
    }

    @Test
    fun recognizesTailscaleIpv4AndIpv6Addresses() {
        assertTrue(TailscaleNetwork.isTailscaleIpv4(InetAddress.getByName("100.64.0.1")))
        assertFalse(TailscaleNetwork.isTailscaleIpv4(InetAddress.getByName("8.8.8.8")))
        assertTrue(TailscaleNetwork.isTailscaleIpv6(InetAddress.getByName("fd7a:115c:a1e0::1")))
        assertFalse(TailscaleNetwork.isTailscaleIpv6(InetAddress.getByName("fd7a:115c:a1e1::1")))
        assertFalse(TailscaleNetwork.isTailscaleIpv6(InetAddress.getByName("100.64.0.1")))
    }
}
