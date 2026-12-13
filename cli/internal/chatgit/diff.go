package chatgit

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// patchLine is one body line of a hunk.
type patchLine struct {
	// text is the line content without its newline.
	text string
	// op is '-', '+' or ' ' (context).
	op byte
	// noLF marks a line followed by "\ No newline at end of file".
	noLF bool
}

// patchHunk is one parsed hunk with its exact body.
type patchHunk struct {
	context  string
	lines    []patchLine
	oldStart int
	oldLines int
	newStart int
	newLines int
}

// patchFile is one file section of a unified diff.
type patchFile struct {
	oldPath     string
	newPath     string
	kind        Kind
	raw         string
	hunks       []patchHunk
	binary      bool
	submodule   bool
	modeChanged bool
}

// parsePatch parses `git diff -U0 --no-textconv --no-ext-diff` output. It
// accepts the sections it understands and never interprets file content.
func parsePatch(data []byte) ([]patchFile, error) {
	lines := splitPatchLines(string(data))
	files := make([]patchFile, 0, 8)
	starts := make([]int, 0, 8)
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "diff --git ") {
			files = append(files, patchFile{kind: KindModified})
			starts = append(starts, i)
			headerOld, headerNew := splitDiffHeader(strings.TrimPrefix(line, "diff --git "))
			files[len(files)-1].oldPath = headerOld
			files[len(files)-1].newPath = headerNew
			continue
		}
		if len(files) == 0 {
			continue
		}
		current := &files[len(files)-1]
		if !strings.HasPrefix(line, "@@ ") {
			classifySectionLine(current, line)
			continue
		}
		hunk, next, err := parseHunk(lines, i)
		if err != nil {
			return nil, err
		}
		current.hunks = append(current.hunks, hunk)
		i = next - 1
	}
	for i := range files {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		files[i].raw = strings.Join(lines[starts[i]:end], "\n")
	}
	return files, nil
}

// classifySectionLine records one section-level header line of a patch.
func classifySectionLine(file *patchFile, line string) {
	switch {
	case strings.HasPrefix(line, "old mode "), strings.HasPrefix(line, "new mode "):
		file.modeChanged = true
	case strings.HasPrefix(line, "new file mode "):
		file.kind = KindAdded
		file.submodule = strings.HasSuffix(strings.TrimSpace(line), "160000")
	case strings.HasPrefix(line, "deleted file mode "):
		file.kind = KindDeleted
		file.submodule = strings.HasSuffix(strings.TrimSpace(line), "160000")
	case strings.HasPrefix(line, "rename from "):
		file.kind = KindRenamed
		file.oldPath = unquotePath(strings.TrimPrefix(line, "rename from "))
	case strings.HasPrefix(line, "rename to "):
		file.kind = KindRenamed
		file.newPath = unquotePath(strings.TrimPrefix(line, "rename to "))
	case strings.HasPrefix(line, "copy from "):
		file.kind = KindAdded
		file.oldPath = unquotePath(strings.TrimPrefix(line, "copy from "))
	case strings.HasPrefix(line, "copy to "):
		file.newPath = unquotePath(strings.TrimPrefix(line, "copy to "))
	case strings.HasPrefix(line, "index ") && strings.HasSuffix(strings.TrimSpace(line), " 160000"):
		file.submodule = true
	case strings.HasPrefix(line, "--- "):
		if path, ok := diffHeaderPath(line, "--- "); ok && path != "" {
			file.oldPath = path
		}
	case strings.HasPrefix(line, "+++ "):
		if path, ok := diffHeaderPath(line, "+++ "); ok && path != "" {
			file.newPath = path
		}
	case strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "GIT binary patch"):
		file.binary = true
	}
}

// splitPatchLines splits a patch into lines without terminators.
func splitPatchLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// splitDiffHeader splits `a/<old> b/<new>` (quoted when needed) into the two
// paths. Binary sections have no ---/+++ lines, so the header is their only
// source of paths.
func splitDiffHeader(rest string) (string, string) {
	if strings.HasPrefix(rest, `"`) {
		first, tail, ok := consumeQuotedPath(rest)
		if !ok {
			return "", ""
		}
		second, _, ok := consumeQuotedPath(strings.TrimSpace(tail))
		if !ok {
			return "", ""
		}
		return pathWithoutPrefix(first, "a/"), pathWithoutPrefix(second, "b/")
	}
	firstOld, firstNew := "", ""
	for offset := 0; offset < len(rest); {
		index := strings.Index(rest[offset:], " b/")
		if index < 0 {
			break
		}
		at := offset + index
		oldSide, newSide := rest[:at], rest[at+1:]
		if strings.HasPrefix(oldSide, "a/") && strings.HasPrefix(newSide, "b/") {
			// Identical paths are the common case and the only unambiguous one.
			if oldSide[2:] == newSide[2:] {
				return oldSide[2:], newSide[2:]
			}
			if firstOld == "" {
				firstOld, firstNew = oldSide[2:], newSide[2:]
			}
		}
		offset = at + 1
	}
	return firstOld, firstNew
}

