package wiki

import (
	"fmt"
	"strings"
)

// citationVisitor sees one line-bearing citation. It returns the replacement range and whether the citation
// could be resolved.
type citationVisitor func(path string, lo, hi int) (nlo, nhi int, resolved bool)

// CitedRanges maps each repo-relative path to the `[start,end]` line ranges the page cites, from both
// `path:12-48` code spans and `[..](path#L12-L48)` links. Fenced code blocks and citations without
// lines are ignored.
func CitedRanges(md string) map[string][][2]int {
	out := map[string][][2]int{}
	walkCitations(md, func(p string, lo, hi int) (int, int, bool) {
		out[p] = append(out[p], [2]int{lo, hi})
		return lo, hi, true
	})
	return out
}

// ReanchorCitations shifts the line numbers of every citation through hunks (keyed by repo-relative path).
// A citation whose start or end cannot be remapped, because it lies inside a changed range, stays unchanged
// and counts as unresolved. moved counts the citations whose numbers changed.
func ReanchorCitations(md string, hunks map[string][]Hunk) (out string, moved, unresolved int) {
	out = walkCitations(md, func(p string, lo, hi int) (int, int, bool) {
		hs := hunks[p]
		if len(hs) == 0 {
			return lo, hi, true
		}
		nlo, ok1 := RemapLine(hs, lo)
		nhi, ok2 := RemapLine(hs, hi)
		if !ok1 || !ok2 {
			unresolved++
			return lo, hi, false
		}
		if nlo != lo || nhi != hi {
			moved++
		}
		return nlo, nhi, true
	})
	return out, moved, unresolved
}

// walkCitations calls visit for each line-bearing citation outside fenced blocks and returns md with every
// resolved citation rewritten to the visitor's range.
func walkCitations(md string, visit citationVisitor) string {
	lines := strings.Split(md, "\n")
	fenceOpen := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenceOpen = !fenceOpen
			continue
		}
		if fenceOpen {
			continue
		}
		lines[i] = refPattern.ReplaceAllStringFunc(line, func(m string) string {
			if strings.HasPrefix(m, "`") {
				return visitInlineCitation(m, visit)
			}
			return visitLinkCitation(m, visit)
		})
	}
	return strings.Join(lines, "\n")
}

func visitInlineCitation(m string, visit citationVisitor) string {
	g := codeRefPattern.FindStringSubmatch(m[1 : len(m)-1])
	if g == nil || !isPathLike(g[1]) {
		return m
	}
	lo, hi := parseLineRange(g[2], g[3])
	if lo == 0 {
		return m
	}
	nlo, nhi, ok := visit(g[1], lo, hi)
	if !ok || (nlo == lo && nhi == hi) {
		return m
	}
	if g[3] == "" {
		return fmt.Sprintf("`%s:%d`", g[1], nlo)
	}
	return fmt.Sprintf("`%s:%d-%d`", g[1], nlo, nhi)
}

func visitLinkCitation(m string, visit citationVisitor) string {
	sep := strings.Index(m, "](")
	target := m[sep+2 : len(m)-1]
	if strings.Contains(target, "://") || strings.HasPrefix(target, "#") {
		return m
	}
	p, frag, _ := strings.Cut(target, "#")
	if p == "" || strings.HasSuffix(strings.ToLower(p), ".md") || !isPathLike(p) {
		return m
	}
	g := lineFragmentPattern.FindStringSubmatch(frag)
	if g == nil {
		return m
	}
	lo, hi := parseLineRange(g[1], g[2])
	nlo, nhi, ok := visit(p, lo, hi)
	if !ok || (nlo == lo && nhi == hi) {
		return m
	}
	newFrag := fmt.Sprintf("L%d", nlo)
	if g[2] != "" {
		sepStr := "-"
		if strings.Contains(frag, "-L") {
			sepStr = "-L"
		}
		newFrag = fmt.Sprintf("L%d%s%d", nlo, sepStr, nhi)
	}
	return m[:sep+2] + p + "#" + newFrag + ")"
}
