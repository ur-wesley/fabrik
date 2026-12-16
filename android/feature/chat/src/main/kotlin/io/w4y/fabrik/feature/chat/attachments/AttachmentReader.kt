package io.w4y.fabrik.feature.chat.attachments

import android.content.ContentResolver
import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import android.util.Base64
import io.w4y.fabrik.core.protocol.ChatAttachment
import io.w4y.fabrik.core.protocol.ChatAttachments
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** Result of reading one Android content Uri into a composer [ChatAttachment]. */
sealed interface AttachmentReadResult {
    /** The Uri was read and converted into a staged attachment. */
    data class Success(val attachment: ChatAttachment) : AttachmentReadResult

    /** Reading failed or the file exceeds the single-attachment limit. */
    data class Failure(val message: String) : AttachmentReadResult
}

private const val READ_BUFFER_BYTES = 8 * 1024

/**
 * Reads media and documents picked through the Android system pickers off the main thread.
 *
 * Images and binary files are base64 encoded; text-like content is kept as UTF-8 `textContent`.
 * The raw size is enforced against [ChatAttachments.MAX_ATTACHMENT_BYTES] before decoding.
 */
object AttachmentReader {
    /** Reads [uri] into a [ChatAttachment] on [Dispatchers.IO]. */
    suspend fun read(context: Context, uri: Uri): AttachmentReadResult = withContext(Dispatchers.IO) {
        try {
            readOnIo(context, uri)
        } catch (_: SecurityException) {
            AttachmentReadResult.Failure("No permission to read attachment")
        } catch (_: IOException) {
            AttachmentReadResult.Failure("Could not read attachment")
        }
    }

    private fun readOnIo(context: Context, uri: Uri): AttachmentReadResult {
        val resolver = context.contentResolver
        val displayName = queryDisplayName(resolver, uri)
            ?: uri.lastPathSegment?.substringAfterLast('/')?.takeIf { it.isNotBlank() }
            ?: "attachment"
        val mimeType = resolver.getType(uri)?.takeIf { it.isNotBlank() } ?: mimeTypeForName(displayName)
        return when (val read = readBoundedBytes(resolver, uri, ChatAttachments.MAX_ATTACHMENT_BYTES)) {
            is BoundedRead.TooLarge ->
                AttachmentReadResult.Failure("$displayName exceeds 10 MB limit")

            is BoundedRead.Unreadable ->
                AttachmentReadResult.Failure("Could not open $displayName")

            is BoundedRead.Ok -> AttachmentReadResult.Success(buildAttachment(displayName, mimeType, read.bytes))
        }
    }

    private fun buildAttachment(name: String, mimeType: String, bytes: ByteArray): ChatAttachment {
        val kind = attachmentKindFor(mimeType)
        val text = isTextAttachment(mimeType, name) && kind != "image"
        return ChatAttachment(
            id = UUID.randomUUID().toString(),
            name = name,
            mimeType = mimeType,
            size = bytes.size.toLong(),
            kind = kind,
            textContent = if (text) bytes.toString(Charsets.UTF_8) else null,
            dataBase64 = if (text) null else Base64.encodeToString(bytes, Base64.NO_WRAP),
        )
    }

    private fun readBoundedBytes(resolver: ContentResolver, uri: Uri, limit: Long): BoundedRead {
        val stream = resolver.openInputStream(uri) ?: return BoundedRead.Unreadable
        stream.use { input ->
            val output = ByteArrayOutputStream()
            val buffer = ByteArray(READ_BUFFER_BYTES)
            var total = 0L
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                total += count
                if (total > limit) return BoundedRead.TooLarge
                output.write(buffer, 0, count)
            }
            return BoundedRead.Ok(output.toByteArray())
        }
    }

    private fun queryDisplayName(resolver: ContentResolver, uri: Uri): String? {
        val projection = arrayOf(OpenableColumns.DISPLAY_NAME)
        resolver.query(uri, projection, null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) {
                val index = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (index >= 0) return cursor.getString(index)?.takeIf { it.isNotBlank() }
            }
        }
        return null
    }
}

private sealed interface BoundedRead {
    data class Ok(val bytes: ByteArray) : BoundedRead
    data object TooLarge : BoundedRead
    data object Unreadable : BoundedRead
}