// consumeQuotedPath reads one double-quoted path at the start of s.
func consumeQuotedPath(s string) (string, string, bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", s, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			return unquotePath(s[:i+1]), s[i+1:], true
		}
	}
	return "", s, false
}

// pathWithoutPrefix drops the a/ or b/ prefix of a diff side.
func pathWithoutPrefix(path, prefix string) string {
	return strings.TrimPrefix(path, prefix)
}

// diffHeaderPath extracts the path from a `---` or `+++` header line, dropping
// the a/ or b/ prefix. The second result is false when the path is /dev/null.
func diffHeaderPath(line, marker string) (string, bool) {
	rest := strings.TrimPrefix(line, marker)
	rest = strings.TrimSuffix(rest, "\t")
	rest = unquotePath(rest)
	if rest == "/dev/null" {
		return "", false
	}
	if strings.HasPrefix(rest, "a/") || strings.HasPrefix(rest, "b/") {
		return rest[2:], true
	}
	return rest, true
}

// unquotePath undoes Git's C-style quoting of a path.
func unquotePath(raw string) string {
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		if unquoted, err := strconv.Unquote(raw); err == nil {
			return unquoted
		}
	}
	return raw
}

// parseHunk reads one hunk starting at lines[at] and returns the index of the
// first line after its body.
func parseHunk(lines []string, at int) (patchHunk, int, error) {
	hunk, err := parseHunkHeader(lines[at])
	if err != nil {
		return patchHunk{}, at, err
	}
	i := at + 1
	for ; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			break
		}
		switch line[0] {
		case '-', '+', ' ':
			hunk.lines = append(hunk.lines, patchLine{op: line[0], text: line[1:]})
		case '\\':
			if len(hunk.lines) == 0 {
				return patchHunk{}, at, failure(KindInspect, "git diff marked a missing newline before any line")
			}
			hunk.lines[len(hunk.lines)-1].noLF = true
		default:
			return hunk, i, hunk.validate()
		}
	}
	return hunk, i, hunk.validate()
}

// parseHunkHeader parses a `@@ -a,b +c,d @@ context` line.
func parseHunkHeader(line string) (patchHunk, error) {
	rest := strings.TrimPrefix(line, "@@ ")
	header, context, ok := strings.Cut(rest, " @@")
	if !ok {
		return patchHunk{}, failure(KindInspect, "git diff produced an unreadable hunk header %q", line)
	}
	fields := strings.Fields(header)
	if len(fields) != 2 || len(fields[0]) < 2 || len(fields[1]) < 2 {
		return patchHunk{}, failure(KindInspect, "git diff produced an unreadable hunk header %q", line)
	}
	oldStart, oldLines, err := parseHunkRange(fields[0][1:])
	if err != nil {
		return patchHunk{}, failureOf(KindInspect, err, "git diff produced an unreadable hunk header %q", line)
	}
	newStart, newLines, err := parseHunkRange(fields[1][1:])
	if err != nil {
		return patchHunk{}, failureOf(KindInspect, err, "git diff produced an unreadable hunk header %q", line)
	}
	return patchHunk{
		oldStart: oldStart,
		oldLines: oldLines,
		newStart: newStart,
		newLines: newLines,
		context:  strings.TrimSpace(context),
	}, nil
}

// parseHunkRange parses a `start[,count]` hunk range.
func parseHunkRange(raw string) (start, count int, err error) {
	count = 1
	if head, tail, ok := strings.Cut(raw, ","); ok {
		raw = head
		count, err = strconv.Atoi(tail)
		if err != nil {
			return 0, 0, err
		}
	}
	start, err = strconv.Atoi(raw)
	if err != nil {
		return 0, 0, err
	}
	return start, count, nil
}

// validate checks that the body matches the header counts.
func (h patchHunk) validate() error {
	var old, new int
	for _, line := range h.lines {
		switch line.op {
		case '-':
			old++
		case '+':
			new++
		case ' ':
			old++
			new++
		}
	}
	if old != h.oldLines || new != h.newLines {
		return failure(KindInspect,
			"git diff hunk at line %d counts %d old and %d new lines, header says %d and %d",
			h.oldStart, old, new, h.oldLines, h.newLines)
	}
	return nil
}

