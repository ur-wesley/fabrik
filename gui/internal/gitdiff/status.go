package gitdiff

import (
	"context"
	"strconv"
	"strings"
)

// RepoStatusFile describes one path in the working tree status.
// IndexStatus and WorktreeStatus hold the porcelain XY codes as single
// characters ("M", "A", "D", "R", "C", "T", "U"); "" means unchanged and
// untracked entries use "?" for both.
type RepoStatusFile struct {
	Path           string `json:"path"`
	OrigPath       string `json:"orig_path,omitempty"`
	IndexStatus    string `json:"index_status"`
	WorktreeStatus string `json:"worktree_status"`
	Staged         bool   `json:"staged"`
	Unstaged       bool   `json:"unstaged"`
	Untracked      bool   `json:"untracked"`
	Conflicted     bool   `json:"conflicted"`
}

// RepoStatus summarizes branch position and working tree state of a repo.
type RepoStatus struct {
	Branch     string           `json:"branch"`
	HeadSHA    string           `json:"head_sha"`
	Upstream   string           `json:"upstream"`
	Staged     []RepoStatusFile `json:"staged"`
	Unstaged   []RepoStatusFile `json:"unstaged"`
	Untracked  []RepoStatusFile `json:"untracked"`
	Conflicted []RepoStatusFile `json:"conflicted"`
	Ahead      int              `json:"ahead"`
	Behind     int              `json:"behind"`
	IsGit      bool             `json:"is_git"`
	Detached   bool             `json:"detached"`
	Clean      bool             `json:"clean"`
}

// RepoStatus returns branch and working tree status for repoPath.
func (s *Service) RepoStatus(repoPath string) (*RepoStatus, error) {
	return s.RepoStatusContext(context.Background(), repoPath)
}

// RepoStatusContext returns branch and working tree status for repoPath while honoring ctx.
func (s *Service) RepoStatusContext(ctx context.Context, repoPath string) (*RepoStatus, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	out, err := runGit(
		ctx, repo, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all",
	)
	if err != nil {
		return nil, err
	}
	return parseRepoStatus(out), nil
}

func parseRepoStatus(out string) *RepoStatus {
	st := &RepoStatus{
		IsGit:      true,
		Staged:     []RepoStatusFile{},
		Unstaged:   []RepoStatusFile{},
		Untracked:  []RepoStatusFile{},
		Conflicted: []RepoStatusFile{},
	}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		line := fields[i]
		switch {
		case strings.HasPrefix(line, "# "):
			parseStatusHeader(st, line)
		case strings.HasPrefix(line, "1 "):
			parts := strings.SplitN(line, " ", 9)
			if len(parts) == 9 {
				st.addChanged(parts[1], parts[8], "")
			}
		case strings.HasPrefix(line, "2 "):
			parts := strings.SplitN(line, " ", 10)
			if len(parts) == 10 && i+1 < len(fields) {
				i++
				st.addChanged(parts[1], parts[9], fields[i])
			}
		case strings.HasPrefix(line, "u "):
			parts := strings.SplitN(line, " ", 11)
			if len(parts) == 11 && len(parts[1]) == 2 {
				f := RepoStatusFile{
					Path:           parts[10],
					IndexStatus:    string(parts[1][0]),
					WorktreeStatus: string(parts[1][1]),
					Conflicted:     true,
				}
				st.Conflicted = append(st.Conflicted, f)
			}
		case strings.HasPrefix(line, "? "):
			st.Untracked = append(st.Untracked, RepoStatusFile{
				Path:           line[2:],
				IndexStatus:    "?",
				WorktreeStatus: "?",
				Untracked:      true,
			})
		}
	}
	st.Clean = len(st.Staged) == 0 && len(st.Unstaged) == 0 &&
		len(st.Untracked) == 0 && len(st.Conflicted) == 0
	return st
}

// addChanged records an ordinary ("1") or rename/copy ("2") entry. A file
// with both index and worktree changes lands in both Staged and Unstaged.
func (st *RepoStatus) addChanged(xy, path, origPath string) {
	if len(xy) != 2 {
		return
	}
	f := RepoStatusFile{
		Path:           path,
		OrigPath:       origPath,
		IndexStatus:    statusChar(xy[0]),
		WorktreeStatus: statusChar(xy[1]),
		Staged:         xy[0] != '.',
		Unstaged:       xy[1] != '.',
	}
	if f.Staged {
		st.Staged = append(st.Staged, f)
	}
	if f.Unstaged {
		st.Unstaged = append(st.Unstaged, f)
	}
}

func statusChar(b byte) string {
	if b == '.' {
		return ""
	}
	return string(b)
}

func parseStatusHeader(st *RepoStatus, line string) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return
	}
	value := strings.Join(fields[2:], " ")
	switch fields[1] {
	case "branch.oid":
		if value != "(initial)" {
			st.HeadSHA = value
		}
	case "branch.head":
		if value == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = value
		}
	case "branch.upstream":
		st.Upstream = value
	case "branch.ab":
		if len(fields) >= 4 {
			if v, err := strconv.Atoi(strings.TrimPrefix(fields[2], "+")); err == nil {
				st.Ahead = v
			}
			if v, err := strconv.Atoi(strings.TrimPrefix(fields[3], "-")); err == nil {
				st.Behind = v
			}
		}
	}
}
