package gatecore

import (
	"bytes"
	"slices"
)

// InjectConfigScript inserts tag immediately after the opening <head ...> tag
// so it is the first element in <head>. A document already carrying tag is
// returned unchanged.
func InjectConfigScript(html []byte, tag string) []byte {
	if bytes.Contains(html, []byte(tag)) {
		return html
	}
	pos := afterHeadTag(bytes.ToLower(html))
	if pos < 0 {
		return html
	}
	return slices.Concat(html[:pos], []byte(tag), html[pos:])
}

// afterHeadTag returns the index just past the opening <head ...> tag, or -1.
// <header> and other longer tag names do not count.
func afterHeadTag(lower []byte) int {
	open := []byte("<head")
	for offset := 0; ; {
		i := bytes.Index(lower[offset:], open)
		if i < 0 {
			return -1
		}
		after := offset + i + len(open)
		offset = after
		if after >= len(lower) || !bytes.ContainsRune([]byte("> \t\n\r/"), rune(lower[after])) {
			continue
		}
		end := bytes.IndexByte(lower[after:], '>')
		if end < 0 {
			return -1
		}
		return after + end + 1
	}
}
