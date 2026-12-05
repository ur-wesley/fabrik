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
func MatchBranchAndPaths(branches, branchesIgnore, paths, pathsIgnore []string, branch string,
	files []string) (bool, string) {
	b := strings.TrimSpace(branch)
	if ok, reason := matchBranchFilters(branches, branchesIgnore, b); !ok {
		return false, reason
	}
	return matchPathFilters(paths, pathsIgnore, files)
}

func matchBranchFilters(branches, branchesIgnore []string, branch string) (bool, string) {
	if len(branchesIgnore) > 0 && branch != "" && MatchAnyGlob(branchesIgnore, branch) {
		return false, "branch ignored: " + branch
	}
	if len(branches) > 0 && (branch == "" || !MatchAnyGlob(branches, branch)) {
		return false, "branch did not match filter: " + branch
	}
	return true, ""
}

func matchPathFilters(paths, pathsIgnore, files []string) (bool, string) {
	if len(paths) == 0 && len(pathsIgnore) == 0 {
		return true, ""
	}
	if len(files) == 0 {
		if len(paths) > 0 {
			return false, "no changed files matched paths filter"
		}
		return true, ""
	}
	return matchChangedFiles(paths, pathsIgnore, files)
}

func matchChangedFiles(paths, pathsIgnore, files []string) (bool, string) {
	for _, f := range files {
		if len(pathsIgnore) > 0 && MatchAnyGlob(pathsIgnore, f) {
			continue
		}
		if len(paths) == 0 || MatchAnyGlob(paths, f) {
			return true, ""
		}
	}
	return false, "changed files did not match path filters"
}
