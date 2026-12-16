package io.w4y.fabrik.core.network

import io.w4y.fabrik.core.network.pairing.PairedCredentials
import io.w4y.fabrik.core.network.ws.FabrikConnectionConfig
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class TokenRedactionTest {
    private val secret = "tok-super-secret-value"

    @Test
    fun fabrikConnectionConfigToStringMasksBearerToken() {
        val text = FabrikConnectionConfig(
            envId = "env-1",
            wssUrl = "wss://100.64.0.10:7420",
            fingerprint = "ab".repeat(32),
            token = secret,
        ).toString()

        assertFalse(text.contains(secret))
        assertTrue(text.contains("token=***"))
        assertTrue(text.contains("env-1"))
    }

    @Test
    fun pairedCredentialsToStringMasksBearerToken() {
        val text = PairedCredentials(
            wssUrl = "wss://100.64.0.10:7420",
            host = "100.64.0.10",
            port = 7420,
            fingerprint = "ab".repeat(32),
            token = secret,
            serverId = "srv-1",
        ).toString()

        assertFalse(text.contains(secret))
        assertTrue(text.contains("token=***"))
        assertTrue(text.contains("srv-1"))
    }
}
