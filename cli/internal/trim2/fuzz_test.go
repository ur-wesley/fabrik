package trim2

import (
	"strings"
	"testing"
)

// FuzzCompress drives Compress with arbitrary context, query and operating
// point. It asserts that compression never panics and that every non-marker
// output line existed verbatim in the input, in increasing line order.
func FuzzCompress(f *testing.F) {
	f.Add(logContext(), logQuery, "balanced")
	f.Add(logContext(), logQuery, "smart_max")
	f.Add(strings.ReplaceAll(logContext(), "\n", "\r\n"), logQuery, "max")
	f.Add(goldenGo, "why does VerifyToken return an empty token error?", "conservative")
	f.Add(goldenPython, "why does the retry handler raise KeyError?", "aggressive")
	f.Add(goldenDiff, "what changed in the retry backoff logic?", "smart_max")
	f.Add(goldenCJK, "缓存 失效 时 如何 重试?", "balanced")
	f.Add(goldenProse, "what does the governing law section say?", "max")
	f.Add("a\nb\nc\nd\ne\n", "where is b?", "balanced")
	f.Add("", "", "")
	f.Add("… 3 lines …\nx\ny\nz\n", "find x", "balanced")
	f.Add(strings.Repeat("x\n", 300), "find x", "unknown-point")

	f.Fuzz(func(t *testing.T, context, query, point string) {
		res := Compress(context, query, Options{Point: point})
		if res.Unchanged {
			if res.Output != context {
				t.Fatalf("unchanged result rewrote the context (reason %q)", res.Reason)
			}
			return
		}
		assertVerbatimSubsequence(t, context, res.Output)
		if got, want := res.KeptLines+res.RemovedLines, lineCount(context); got != want {
			t.Fatalf("kept %d + removed %d = %d, want %d lines", res.KeptLines, res.RemovedLines, got, want)
		}
	})
}

// assertVerbatimSubsequence checks that output lines are input lines in order,
// ignoring the elision markers Compress inserts.
func assertVerbatimSubsequence(t *testing.T, context, output string) {
	t.Helper()
	in := strings.Split(context, "\n")
	next := 0
	for _, line := range strings.Split(output, "\n") {
		if isElisionMarkerLine(line) {
			continue
		}
		for next < len(in) && in[next] != line {
			next++
		}
		if next == len(in) {
			t.Fatalf("output line %q is not a later input line", line)
		}
		next++
	}
}

// isElisionMarkerLine reports whether an output line is one of the markers
// Compress renders for a removed run.
func isElisionMarkerLine(line string) bool {
	line = strings.TrimSuffix(line, "\r")
	return strings.HasPrefix(line, "… ") && strings.HasSuffix(line, " …")
}
