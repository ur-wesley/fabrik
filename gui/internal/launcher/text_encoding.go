package launcher

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// cp1252High maps bytes 0x80..0x9F to Unicode code points for legacy Windows console output.
//
//nolint:gochecknoglobals // process-wide decode table; immutable after init, safe for concurrent reads.
var cp1252High = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

func cp1252ByteToRune(b byte) rune {
	if b < 0x80 {
		return rune(b)
	}
	if b < 0xA0 {
		return cp1252High[b-0x80]
	}
	return rune(b)
}

func decodeCapturedBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// Strip UTF-8 BOM.
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	// UTF-16 BOM detection.
	if len(raw) >= 2 {
		if raw[0] == 0xFF && raw[1] == 0xFE {
			return decodeUTF16Bytes(raw[2:], binary.LittleEndian)
		}
		if raw[0] == 0xFE && raw[1] == 0xFF {
			return decodeUTF16Bytes(raw[2:], binary.BigEndian)
		}
	}
	// Heuristic UTF-16LE detection when Windows tools emit UTF-16LE without BOM.
	if decoded, ok := tryDecodeUnbommedUTF16LE(raw); ok {
		return decoded
	}

	if utf8.Valid(raw) {
		return string(raw)
	}

	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRune(raw[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteRune(cp1252ByteToRune(raw[i]))
			i++
			continue
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

func tryDecodeUnbommedUTF16LE(raw []byte) (string, bool) {
	if len(raw) < 4 {
		return "", false
	}
	var evenNuls, oddNuls int
	for i, ch := range raw {
		if ch == 0 {
			if i%2 == 0 {
				evenNuls++
			} else {
				oddNuls++
			}
		}
	}
	totalNuls := evenNuls + oddNuls
	if totalNuls*4 < len(raw) {
		return "", false
	}
	// If `\r\x00\n\x00` split left a stray leading `\x00`, drop it before LE decode.
	if evenNuls > oddNuls && raw[0] == 0 {
		raw = raw[1:]
	}
	return decodeUTF16Bytes(raw, binary.LittleEndian), true
}

func decodeUTF16Bytes(raw []byte, order binary.ByteOrder) string {
	n := len(raw) / 2
	if n == 0 {
		return ""
	}
	units := make([]uint16, 0, n)
	for i := 0; i+1 < len(raw); i += 2 {
		units = append(units, order.Uint16(raw[i:i+2]))
	}
	return string(utf16.Decode(units))
}

// stripANSIAndControl removes ANSI/VT escape sequences and non-printable control characters
// while interpreting backspaces (`\b`) cleanly so stored logs remain UTF-8 searchable text.
func stripANSIAndControl(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	var runes []rune
	hadEscape := false

	for i := 0; i < len(raw); {
		b := raw[i]
		// ESC sequences (\x1b...)
		if b == 0x1B {
			hadEscape = true
			i = skipESCSequence(raw, i)
			continue
		}
		// C1 8-bit CSI (\u009b)
		if b == 0xC2 && i+1 < len(raw) && raw[i+1] == 0x9B {
			hadEscape = true
			i = skipCSIBody(raw, i+2)
			continue
		}
		if b == 0x08 { // backspace
			if len(runes) > 0 {
				runes = runes[:len(runes)-1]
			}
			i++
			continue
		}
		if b == '\t' {
			runes = append(runes, ' ', ' ')
			i++
			continue
		}
		if b < 0x20 || b == 0x7F {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(raw[i:])
		if r >= 0x80 && r <= 0x9F {
			// Skip C1 control characters if any remained.
			i += size
			continue
		}
		runes = append(runes, r)
		i += size
	}
	return strings.TrimRight(string(runes), "\r\x00"), hadEscape
}

func skipESCSequence(s string, idx int) int {
	if idx+1 >= len(s) {
		return len(s)
	}
	next := s[idx+1]
	switch next {
	case '[':
		return skipCSIBody(s, idx+2)
	case ']':
		// OSC: ESC ] ... BEL (\x07) or ST (ESC \)
		return skipSTTerminated(s, idx+2, true)
	case 'P', '^', '_', 'X':
		// DCS / PM / APC / SOS terminated by ST (ESC \)
		return skipSTTerminated(s, idx+2, false)
	case '(', ')', '*', '+', '-', '.', '/':
		if idx+2 < len(s) {
			return idx + 3
		}
		return len(s)
	default:
		return idx + 2
	}
}

func skipCSIBody(s string, idx int) int {
	for i := idx; i < len(s); i++ {
		if s[i] >= 0x40 && s[i] <= 0x7E {
			return i + 1
		}
	}
	return len(s)
}

func skipSTTerminated(s string, idx int, allowBEL bool) int {
	for i := idx; i < len(s); i++ {
		if allowBEL && s[i] == 0x07 {
			return i + 1
		}
		if s[i] == 0x1B && i+1 < len(s) && s[i+1] == '\\' {
			return i + 2
		}
	}
	return len(s)
}
