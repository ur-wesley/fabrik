package wiki

import (
	"context"
	"errors"
	"os"
	osexec "os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	diffMaxBytes        = 24 * 1024
	diffSubstantialRows = 400
	diffTruncatedMarker = "\n… (diff truncated)"
	devNull             = "/dev/null"
)

var hunkHeaderPattern = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// ParseHunks reads the `@@ -a,b +c,d @@` headers of a unified diff. A missing length means 1.
func ParseHunks(diff string) []Hunk {
	var out []Hunk
	for _, line := range strings.Split(diff, "\n") {
		if h, ok := parseHunkHeader(line); ok {
			out = append(out, h)
		}
	}
	return out
}

func parseHunkHeader(line string) (Hunk, bool) {
	m := hunkHeaderPattern.FindStringSubmatch(line)
	if m == nil {
		return Hunk{}, false
	}
	num := func(s string) int {
		if s == "" {
			return 1
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0
		}
		return n
	}
	a, aerr := strconv.Atoi(m[1])
	c, cerr := strconv.Atoi(m[3])
	if aerr != nil || cerr != nil {
		return Hunk{}, false
	}
	return Hunk{OldStart: a, OldLines: num(m[2]), NewStart: c, NewLines: num(m[4])}, true
}

// RemapLine maps an old line number to its new position. ok is false when oldLine lies inside a changed old
// range. Hunks must be sorted and non-overlapping. A pure insertion (OldLines == 0) sits after OldStart.
func RemapLine(hunks []Hunk, oldLine int) (newLine int, ok bool) {
	offset := 0
	for _, h := range hunks {
		if h.OldLines == 0 {
			if oldLine <= h.OldStart {
				break
			}
		} else {
			if oldLine < h.OldStart {
				break
			}
			if oldLine < h.OldStart+h.OldLines {
				return 0, false
			}
		}
		offset += h.NewLines - h.OldLines
	}
	return oldLine + offset, true
}

// DiffFile diffs two files with `git diff --no-index`. An empty oldPath means the file was added; a missing
// newPath means it was deleted. Hunks are tightened to the changed runs (no context lines) so that
// RemapLine and overlap checks do not flag lines that merely sit near a change.
func DiffFile(ctx context.Context, runner exec.Runner, oldPath, newPath, rel string) (FileChange, error) {
	ch := FileChange{Path: rel}
	oldArg, newArg := oldPath, newPath
	if oldArg == "" {
		ch.Added = true
		oldArg = devNull
	}
	if newArg == "" {
		ch.Deleted = true
		newArg = devNull
	} else if _, err := os.Stat(newArg); err != nil {
		ch.Added, ch.Deleted = false, true
		newArg = devNull
	}
	if ch.Added && ch.Deleted {
		return ch, nil
	}
	out, err := runner.RunIn(ctx, "", "git", "diff", "--no-index", "--no-color", "--unified=3", "--", oldArg, newArg)
	if err != nil {
		var ee *osexec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 1 {
			return ch, err
		}
	}
	if strings.TrimSpace(out) == "" {
		return ch, nil
	}
	out = strings.ReplaceAll(out, "\r\n", "\n")
	if strings.Contains(out, "Binary files ") && !strings.Contains(out, "\n@@ ") {
		ch.Binary = true
		return ch, nil
	}
	body := out
	if i := strings.Index(out, "@@ "); i >= 0 {
		body = out[i:]
	}
	oldName, newName := "a/"+rel, "b/"+rel
	if ch.Added {
		oldName = devNull
	}
	if ch.Deleted {
		newName = devNull
	}
	full := "--- " + oldName + "\n+++ " + newName + "\n" + body
	ch.Hunks, ch.ChangedLines = tightHunks(body)
	ch.Diff = full
	if ch.ChangedLines > diffSubstantialRows || len(full) > diffMaxBytes {
		ch.Substantial = true
	}
	if len(full) > diffMaxBytes {
		cut := full[:diffMaxBytes]
		if i := strings.LastIndex(cut, "\n"); i > 0 {
			cut = cut[:i]
		}
		ch.Diff = cut + diffTruncatedMarker
	}
	return ch, nil
}

// tightHunks walks a unified diff body and returns one Hunk per run of changed lines, plus the number of
// added and removed lines.
func tightHunks(body string) ([]Hunk, int) {
	var out []Hunk
	changed := 0
	var oldCur, newCur int
	var run *Hunk
	flush := func() {
		if run == nil {
			return
		}
		if run.OldLines == 0 {
			run.OldStart--
		}
		if run.NewLines == 0 {
			run.NewStart--
		}
		out = append(out, *run)
		run = nil
	}
	for _, line := range strings.Split(body, "\n") {
		if h, ok := parseHunkHeader(line); ok {
			flush()
			oldCur, newCur = h.OldStart, h.NewStart
			if h.OldLines == 0 {
				oldCur++
			}
			if h.NewLines == 0 {
				newCur++
			}
			continue
		}
		if line == "" {
			continue
		}
		switch line[0] {
		case '-':
			if run == nil {
				run = &Hunk{OldStart: oldCur, NewStart: newCur}
			}
			run.OldLines++
			oldCur++
			changed++
		case '+':
			if run == nil {
				run = &Hunk{OldStart: oldCur, NewStart: newCur}
			}
			run.NewLines++
			newCur++
			changed++
		case ' ':
			flush()
			oldCur++
			newCur++
		}
	}
	flush()
	return out, changed
}
