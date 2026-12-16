package io.w4y.fabrik.core.protocol

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer

/**
 * One composer attachment sent with a chat turn (desktop `ChatAttachment` wire schema).
 *
 * [dataBase64] and [textContent] can be large or sensitive; [toString] redacts them.
 */
@Serializable
data class ChatAttachment(
    val id: String,
    val name: String,
    @SerialName("mime_type") val mimeType: String,
    val size: Long,
    val kind: String,
    val path: String? = null,
    @SerialName("data_base64") val dataBase64: String? = null,
    @SerialName("text_content") val textContent: String? = null,
) {
    override fun toString(): String = buildString {
        append("ChatAttachment(id=").append(id)
        append(", name=").append(name)
        append(", mimeType=").append(mimeType)
        append(", size=").append(size)
        append(", kind=").append(kind)
        path?.let { append(", path=").append(it) }
        dataBase64?.let { append(", dataBase64=<redacted ").append(it.length).append(" chars>") }
        textContent?.let { append(", textContent=<redacted ").append(it.length).append(" chars>") }
        append(")")
    }
}

/** Attachment limits and helpers matching desktop `chat-attachments.ts`. */
object ChatAttachments {
    /** Maximum raw bytes of a single attachment. */
    const val MAX_ATTACHMENT_BYTES: Long = 10L * 1024 * 1024

    /** Maximum raw bytes across every attachment of one message. */
    const val MAX_TOTAL_ATTACHMENT_BYTES: Long = 20L * 1024 * 1024

    /** Encodes [items] as the wire JSON array; an empty list encodes to the empty string, like desktop. */
    fun encodeJson(items: List<ChatAttachment>): String {
        if (items.isEmpty()) return ""
        return FabrikJson.encodeToString(ListSerializer(ChatAttachment.serializer()), items)
    }

    /**
     * Returns a user-facing error message when adding [candidate] would exceed the single-file
     * 10 MiB limit or the 20 MiB total budget, else null.
     */
    fun validateAddition(existing: List<ChatAttachment>, candidate: ChatAttachment): String? {
        val candidateBytes = rawBytes(candidate.size)
        if (candidateBytes > MAX_ATTACHMENT_BYTES) {
            return "${candidate.name} exceeds 10 MB limit"
        }
        val total = existing.sumOf { rawBytes(it.size) } + candidateBytes
        if (total > MAX_TOTAL_ATTACHMENT_BYTES) {
            return "${candidate.name} exceeds the 20 MB total attachment limit"
        }
        return null
    }

    private fun rawBytes(size: Long): Long = if (size > 0L) size else 0L
}
