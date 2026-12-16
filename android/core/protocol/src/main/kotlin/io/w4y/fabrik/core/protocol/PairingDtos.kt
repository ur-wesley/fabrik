package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** Body of POST /v1/pair. The raw pair code is never sent; [proof] answers for it. */
@Serializable
data class PairRedeemRequest(
    val proof: String,
    @SerialName("device_name") val deviceName: String,
    @SerialName("device_id") val deviceId: String,
)

/** 200 body of POST /v1/pair. */
@Serializable
data class PairRedeemResponse(
    val token: String = "",
    @SerialName("server_id") val serverId: String = "",
)

/** Body of POST /v1/pair/request. */
@Serializable
data class PairApprovalRequest(
    @SerialName("device_name") val deviceName: String,
    @SerialName("device_id") val deviceId: String,
    @SerialName("client_nonce") val clientNonce: String,
)

/**
 * Reply to POST /v1/pair/request. A GUI host answers 200 with [requestId] and [serverNonce]
 * for interactive approval; a headless host answers 202 (or 501) with [codeLogged] true.
 */
@Serializable
data class PairApprovalResponse(
    @SerialName("request_id") val requestId: String = "",
    @SerialName("server_nonce") val serverNonce: String = "",
    @SerialName("code_logged") val codeLogged: Boolean = false,
    @SerialName("short_code_available") val shortCodeAvailable: Boolean = false,
) {
    /** True when the server logged a one-time code to its console instead of opening an approval. */
    val isCodeLogged: Boolean get() = codeLogged

    /** True when the response carries an interactive request to poll. */
    val isInteractive: Boolean get() = requestId.isNotEmpty() && serverNonce.isNotEmpty()
}

/** Body of POST /v1/pair/pake/start. */
@Serializable
data class PakeStartRequest(
    @SerialName("device_name") val deviceName: String,
    @SerialName("device_id") val deviceId: String,
    @SerialName("client_share") val clientShare: String,
)

/** 200 body of POST /v1/pair/pake/start. */
@Serializable
data class PakeStartResponse(
    @SerialName("pake_id") val pakeId: String = "",
    @SerialName("server_share") val serverShare: String = "",
)

/** Body of POST /v1/pair/pake/finish. */
@Serializable
data class PakeFinishRequest(
    @SerialName("pake_id") val pakeId: String,
    @SerialName("client_confirm") val clientConfirm: String,
)

/** 200 body of POST /v1/pair/pake/finish. */
@Serializable
data class PakeFinishResponse(
    @SerialName("server_confirm") val serverConfirm: String = "",
    val token: String = "",
    val device: PublicDevice? = null,
    @SerialName("server_id") val serverId: String = "",
)

/** Body of GET /v1/pair/request/{id}. */
@Serializable
data class PairPollResponse(
    val status: String = "",
    val token: String = "",
    val device: PublicDevice? = null,
    @SerialName("server_id") val serverId: String = "",
)

/** Public view of a paired device; carries no token material. */
@Serializable
data class PublicDevice(
    val id: String = "",
    val name: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_seen_at") val lastSeenAt: String = "",
    @SerialName("last_ip") val lastIp: String = "",
    val permissions: PermissionsView = PermissionsView(),
)

/** Pair request statuses returned by the poll endpoint. */
object PairApprovalStatus {
    const val PENDING = "pending"
    const val APPROVED = "approved"
    const val DENIED = "denied"
    const val EXPIRED = "expired"
    const val UNKNOWN = "unknown"
}
