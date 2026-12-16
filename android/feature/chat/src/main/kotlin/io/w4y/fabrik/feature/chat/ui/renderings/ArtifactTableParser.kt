package io.w4y.fabrik.feature.chat.ui.renderings

import java.util.Locale

/** Chooses the delimiter for a CSV/TSV artifact preview. */
fun artifactTableDelimiter(path: String, previewKind: String = ""): Char {
    val lowerPath = path.trim().lowercase(Locale.ROOT)
    return if (previewKind.equals("tsv", ignoreCase = true) || lowerPath.endsWith(".tsv")) '\t' else ','
}

/**
 * Parses CSV/TSV text into rows, honoring quoted fields, doubled quotes and embedded newlines.
 * Pure and deterministic so table previews can be unit-tested without Android.
 */
@Suppress("CyclomaticComplexMethod", "NestedBlockDepth")
fun parseDelimitedTable(content: String, delimiter: Char): List<List<String>> {
    if (content.isEmpty()) return emptyList()
    val text = content.removePrefix("\uFEFF")
    val rows = ArrayList<List<String>>()
    var row = ArrayList<String>()
    val field = StringBuilder()
    var inQuotes = false
    var index = 0
    while (index < text.length) {
        val char = text[index]
        if (inQuotes) {
            if (char == '"') {
                if (index + 1 < text.length && text[index + 1] == '"') {
                    field.append('"')
                    index += 2
                } else {
                    inQuotes = false
                    index += 1
                }
            } else {
                field.append(char)
                index += 1
            }
            continue
        }
        when (char) {
            '"' -> {
                if (field.isEmpty()) inQuotes = true else field.append(char)
                index += 1
            }

            delimiter -> {
                row.add(field.toString())
                field.clear()
                index += 1
            }

            '\r' -> {
                row.add(field.toString())
                field.clear()
                rows.add(row)
                row = ArrayList()
                index += if (index + 1 < text.length && text[index + 1] == '\n') 2 else 1
            }

            '\n' -> {
                row.add(field.toString())
                field.clear()
                rows.add(row)
                row = ArrayList()
                index += 1
            }

            else -> {
                field.append(char)
                index += 1
            }
        }
    }
    if (field.isNotEmpty() || row.isNotEmpty()) {
        row.add(field.toString())
        rows.add(row)
    }
    return rows
}
