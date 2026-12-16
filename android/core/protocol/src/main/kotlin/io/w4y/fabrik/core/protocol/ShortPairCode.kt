package io.w4y.fabrik.core.protocol

/** Formatting and validation helpers for the six-digit headless pairing short code. */
object ShortPairCode {
    private const val GROUP_LENGTH = 3
    private const val SEPARATOR = '-'
    private const val MIDDLE_DOT = '\u00B7'

    private val DIGITS_REGEX = Regex("^[0-9]{6}$")
    private val STRIP_CHARS: Set<Char> = setOf(
        ' ',
        '\t',
        '\n',
        '\r',
        '\u000B',
        '\u000C',
        '-',
        MIDDLE_DOT,
    )

    /**
     * Strips ASCII whitespace, '-' and '·' (U+00B7), returning six digits when the
     * remainder matches ^[0-9]{6}$, or null otherwise.
     */
    fun normalize(raw: String): String? {
        val filtered = buildString(raw.length) {
            for (char in raw) {
                if (char !in STRIP_CHARS) append(char)
            }
        }
        return if (DIGITS_REGEX.matches(filtered)) filtered else null
    }

    /** Formats six digits as "NNN-NNN", for example "739418" becomes "739-418". */
    fun format(digits: String): String {
        require(DIGITS_REGEX.matches(digits)) { "short pair code must be six digits" }
        return digits.substring(0, GROUP_LENGTH) + SEPARATOR + digits.substring(GROUP_LENGTH)
    }

    /** Reports whether [raw] normalizes to a valid six-digit short code. */
    fun isValid(raw: String): Boolean = normalize(raw) != null
}
