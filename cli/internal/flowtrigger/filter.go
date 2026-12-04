package flowtrigger

import (
	"path"
	"strings"
)

// MatchGlob matches value against pattern supporting **, *, and ? over slash-normalized paths.
func MatchGlob(pattern, value string) bool {
	pat := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(pattern), "\\", "/"), "./")
	val := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"), "./")
	if pat == "" {
		return true
	}
	if !strings.Contains(pat, "**") {
		ok, err := path.Match(pat, val)
		return err == nil && ok
	}
	patSegs := splitSlash(pat)
	valSegs := splitSlash(val)
	return matchSegs(patSegs, valSegs)
}

func splitSlash(s string) []string {
	raw := strings.Split(s, "/")
	out := make([]string, 0, len(raw))
	for _, seg := range raw {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

func matchSegs(pat, val []string) bool {
	if len(pat) == 0 {
		return len(val) == 0
	}
	if pat[0] == "**" {
		for len(pat) > 1 && pat[1] == "**" {
			pat = pat[1:]
		}
		if len(pat) == 1 {
			return true
		}
		for i := 0; i <= len(val); i++ {
			if matchSegs(pat[1:], val[i:]) {
				return true
			}
		}
		return false
	}
	if len(val) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], val[0])
	if err != nil || !ok {
		return false
	}
	return matchSegs(pat[1:], val[1:])
}

// MatchAnyGlob returns true if value matches at least one pattern in patterns.
func MatchAnyGlob(patterns []string, value string) bool {
	for _, p := range patterns {
		if MatchGlob(p, value) {
			return true
		}
	}
	return false
}

// MatchBranchAndPaths evaluates GitHub-Actions-style branches/branches_ignore and paths/paths_ignore filters.
func MatchBranchAndPaths(branches, branchesIgnore, paths, pathsIgnore []string, branch string, files []string) (bool, string) {
	b := strings.TrimSpace(branch)
	if len(branchesIgnore) > 0 && b != "" && MatchAnyGlob(branchesIgnore, b) {
		return false, "branch ignored: " + b
	}
	if len(branches) > 0 {
		if b == "" || !MatchAnyGlob(branches, b) {
			return false, "branch did not match filter: " + b
		}
	}
	if len(paths) > 0 || len(pathsIgnore) > 0 {
		if len(files) == 0 {
			if len(paths) > 0 {
				return false, "no changed files matched paths filter"
			}
			return true, ""
		}
		matchedFile := false
		for _, f := range files {
			if len(pathsIgnore) > 0 && MatchAnyGlob(pathsIgnore, f) {
				continue
			}
			if len(paths) == 0 || MatchAnyGlob(paths, f) {
				matchedFile = true
				break
			}
		}
		if !matchedFile {
			return false, "changed files did not match path filters"
		}
	}
	return true, ""
}
