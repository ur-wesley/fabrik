package io.w4y.fabrik.core.network.pairing

import io.w4y.fabrik.core.network.tls.FabrikOkHttpFactory
import io.w4y.fabrik.core.network.tls.LeafPinningTls
import io.w4y.fabrik.core.network.tls.TofuTlsProbe
import io.w4y.fabrik.core.protocol.CodeProof
import io.w4y.fabrik.core.protocol.FabrikJson
import io.w4y.fabrik.core.protocol.HexCodec
import io.w4y.fabrik.core.protocol.PairApprovalRequest
import io.w4y.fabrik.core.protocol.PairApprovalResponse
import io.w4y.fabrik.core.protocol.PairApprovalStatus
import io.w4y.fabrik.core.protocol.PairLink
import io.w4y.fabrik.core.protocol.PairLinkParser
import io.w4y.fabrik.core.protocol.PairPollResponse
import io.w4y.fabrik.core.protocol.PairRedeemRequest
import io.w4y.fabrik.core.protocol.PakeFinishRequest
import io.w4y.fabrik.core.protocol.PakeFinishResponse
import io.w4y.fabrik.core.protocol.PakeStartRequest
import io.w4y.fabrik.core.protocol.PakeStartResponse
import io.w4y.fabrik.core.protocol.PublicDevice
import io.w4y.fabrik.core.protocol.SasCode
import io.w4y.fabrik.core.protocol.ShortPairCode
import io.w4y.fabrik.core.protocol.Spake2P256
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.security.SecureRandom
import java.util.Locale

/**
 * HTTP pairing client for a Fabrik remote server.
 *
 * Every request runs over TLS 1.3 pinned to the server's leaf SHA-256 fingerprint. Console-code
 * pairing and interactive approval learn the fingerprint with a trust-on-first-use probe first.
 * Methods throw the typed [PairingException] hierarchy on failure.
 */
