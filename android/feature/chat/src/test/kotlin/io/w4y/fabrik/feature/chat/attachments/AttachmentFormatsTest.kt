package io.w4y.fabrik.feature.chat.attachments

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class AttachmentFormatsTest {
    @Test
    fun kindsDistinguishImagesFromFiles() {
        assertEquals("image", attachmentKindFor("image/png"))
        assertEquals("image", attachmentKindFor(" IMAGE/JPEG "))
        assertEquals("file", attachmentKindFor("application/pdf"))
        assertEquals("file", attachmentKindFor(""))
    }

    @Test
    fun textDetectionCoversMimeTypesAndSourceExtensions() {
        assertTrue(isTextAttachment("text/plain", "notes"))
        assertTrue(isTextAttachment("application/json", "data"))
        assertTrue(isTextAttachment("application/octet-stream", "Main.kt"))
        assertTrue(isTextAttachment("", "README.md"))
        assertFalse(isTextAttachment("application/pdf", "report.pdf"))
        assertFalse(isTextAttachment("image/png", "shot.png"))
        assertFalse(isTextAttachment("application/octet-stream", "archive.bin"))
        assertFalse(isTextAttachment("", "README"))
    }

    @Test
    fun mimeTypeGuessReadsCommonExtensions() {
        assertEquals("image/png", mimeTypeForName("photo.PNG"))
        assertEquals("application/pdf", mimeTypeForName("report.pdf"))
        assertEquals("application/json", mimeTypeForName("package.json"))
        assertEquals("text/markdown", mimeTypeForName("README.md"))
        assertEquals("text/x-kotlin", mimeTypeForName("dir/Main.kt"))
        assertEquals("text/plain", mimeTypeForName("schema.sql"))
        assertEquals("application/octet-stream", mimeTypeForName("archive.bin"))
        assertEquals("application/octet-stream", mimeTypeForName("no-extension"))
    }
}
