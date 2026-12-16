package io.w4y.fabrik.core.protocol

import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ChatAttachmentsTest {
    @Test
    fun encodeJsonReturnsEmptyStringForNoAttachments() {
        assertEquals("", ChatAttachments.encodeJson(emptyList()))
    }

    @Test
    fun encodeJsonUsesDesktopWireNamesAndOmitsNulls() {
        val image = ChatAttachment(
            id = "att-1",
            name = "pic.png",
            mimeType = "image/png",
            size = 3L,
            kind = "image",
            dataBase64 = "AQID",
        )
        val json = ChatAttachments.encodeJson(listOf(image))
        assertTrue(json.startsWith("["))
        val element = FabrikJson.parseToJsonElement(json).jsonArray.single().jsonObject
        assertEquals("att-1", element["id"]?.jsonPrimitive?.content)
        assertEquals("pic.png", element["name"]?.jsonPrimitive?.content)
        assertEquals("image/png", element["mime_type"]?.jsonPrimitive?.content)
        assertEquals("3", element["size"]?.jsonPrimitive?.content)
        assertEquals("image", element["kind"]?.jsonPrimitive?.content)
        assertEquals("AQID", element["data_base64"]?.jsonPrimitive?.content)
        assertFalse(element.containsKey("dataBase64"))
        assertFalse(element.containsKey("mimeType"))
        assertFalse(element.containsKey("path"))
        assertFalse(element.containsKey("text_content"))

        val decoded = FabrikJson.decodeFromString(
            ListSerializer(ChatAttachment.serializer()),
            json,
        ).single()
        assertEquals(image, decoded)
    }

    @Test
    fun encodeJsonCarriesPastedTextContent() {
        val pasted = ChatAttachment(
            id = "paste-1",
            name = "pasted-text.txt",
            mimeType = "text/plain",
            size = 12L,
            kind = "pasted",
            textContent = "hello world\n",
        )
        val json = ChatAttachments.encodeJson(listOf(pasted))
        val element = FabrikJson.parseToJsonElement(json).jsonArray.single().jsonObject
        assertEquals("hello world\n", element["text_content"]?.jsonPrimitive?.content)
        assertFalse(element.containsKey("data_base64"))
    }

    @Test
    fun validateAdditionEnforcesSingleFileLimit() {
        val error = ChatAttachments.validateAddition(
            emptyList(),
            attachment("big.bin", ChatAttachments.MAX_ATTACHMENT_BYTES + 1),
        )
        assertNotNull(error)
        assertTrue(error.contains("big.bin"))
        assertTrue(error.contains("10 MB"))
        assertNull(
            ChatAttachments.validateAddition(
                emptyList(),
                attachment("ok.bin", ChatAttachments.MAX_ATTACHMENT_BYTES),
            ),
        )
        assertEquals(10L * 1024 * 1024, ChatAttachments.MAX_ATTACHMENT_BYTES)
    }

    @Test
    fun validateAdditionEnforcesTotalAttachmentBudget() {
        val existing = listOf(
            attachment("a.bin", ChatAttachments.MAX_ATTACHMENT_BYTES),
            attachment("b.bin", ChatAttachments.MAX_ATTACHMENT_BYTES),
        )
        val error = ChatAttachments.validateAddition(existing, attachment("c.bin", 1L))
        assertNotNull(error)
        assertTrue(error.contains("c.bin"))
        assertTrue(error.contains("20 MB"))
        assertNull(
            ChatAttachments.validateAddition(
                listOf(attachment("a.bin", ChatAttachments.MAX_ATTACHMENT_BYTES)),
                attachment("b.bin", ChatAttachments.MAX_ATTACHMENT_BYTES),
            ),
        )
        assertEquals(20L * 1024 * 1024, ChatAttachments.MAX_TOTAL_ATTACHMENT_BYTES)
        assertNull(
            ChatAttachments.validateAddition(emptyList(), attachment("neg.bin", -5L)),
        )
    }

    @Test
    fun toStringRedactsPayloadsButKeepsMetadataAndLengths() {
        val attachment = ChatAttachment(
            id = "att-1",
            name = "notes.txt",
            mimeType = "text/plain",
            size = 12L,
            kind = "pasted",
            textContent = "top-secret-text",
            dataBase64 = "c2VjcmV0",
        )
        val rendered = attachment.toString()
        assertFalse(rendered.contains("top-secret-text"))
        assertFalse(rendered.contains("c2VjcmV0"))
        assertTrue(rendered.contains("att-1"))
        assertTrue(rendered.contains("notes.txt"))
        assertTrue(rendered.contains("redacted 15 chars"))
        assertTrue(rendered.contains("redacted 8 chars"))
    }

    private fun attachment(name: String, size: Long): ChatAttachment = ChatAttachment(
        id = "id-$name",
        name = name,
        mimeType = "application/octet-stream",
        size = size,
        kind = "file",
    )
}