class FabrikPairingClient(
    private val timeouts: FabrikOkHttpFactory.Timeouts = FabrikOkHttpFactory.Timeouts.DEFAULT,
    /** Pause after a fast `pending` poll reply, so a misbehaving server cannot cause a hot loop. */
    private val pendingPollDelayMs: Long = 500L,
    private val approvalLifetimeMs: Long = 120_000L,
    private val retryMinMs: Long = 250L,
    private val retryMaxMs: Long = 4_000L,
    private val pinnedClientFactory: (String, FabrikOkHttpFactory.Timeouts) -> OkHttpClient =
        { fingerprint, timeouts -> FabrikOkHttpFactory.pinned(fingerprint, timeouts) },
) {
    /**
     * Redeems a parsed `fabrik://pair` link: `POST /v1/pair` with `CodeProof(code, fingerprint)`.
     * The certificate is pinned to [PairLink.fingerprint].
     */
    suspend fun redeemPairLink(
        pairLink: PairLink,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials = withContext(Dispatchers.IO) {
        val fingerprint = LeafPinningTls.normalizeFingerprint(pairLink.fingerprint)
        val proof = CodeProof.compute(pairLink.code, fingerprint)
        redeemPinned(
            host = pairLink.host,
            port = pairLink.port,
            wssUrl = pairLink.wssUrl,
            fingerprint = fingerprint,
            proof = proof,
            deviceName = deviceName,
            deviceId = deviceId,
        )
    }

    /**
     * Redeems a one-time code the user read from a headless server's console. A pasted
     * `fabrik://pair` link is parsed and redeemed as a pair link, a six-digit short code runs the
     * SPAKE2 PAKE handshake, and a legacy `fbk-…` code uses the CodeProof flow. When
     * [knownFingerprint] is null the fingerprint is learned with a TLS 1.3 TOFU probe and bound
     * to the pairing proof; every subsequent request is pinned to that fingerprint.
     */
    suspend fun redeemConsoleCode(
        host: String,
        port: Int,
        code: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String? = null,
    ): PairedCredentials {
        val trimmed = code.trim()
        if (trimmed.startsWith(PAIR_LINK_PREFIX, ignoreCase = true)) {
            return redeemPairLink(PairLinkParser.parse(trimmed), deviceName, deviceId)
        }
        if (ShortPairCode.isValid(trimmed)) {
            return redeemShortCode(host, port, trimmed, deviceName, deviceId, knownFingerprint)
        }
        return redeemConsoleProof(host, port, trimmed, deviceName, deviceId, knownFingerprint)
    }

    private suspend fun redeemConsoleProof(
        host: String,
        port: Int,
        code: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String?,
    ): PairedCredentials = withContext(Dispatchers.IO) {
        val normalizedCode = normalizePairCode(code)
        val fingerprint = knownFingerprint
            ?.let(LeafPinningTls::normalizeFingerprint)
            ?: probeFingerprint(host, port)
        val proof = CodeProof.compute(normalizedCode, fingerprint)
        redeemPinned(
            host = host,
            port = port,
            wssUrl = PairingEndpoints.wssUrl(host, port),
            fingerprint = fingerprint,
            proof = proof,
            deviceName = deviceName,
            deviceId = deviceId,
        )
    }

    /**
     * Redeems a six-digit short code printed on a headless server's console with the SPAKE2
     * PAKE handshake (`POST /v1/pair/pake/start` then `POST /v1/pair/pake/finish`). Both requests
     * share one TLS 1.3 client pinned to the server fingerprint, and credentials are returned
     * only after the server's confirmation is verified in constant time.
     */
    suspend fun redeemShortCode(
        host: String,
        port: Int,
        shortCode: String,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String? = null,
    ): PairedCredentials = withContext(Dispatchers.IO) {
        val normalizedCode = ShortPairCode.normalize(shortCode)
            ?: throw PairingException.InvalidCode("short pair code must be six digits")
        val fingerprint = knownFingerprint
            ?.let(LeafPinningTls::normalizeFingerprint)
            ?: probeFingerprint(host, port)
        val wssUrl = PairingEndpoints.wssUrl(host, port)
        val clientState = Spake2P256.clientStart(normalizedCode, fingerprint)
        val client = pinnedClientFactory(fingerprint, timeouts)
        try {
            val finish = runPakeExchange(
                client = client,
                httpsBase = PairingEndpoints.httpsBase(wssUrl),
                fingerprint = fingerprint,
                clientState = clientState,
                deviceName = deviceName,
                deviceId = deviceId,
            )
            credentialsFromPake(finish, wssUrl, host, port, fingerprint, deviceName, deviceId)
        } finally {
            releaseClient(client)
        }
    }

    private suspend fun runPakeExchange(
        client: OkHttpClient,
        httpsBase: String,
        fingerprint: String,
        clientState: Spake2P256.ClientState,
        deviceName: String,
        deviceId: String,
    ): PakeFinishResponse {
        val start = pakeStart(client, httpsBase, fingerprint, clientState, deviceName, deviceId)
        if (start.pakeId.isEmpty()) {
            throw PairingException.ProtocolError("pake start reply is missing pake_id")
        }
        val serverShare = decodeServerShare(start.serverShare)
        val (clientConfirm, expectedServerConfirm) = computeClientConfirm(clientState, serverShare)
        val finish = pakeFinish(client, httpsBase, fingerprint, start.pakeId, clientConfirm)
        if (!Spake2P256.constantTimeEquals(finish.serverConfirm, expectedServerConfirm)) {
            throw PairingException.ProtocolError("server PAKE confirmation mismatch")
        }
        return finish
    }

    private suspend fun pakeStart(
        client: OkHttpClient,
        httpsBase: String,
        fingerprint: String,
        clientState: Spake2P256.ClientState,
        deviceName: String,
        deviceId: String,
    ): PakeStartResponse {
        val body = FabrikJson.encodeToString(
            PakeStartRequest.serializer(),
            PakeStartRequest(
                deviceName = deviceName,
                deviceId = deviceId,
                clientShare = clientState.clientShareHex,
            ),
        )
        val request = Request.Builder()
            .url(httpsBase + "/v1/pair/pake/start")
            .post(body.toRequestBody(JSON_MEDIA_TYPE))
            .build()
        val response = execute(client, request, fingerprint)
        return response.use { resp ->
            when (resp.code) {
                HTTP_OK -> parsePakeStartResponse(readReplyText(resp))
                else -> throw pakeStartFailure(resp.code)
            }
        }
    }

    private fun pakeStartFailure(code: Int): PairingException = when (code) {
        HTTP_TOO_MANY_REQUESTS -> PairingException.RateLimited()
        HTTP_UNAUTHORIZED, HTTP_NOT_FOUND -> PairingException.InvalidCode()
        else -> pakeHttpFailure(code, "pair pake start")
    }

    private suspend fun pakeFinish(
        client: OkHttpClient,
        httpsBase: String,
        fingerprint: String,
        pakeId: String,
        clientConfirm: String,
    ): PakeFinishResponse {
        val body = FabrikJson.encodeToString(
            PakeFinishRequest.serializer(),
            PakeFinishRequest(pakeId = pakeId, clientConfirm = clientConfirm),
        )
        val request = Request.Builder()
            .url(httpsBase + "/v1/pair/pake/finish")
            .post(body.toRequestBody(JSON_MEDIA_TYPE))
            .build()
        val response = execute(client, request, fingerprint)
        return response.use { resp ->
            when (resp.code) {
                HTTP_OK -> parsePakeFinishResponse(readReplyText(resp))
                else -> throw pakeFinishFailure(resp.code)
            }
        }
    }

    private fun pakeFinishFailure(code: Int): PairingException = when (code) {
        HTTP_TOO_MANY_REQUESTS -> PairingException.RateLimited()
        HTTP_UNAUTHORIZED -> PairingException.InvalidCode()
        else -> pakeHttpFailure(code, "pair pake finish")
    }

    private fun pakeHttpFailure(code: Int, what: String): PairingException =
        PairingException.ProtocolError("$what failed: HTTP $code")

    private fun decodeServerShare(hex: String): ByteArray = try {
        HexCodec.decode(hex.trim())
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("pake start reply has an invalid server_share", e)
    }

    private fun computeClientConfirm(
        clientState: Spake2P256.ClientState,
        serverShare: ByteArray,
    ): Pair<String, String> = try {
        Spake2P256.clientFinish(clientState, serverShare)
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("server share is not a valid P-256 point", e)
    }

    private fun credentialsFromPake(
        finish: PakeFinishResponse,
        wssUrl: String,
        host: String,
        port: Int,
        fingerprint: String,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials {
        if (finish.token.isEmpty() || finish.serverId.isEmpty()) {
            throw PairingException.ProtocolError("pairing reply is missing token or server_id")
        }
        return PairedCredentials(
            wssUrl = wssUrl,
            host = host,
            port = port,
            fingerprint = fingerprint,
            token = finish.token,
            device = finish.device ?: PublicDevice(id = deviceId, name = deviceName),
            serverId = finish.serverId,
        )
    }

    /**
     * Opens a pairing request (`POST /v1/pair/request`).
     *
     * - HTTP 200: returns [ApprovalStartResult.Interactive] with the six-digit SAS computed from
     *   the fresh client nonce, the server nonce and the server fingerprint.
     * - HTTP 202 / 501 with `code_logged: true`: returns [ApprovalStartResult.ConsoleCodeLogged].
     * - HTTP 501 without `code_logged`: returns [ApprovalStartResult.Unavailable].
     * - HTTP 429: throws [PairingException.RateLimited].
     */
    suspend fun startApproval(
        host: String,
        port: Int,
        deviceName: String,
        deviceId: String,
        knownFingerprint: String? = null,
    ): ApprovalStartResult = withContext(Dispatchers.IO) {
        val fingerprint = knownFingerprint
            ?.let(LeafPinningTls::normalizeFingerprint)
            ?: probeFingerprint(host, port)
        val wssUrl = PairingEndpoints.wssUrl(host, port)
        val clientNonce = randomNonce()
        val body = FabrikJson.encodeToString(
            PairApprovalRequest.serializer(),
            PairApprovalRequest(
                deviceName = deviceName,
                deviceId = deviceId,
                clientNonce = HexCodec.encode(clientNonce),
            ),
        )
        val client = pinnedClientFactory(fingerprint, timeouts)
        try {
            val request = Request.Builder()
                .url(PairingEndpoints.httpsBase(wssUrl) + "/v1/pair/request")
                .post(body.toRequestBody(JSON_MEDIA_TYPE))
                .build()
            val response = execute(client, request, fingerprint)
            response.use { resp -> mapApprovalReply(resp, clientNonce, fingerprint, host, port, wssUrl) }
        } finally {
            releaseClient(client)
        }
    }

    /**
     * Long-polls `GET /v1/pair/request/{id}` over pinned TLS 1.3 until the request is approved,
     * denied, expired or the calling coroutine is cancelled. Transient network errors are retried
     * with backoff until the two-minute request lifetime ends.
     */
    suspend fun awaitApproval(pending: ApprovalStartResult.Interactive): PairedCredentials =
        withContext(Dispatchers.IO) {
            val (host, port) = PairingEndpoints.hostPort(pending.wssUrl)
            val httpsBase = PairingEndpoints.httpsBase(pending.wssUrl)
            val client = pinnedClientFactory(pending.fingerprint, timeouts)
            val deadlineNanos = System.nanoTime() + approvalLifetimeMs * NANOS_PER_MILLI
            var backoffMs = retryMinMs
            var credentials: PairedCredentials? = null
            try {
                while (credentials == null) {
                    val step = awaitApprovalStep(
                        client = client,
                        httpsBase = httpsBase,
                        pending = pending,
                        host = host,
                        port = port,
                        deadlineNanos = deadlineNanos,
                        backoffMs = backoffMs,
                    )
                    when (step) {
                        is ApprovalStep.Done -> credentials = step.credentials
                        is ApprovalStep.Wait -> {
                            delay(step.delayMs)
                            backoffMs = step.nextBackoffMs
                        }
                    }
                }
                checkNotNull(credentials)
            } finally {
                releaseClient(client)
            }
        }

    private suspend fun awaitApprovalStep(
        client: OkHttpClient,
        httpsBase: String,
        pending: ApprovalStartResult.Interactive,
        host: String,
        port: Int,
        deadlineNanos: Long,
        backoffMs: Long,
    ): ApprovalStep {
        val pollStartNanos = System.nanoTime()
        val reply = try {
            pollOnce(client, httpsBase, pending)
        } catch (_: PairingException.Unreachable) {
            null
        }
        if (reply == null) {
            checkDeadline(deadlineNanos, backoffMs)
            return ApprovalStep.Wait(backoffMs, (backoffMs * 2).coerceAtMost(retryMaxMs))
        }
        return when (reply.status) {
            PairApprovalStatus.PENDING -> {
                val elapsedMs = (System.nanoTime() - pollStartNanos) / NANOS_PER_MILLI
                val waitMs = if (elapsedMs < FAST_REPLY_MS) pendingPollDelayMs else 0L
                if (waitMs > 0) checkDeadline(deadlineNanos, waitMs)
                ApprovalStep.Wait(waitMs.coerceAtLeast(0L), retryMinMs)
            }
            PairApprovalStatus.APPROVED -> ApprovalStep.Done(credentialsFromPoll(reply, pending, host, port))
            else -> throw pollStatusException(reply.status)
        }
    }

    private fun pollStatusException(status: String): PairingException = when (status) {
        PairApprovalStatus.DENIED -> PairingException.Denied()
        PairApprovalStatus.EXPIRED -> PairingException.Expired()
        else -> PairingException.ProtocolError("unknown approval status: $status")
    }

    private suspend fun pollOnce(
        client: OkHttpClient,
        httpsBase: String,
        pending: ApprovalStartResult.Interactive,
    ): PairPollResponse {
        val id = URLEncoder.encode(pending.requestId, StandardCharsets.UTF_8.name())
        val request = Request.Builder()
            .url("$httpsBase/v1/pair/request/$id")
            .get()
            .build()
        val response = execute(client, request, pending.fingerprint)
        return response.use { resp ->
            when (resp.code) {
                HTTP_OK -> parsePollReply(readReplyText(resp))
                else -> throw pollHttpFailure(resp.code)
            }
        }
    }

    private fun pollHttpFailure(code: Int): PairingException = when (code) {
        HTTP_NOT_FOUND -> PairingException.Expired("pairing request is unknown to the server")
        HTTP_TOO_MANY_REQUESTS -> PairingException.RateLimited()
        else -> httpFailure(code, "pair poll")
    }

    private fun mapApprovalReply(
        response: Response,
        clientNonce: ByteArray,
        fingerprint: String,
        host: String,
        port: Int,
        wssUrl: String,
    ): ApprovalStartResult {
        val code = response.code
        if (code == HTTP_OK) {
            val reply = parseApprovalResponse(readReplyText(response))
            val serverNonce = decodeNonce(reply.serverNonce)
            if (reply.requestId.isEmpty() || serverNonce == null) {
                throw PairingException.ProtocolError("approval reply is missing request_id or server_nonce")
            }
            val sas = SasCode.compute(clientNonce, serverNonce, fingerprint)
            return ApprovalStartResult.Interactive(
                requestId = reply.requestId,
                sasCode = sas,
                fingerprint = fingerprint,
                wssUrl = wssUrl,
                shortCodeAvailable = reply.shortCodeAvailable,
            )
        }
        if (code == HTTP_ACCEPTED) {
            val reply = parseApprovalResponse(readReplyText(response))
            if (reply.codeLogged) {
                return ApprovalStartResult.ConsoleCodeLogged(host, port, fingerprint, wssUrl)
            }
        }
        if (code == HTTP_NOT_IMPLEMENTED) {
            val text = readReplyText(response)
            val reply = parseApprovalResponse(text)
            return if (reply.codeLogged) {
                ApprovalStartResult.ConsoleCodeLogged(host, port, fingerprint, wssUrl)
            } else {
                ApprovalStartResult.Unavailable(readErrorCode(text))
            }
        }
        throw approvalHttpFailure(code)
    }

    private fun approvalHttpFailure(code: Int): PairingException = when (code) {
        HTTP_ACCEPTED -> PairingException.ProtocolError("expected a code_logged approval reply")
        HTTP_TOO_MANY_REQUESTS -> PairingException.RateLimited()
        else -> httpFailure(code, "pair request")
    }

    private suspend fun redeemPinned(
        host: String,
        port: Int,
        wssUrl: String,
        fingerprint: String,
        proof: String,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials {
        val client = pinnedClientFactory(fingerprint, timeouts)
        try {
            val body = FabrikJson.encodeToString(
                PairRedeemRequest.serializer(),
                PairRedeemRequest(proof = proof, deviceName = deviceName, deviceId = deviceId),
            )
            val request = Request.Builder()
                .url(PairingEndpoints.httpsBase(wssUrl) + "/v1/pair")
                .post(body.toRequestBody(JSON_MEDIA_TYPE))
                .build()
            val response = execute(client, request, fingerprint)
            return response.use { resp ->
                when (resp.code) {
                    HTTP_OK -> credentialsFromRedeem(resp, wssUrl, host, port, fingerprint, deviceName, deviceId)
                    else -> throw redeemHttpFailure(resp.code)
                }
            }
        } finally {
            releaseClient(client)
        }
    }

    private fun redeemHttpFailure(code: Int): PairingException = when (code) {
        HTTP_FORBIDDEN -> PairingException.InvalidCode()
        HTTP_TOO_MANY_REQUESTS -> PairingException.RateLimited()
        else -> httpFailure(code, "pairing")
    }

    private fun credentialsFromRedeem(
        response: Response,
        wssUrl: String,
        host: String,
        port: Int,
        fingerprint: String,
        deviceName: String,
        deviceId: String,
    ): PairedCredentials {
        val reply = parseRedeemReply(readReplyText(response))
        if (reply.token.isEmpty() || reply.serverId.isEmpty()) {
            throw PairingException.ProtocolError("pairing reply is missing token or server_id")
        }
        return PairedCredentials(
            wssUrl = wssUrl,
            host = host,
            port = port,
            fingerprint = fingerprint,
            token = reply.token,
            device = reply.device ?: PublicDevice(id = deviceId, name = deviceName),
            serverId = reply.serverId,
        )
    }

    private fun credentialsFromPoll(
        reply: PairPollResponse,
        pending: ApprovalStartResult.Interactive,
        host: String,
        port: Int,
    ): PairedCredentials {
        if (reply.token.isEmpty() || reply.serverId.isEmpty()) {
            throw PairingException.ProtocolError("approved reply is missing token or server_id")
        }
        return PairedCredentials(
            wssUrl = pending.wssUrl,
            host = host,
            port = port,
            fingerprint = pending.fingerprint,
            token = reply.token,
            device = reply.device ?: PublicDevice(),
            serverId = reply.serverId,
        )
    }

    private suspend fun probeFingerprint(host: String, port: Int): String = try {
        TofuTlsProbe.probe(host, port, timeouts.connectTimeoutMs)
    } catch (e: IOException) {
        throw PairingException.Unreachable(
            "could not reach server at $host:$port: ${e.message ?: e.javaClass.simpleName}",
            e,
        )
    }

    private fun normalizePairCode(code: String): String {
        val normalized = code.trim().lowercase(Locale.ROOT)
        if (!PAIR_CODE_REGEX.matches(normalized)) {
            throw PairingException.InvalidCode("pair code must be a fbk- pairing code")
        }
        return normalized
    }

    private fun randomNonce(): ByteArray =
        ByteArray(APPROVAL_NONCE_BYTES).also { SecureRandom().nextBytes(it) }

    private fun decodeNonce(hex: String): ByteArray? {
        val bytes = try {
            HexCodec.decode(hex.trim().lowercase(Locale.ROOT))
        } catch (_: IllegalArgumentException) {
            return null
        }
        return bytes.takeIf { it.size == APPROVAL_NONCE_BYTES }
    }

    private fun parseRedeemReply(text: String): PairRedeemReply = try {
        FabrikJson.decodeFromString(PairRedeemReply.serializer(), text)
    } catch (e: SerializationException) {
        throw PairingException.ProtocolError("pairing reply is not valid JSON", e)
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("pairing reply is not valid JSON", e)
    }

    private fun parseApprovalResponse(text: String): PairApprovalResponse {
        if (text.isBlank()) return PairApprovalResponse()
        return try {
            FabrikJson.decodeFromString(PairApprovalResponse.serializer(), text)
        } catch (e: SerializationException) {
            throw PairingException.ProtocolError("approval reply is not valid JSON", e)
        } catch (e: IllegalArgumentException) {
            throw PairingException.ProtocolError("approval reply is not valid JSON", e)
        }
    }

    private fun parsePollReply(text: String): PairPollResponse = try {
        FabrikJson.decodeFromString(PairPollResponse.serializer(), text)
    } catch (e: SerializationException) {
        throw PairingException.ProtocolError("pair poll reply is not valid JSON", e)
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("pair poll reply is not valid JSON", e)
    }

    private fun parsePakeStartResponse(text: String): PakeStartResponse = try {
        FabrikJson.decodeFromString(PakeStartResponse.serializer(), text)
    } catch (e: SerializationException) {
        throw PairingException.ProtocolError("pake start reply is not valid JSON", e)
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("pake start reply is not valid JSON", e)
    }

    private fun parsePakeFinishResponse(text: String): PakeFinishResponse = try {
        FabrikJson.decodeFromString(PakeFinishResponse.serializer(), text)
    } catch (e: SerializationException) {
        throw PairingException.ProtocolError("pake finish reply is not valid JSON", e)
    } catch (e: IllegalArgumentException) {
        throw PairingException.ProtocolError("pake finish reply is not valid JSON", e)
    }

    private fun readErrorCode(text: String): String {
        if (text.isBlank()) return DEFAULT_UNAVAILABLE_REASON
        val parsed = try {
            FabrikJson.parseToJsonElement(text)
        } catch (_: SerializationException) {
            return DEFAULT_UNAVAILABLE_REASON
        } catch (_: IllegalArgumentException) {
            return DEFAULT_UNAVAILABLE_REASON
        }
        val error = (parsed as? JsonObject)?.get("error") as? JsonPrimitive
        return error?.contentOrNull?.takeIf { it.isNotBlank() } ?: DEFAULT_UNAVAILABLE_REASON
    }

    private fun readReplyText(response: Response): String = try {
        response.body?.string().orEmpty()
    } catch (e: IOException) {
        throw PairingException.Unreachable("could not read server reply", e)
    }

    private suspend fun execute(
        client: OkHttpClient,
        request: Request,
        expectedFingerprint: String,
    ): Response = try {
        client.newCall(request).awaitResponse()
    } catch (e: IOException) {
        val mismatch = LeafPinningTls.findPinMismatch(e)
        if (mismatch != null) {
            throw PairingException.PinMismatch(expectedFingerprint, mismatch.actual)
        }
        throw PairingException.Unreachable(
            "could not reach server: ${e.message ?: e.javaClass.simpleName}",
            e,
        )
    }

    private fun httpFailure(code: Int, what: String): PairingException {
        val message = "$what failed: HTTP $code"
        return if (code in HTTP_SERVER_ERROR_MIN..HTTP_SERVER_ERROR_MAX) {
            PairingException.Unreachable(message)
        } else {
            PairingException.ProtocolError(message)
        }
    }

    private fun checkDeadline(deadlineNanos: Long, waitMs: Long) {
        val remainingMs = (deadlineNanos - System.nanoTime()) / NANOS_PER_MILLI
        if (remainingMs <= 0 || waitMs > remainingMs) {
            throw PairingException.Expired()
        }
    }

    private fun releaseClient(client: OkHttpClient) {
        client.connectionPool.evictAll()
        client.dispatcher.executorService.shutdown()
    }

    private companion object {
        val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
        val PAIR_CODE_REGEX = Regex("^fbk-[a-z2-7]{26}$")
        const val PAIR_LINK_PREFIX = "fabrik://"
        const val APPROVAL_NONCE_BYTES = 32
        const val HTTP_OK = 200
        const val HTTP_ACCEPTED = 202
        const val HTTP_UNAUTHORIZED = 401
        const val HTTP_FORBIDDEN = 403
        const val HTTP_NOT_FOUND = 404
        const val HTTP_TOO_MANY_REQUESTS = 429
        const val HTTP_NOT_IMPLEMENTED = 501
        const val HTTP_SERVER_ERROR_MIN = 500
        const val HTTP_SERVER_ERROR_MAX = 599
        const val FAST_REPLY_MS = 1_000L
        const val NANOS_PER_MILLI = 1_000_000L
        const val DEFAULT_UNAVAILABLE_REASON = "approval_unavailable"
    }
}

/** 200 body of `POST /v1/pair`; includes the public device the server created. */
@Serializable
private data class PairRedeemReply(
    val token: String = "",
    @SerialName("server_id") val serverId: String = "",
    val device: PublicDevice? = null,
)

private sealed interface ApprovalStep {
    data class Done(val credentials: PairedCredentials) : ApprovalStep

    data class Wait(val delayMs: Long, val nextBackoffMs: Long) : ApprovalStep
}
