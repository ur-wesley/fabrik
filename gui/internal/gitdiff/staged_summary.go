package gitdiff

import (
	"bytes"
	"context"
	"strings"
)

// maxSummaryDiffBytes bounds the staged diff handed to the AI commit writer.
const maxSummaryDiffBytes = 48 * 1024

// lockfileExcludes keeps generated lock files out of the AI diff body; they
// still show up in the --stat file list.
//
//nolint:gochecknoglobals // process-wide exclusion list; immutable after init, safe for concurrent reads.
var lockfileExcludes = []string{
	":(exclude,glob)**/bun.lock",
	":(exclude,glob)**/bun.lockb",
	":(exclude,glob)**/package-lock.json",
	":(exclude,glob)**/pnpm-lock.yaml",
	":(exclude,glob)**/yarn.lock",
	":(exclude,glob)**/go.sum",
	":(exclude,glob)**/Cargo.lock",
	":(exclude,glob)**/*.min.js",
}

// StagedSummary is the staged change set used to draft a commit message.
type StagedSummary struct {
	Branch         string   `json:"branch"`
	Stat           string   `json:"stat"`
	Diff           string   `json:"diff"`
	RecentSubjects []string `json:"recent_subjects"`
	Truncated      bool     `json:"truncated"`
	Empty          bool     `json:"empty"`
}

// StagedSummaryContext collects branch, staged stat, a bounded staged diff and
// recent commit subjects (for style) while honoring ctx.
func (s *Service) StagedSummaryContext(ctx context.Context, repoPath string) (*StagedSummary, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	names, err := runGit(ctx, repo, "diff", "--cached", "--name-only")
	if err != nil {
		return nil, err
	}
	sum := &StagedSummary{RecentSubjects: []string{}}
	if strings.TrimSpace(names) == "" {
		sum.Empty = true
		return sum, nil
	}
	if b, ok := runGitAllowExit(ctx, repo, "symbolic-ref", "--quiet", "--short", "HEAD"); ok {
		sum.Branch = strings.TrimSpace(b)
	}
	if sum.Stat, err = runGit(ctx, repo, "diff", "--cached", "--stat=120"); err != nil {
		return nil, err
	}
	base := []string{"diff", "--cached", "--no-color", "--no-ext-diff", "--find-renames", "-U3"}
	diffBytes, diffTruncated, err := runGitLimited(
		ctx, repo, maxSummaryDiffBytes, append(append(append([]string{}, base...), "--", "."), lockfileExcludes...)...,
	)
	if err != nil || len(bytes.TrimSpace(diffBytes)) == 0 {
		// Only lock files staged (or pathspec magic unsupported): use the plain diff.
		if diffBytes, diffTruncated, err = runGitLimited(ctx, repo, maxSummaryDiffBytes, base...); err != nil {
			return nil, err
		}
	}
	diff := string(diffBytes)
	if diffTruncated || len(diff) > maxSummaryDiffBytes {
		limit := min(len(diff), maxSummaryDiffBytes)
		cut := strings.LastIndex(diff[:limit], "\n")
		if cut <= 0 {
			cut = limit
		}
		diff = diff[:cut]
		sum.Truncated = true
	}
	sum.Diff = diff
	if gitHasHead(ctx, repo) {
		if log, lerr := runGit(ctx, repo, "log", "-10", "--format=%s"); lerr == nil {
			for _, l := range strings.Split(log, "\n") {
				if t := strings.TrimSpace(l); t != "" {
					sum.RecentSubjects = append(sum.RecentSubjects, t)
				}
			}
		}
	}
	return sum, nil
}
