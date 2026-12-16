package io.w4y.fabrik.feature.chat.attachments

import java.util.Locale

private const val DEFAULT_MIME = "application/octet-stream"

private val TEXT_MIME_TYPES = setOf(
    "application/json",
    "application/xml",
    "application/javascript",
    "application/x-javascript",
    "application/x-yaml",
    "application/yaml",
    "application/x-sh",
    "application/sql",
    "application/toml",
)

private val SOURCE_EXTENSIONS = setOf(
    "txt", "md", "markdown", "json", "jsonl", "yaml", "yml", "toml", "xml", "csv", "tsv",
    "log", "ini", "cfg", "conf", "properties", "html", "htm", "css", "scss", "js", "jsx",
    "ts", "tsx", "kt", "kts", "java", "py", "rb", "go", "rs", "c", "h", "cpp", "hpp", "cs",
    "swift", "sh", "bash", "zsh", "ps1", "sql", "gradle", "groovy", "dart", "lua", "php",
    "vue", "svelte", "env", "gitignore", "dockerfile",
)

private val EXTENSION_MIME_TYPES = mapOf(
    "png" to "image/png",
    "jpg" to "image/jpeg",
    "jpeg" to "image/jpeg",
    "gif" to "image/gif",
    "webp" to "image/webp",
    "bmp" to "image/bmp",
    "heic" to "image/heic",
    "pdf" to "application/pdf",
    "json" to "application/json",
    "md" to "text/markdown",
    "markdown" to "text/markdown",
    "txt" to "text/plain",
    "csv" to "text/csv",
    "html" to "text/html",
    "htm" to "text/html",
    "xml" to "application/xml",
    "yaml" to "application/x-yaml",
    "yml" to "application/x-yaml",
    "kt" to "text/x-kotlin",
    "kts" to "text/x-kotlin",
    "java" to "text/x-java",
    "js" to "text/javascript",
    "ts" to "text/typescript",
    "py" to "text/x-python",
    "go" to "text/x-go",
    "rs" to "text/x-rust",
)

/** Returns `image` for image MIME types and `file` for everything else. */
fun attachmentKindFor(mimeType: String): String =
    if (mimeType.trim().lowercase(Locale.ROOT).startsWith("image/")) "image" else "file"

/** True when [mimeType] or [name] identifies UTF-8 text content. */
fun isTextAttachment(mimeType: String, name: String): Boolean {
    val mime = mimeType.trim().lowercase(Locale.ROOT)
    if (mime.startsWith("text/")) return true
    if (mime in TEXT_MIME_TYPES) return true
    return fileExtension(name) in SOURCE_EXTENSIONS
}

/** Guesses a MIME type from the extension of [name], defaulting to octet-stream. */
fun mimeTypeForName(name: String): String {
    val extension = fileExtension(name)
    EXTENSION_MIME_TYPES[extension]?.let { return it }
    if (extension in SOURCE_EXTENSIONS) return "text/plain"
    return DEFAULT_MIME
}

private fun fileExtension(name: String): String {
    val trimmed = name.trim().lowercase(Locale.ROOT)
    val base = trimmed.substringAfterLast('/').substringAfterLast('\\')
    val dot = base.lastIndexOf('.')
    return if (dot > 0 && dot + 1 < base.length) base.substring(dot + 1) else ""
}