// blobLine is one content line of a blob. eol is false only for a last line
// without a trailing newline.
type blobLine struct {
	text string
	eol  bool
}

// splitBlob splits blob content into lines, keeping exact terminators.
func splitBlob(data []byte) []blobLine {
	if len(data) == 0 {
		return nil
	}
	lines := make([]blobLine, 0, bytes.Count(data, []byte{'\n'})+1)
	start := 0
	for i, b := range data {
		if b == '\n' {
			lines = append(lines, blobLine{text: string(data[start:i]), eol: true})
			start = i + 1
		}
	}
	if start < len(data) {
		lines = append(lines, blobLine{text: string(data[start:]), eol: false})
	}
	return lines
}

// joinBlob concatenates content lines back into bytes.
func joinBlob(lines []blobLine) []byte {
	var buf bytes.Buffer
	for _, line := range lines {
		buf.WriteString(line.text)
		if line.eol {
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes()
}

// applyHunks replaces the ranges of base with the hunks' new lines. Every
// removed line must match base exactly, so a mismatch stops the operation
// instead of writing content Git never reported.
func applyHunks(base []blobLine, hunks []patchHunk) ([]blobLine, error) {
	out := make([]blobLine, 0, len(base))
	cursor := 0
	for _, hunk := range hunks {
		start := hunk.oldStart - 1
		if hunk.oldLines == 0 {
			start = hunk.oldStart
		}
		if start < cursor || start > len(base) {
			return nil, failure(KindIndex, "hunk at line %d does not fit the file (last position %d)", hunk.oldStart, cursor)
		}
		out = append(out, base[cursor:start]...)
		pos := start
		for _, line := range hunk.lines {
			want := blobLine{text: line.text, eol: !line.noLF}
			switch line.op {
			case '-', ' ':
				if pos >= len(base) || base[pos] != want {
					return nil, failure(KindIndex, "hunk at line %d does not match the file content at line %d", hunk.oldStart, pos+1)
				}
				pos++
				if line.op == ' ' {
					out = append(out, want)
				}
			case '+':
				out = append(out, want)
			}
		}
		cursor = pos
	}
	return append(out, base[cursor:]...), nil
}

// selectHunks returns the chosen hunks with new-side line numbers adjusted for
// the hunks that are not part of the same patch.
func selectHunks(all []patchHunk, chosen []int) []patchHunk {
	if len(chosen) == 0 {
		return nil
	}
	picked := make(map[int]bool, len(chosen))
	for _, index := range chosen {
		picked[index] = true
	}
	selected := make([]patchHunk, 0, len(chosen))
	shift := 0
	for index, hunk := range all {
		if !picked[index] {
			if index < chosen[len(chosen)-1] {
				shift += hunk.newLines - hunk.oldLines
			}
			continue
		}
		hunk.newStart -= shift
		selected = append(selected, hunk)
	}
	return selected
}

// buildHunkPatch renders a unified diff for the selected hunks of one path.
func buildHunkPatch(path string, hunks []patchHunk) []byte {
	quoted := patchPath(path)
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "diff --git a/%s b/%s\n", quoted, quoted)
	fmt.Fprintf(&buf, "--- a/%s\n", quoted)
	fmt.Fprintf(&buf, "+++ b/%s\n", quoted)
	for _, hunk := range hunks {
		fmt.Fprintf(&buf, "@@ -%d,%d +%d,%d @@", hunk.oldStart, hunk.oldLines, hunk.newStart, hunk.newLines)
		if hunk.context != "" {
			buf.WriteString(" " + hunk.context)
		}
		buf.WriteByte('\n')
		for _, line := range hunk.lines {
			buf.WriteByte(line.op)
			buf.WriteString(line.text)
			buf.WriteByte('\n')
			if line.noLF {
				buf.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return buf.Bytes()
}

// patchPath quotes a path the way a patch header needs it.
func patchPath(path string) string {
	for _, char := range path {
		if char == '"' || char == '\\' || char < 0x20 {
			return strconv.Quote(path)
		}
	}
	return path
}

// hunkDigest hashes a hunk's body, independent of its line numbers.
func hunkDigest(hunk patchHunk) string {
	parts := make([]string, 0, len(hunk.lines)*2)
	for _, line := range hunk.lines {
		marker := "eol"
		if line.noLF {
			marker = "eof"
		}
		parts = append(parts, string(line.op), marker, line.text)
	}
	return digest(parts...)
}
