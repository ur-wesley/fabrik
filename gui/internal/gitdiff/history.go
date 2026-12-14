package gitdiff

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	defaultLogLimit = 50
	maxLogLimit     = 200
	commitFieldSep  = "\x1f"
	commitRecordSep = "\x1e"
	commitFormat    = "%H" + "%x1f" + "%h" + "%x1f" + "%P" + "%x1f" + "%D" + "%x1f" + "%s" +
		"%x1f" + "%b" + "%x1f" + "%an" + "%x1f" + "%ae" + "%x1f" + "%cI" + "%x1f" + "%cr" + "%x1e"
	commitFieldCount = 10
)

var shaPattern = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)

// CommitInfo describes one commit in history.
type CommitInfo struct {
	SHA          string   `json:"sha"`
	ShortSHA     string   `json:"short_sha"`
	Parents      []string `json:"parents"`
	Subject      string   `json:"subject"`
	Body         string   `json:"body"`
	Author       string   `json:"author"`
	AuthorEmail  string   `json:"author_email"`
	CommittedAt  string   `json:"committed_at"`
	RelativeTime string   `json:"relative_time"`
	Refs         []string `json:"refs"`
}

// CommitPage is one page of commit history.
type CommitPage struct {
	Commits []CommitInfo `json:"commits"`
	HasMore bool         `json:"has_more"`
}

// CommitDetail carries one commit's metadata, changed files and unified patch.
type CommitDetail struct {
	Patch     string     `json:"patch"`
	Commit    CommitInfo `json:"commit"`
	Files     []FileStat `json:"files"`
	Truncated bool       `json:"truncated"`
}

// StashEntry describes one entry in the stash list.
type StashEntry struct {
	Ref       string `json:"ref"`
	Message   string `json:"message"`
	Branch    string `json:"branch"`
	CreatedAt string `json:"created_at"`
	Index     int    `json:"index"`
}

// Log returns a page of commits reachable from ref (default HEAD).
func (s *Service) Log(repoPath, ref string, skip, limit int) (*CommitPage, error) {
	return s.LogContext(context.Background(), repoPath, ref, skip, limit)
}

// LogContext returns a page of commits while honoring ctx.
func (s *Service) LogContext(ctx context.Context, repoPath, ref string, skip, limit int) (*CommitPage, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	ctx = normContext(ctx)
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = "HEAD"
	}
	if strings.HasPrefix(ref, "-") {
		return nil, fmt.Errorf("invalid ref %q", ref)
	}
	if skip < 0 {
		skip = 0
	}
	switch {
	case limit <= 0:
		limit = defaultLogLimit
	case limit > maxLogLimit:
		limit = maxLogLimit
	}
	if ref == "HEAD" && !gitHasHead(ctx, repo) {
		return &CommitPage{Commits: []CommitInfo{}}, nil
	}

	raw, err := runGit(ctx, repo, "log", "--format="+commitFormat,
		"--skip="+strconv.Itoa(skip), "-n", strconv.Itoa(limit+1), ref, "--")
	if err != nil {
		return nil, err
	}
	commits := parseCommitRecords(raw)
	page := &CommitPage{Commits: commits}
	if len(commits) > limit {
		page.Commits = commits[:limit]
		page.HasMore = true
	}
	return page, nil
}

// CommitDetail returns metadata, changed files and patch for one commit.
func (s *Service) CommitDetail(repoPath, sha string) (*CommitDetail, error) {
	return s.CommitDetailContext(context.Background(), repoPath, sha)
}

// CommitDetailContext returns commit detail while honoring ctx.
func (s *Service) CommitDetailContext(ctx context.Context, repoPath, sha string) (*CommitDetail, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	ctx = normContext(ctx)
	ref, err := resolveCommitRef(ctx, repo, sha)
	if err != nil {
		return nil, err
	}

	metaRaw, err := runGit(ctx, repo, "log", "-1", "--format="+commitFormat, ref, "--")
	if err != nil {
		return nil, err
	}
	metas := parseCommitRecords(metaRaw)
	if len(metas) == 0 {
		return nil, fmt.Errorf("commit %q not found", sha)
	}

	numRaw, err := runGit(
		ctx, repo, "show", "--numstat", "--format=", "--find-renames", "-m", "--first-parent", ref, "--",
	)
	if err != nil {
		return nil, err
	}
	nameRaw, err := runGit(
		ctx, repo, "show", "--name-status", "--format=", "--find-renames", "-m", "--first-parent", ref, "--",
	)
	if err != nil {
		return nil, err
	}
	numstat, binaryPaths := parseGitNumstat(numRaw)
	files := parseGitNameStatus(nameRaw, numstat, false)
	markBinaryFiles(files, binaryPaths)
	if files == nil {
		files = []FileStat{}
	}

	patchBytes, truncated, err := runGitLimited(
		ctx, repo, maxDiffBytes, "show", "--format=", "--patch", "--find-renames", "-m", "--first-parent", ref, "--",
	)
	if err != nil {
		return nil, err
	}
	patch := string(patchBytes)
	if truncated || len(patch) > maxDiffBytes {
		patch = truncateUTF8(patch, maxDiffBytes)
		truncated = true
	}

	return &CommitDetail{
		Commit:    metas[0],
		Files:     files,
		Patch:     patch,
		Truncated: truncated,
	}, nil
}

// StashList returns all stash entries, newest first.
func (s *Service) StashList(repoPath string) ([]StashEntry, error) {
	return s.StashListContext(context.Background(), repoPath)
}

// StashListContext returns stash entries while honoring ctx.
func (s *Service) StashListContext(ctx context.Context, repoPath string) ([]StashEntry, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	raw, err := runGit(
		normContext(ctx), repo, "stash", "list",
		"--format=%gd"+commitFieldSep+"%gs"+commitFieldSep+"%cI"+commitRecordSep,
	)
	if err != nil {
		return nil, err
	}
	entries := []StashEntry{}
	for _, rec := range strings.Split(raw, commitRecordSep) {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, commitFieldSep, 3)
		if len(parts) != 3 {
			continue
		}
		branch, message := parseStashSubject(parts[1])
		entries = append(entries, StashEntry{
			Index:     len(entries),
			Ref:       parts[0],
			Message:   message,
			Branch:    branch,
			CreatedAt: parts[2],
		})
	}
	return entries, nil
}

// StashPush saves local changes to a new stash entry.
func (s *Service) StashPush(repoPath, message string, includeUntracked bool) error {
	return s.StashPushContext(context.Background(), repoPath, message, includeUntracked)
}

// StashPushContext saves local changes to a new stash entry while honoring ctx.
func (s *Service) StashPushContext(ctx context.Context, repoPath, message string, includeUntracked bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	args := []string{"stash", "push"}
	if includeUntracked {
		args = append(args, "--include-untracked")
	}
	if msg := strings.TrimSpace(message); msg != "" {
		args = append(args, "-m", msg)
	}
	_, err = runGit(normContext(ctx), repo, args...)
	return err
}

// StashPop applies and drops the stash entry at index.
func (s *Service) StashPop(repoPath string, index int) error {
	return s.StashPopContext(context.Background(), repoPath, index)
}

// StashPopContext applies and drops a stash entry while honoring ctx.
func (s *Service) StashPopContext(ctx context.Context, repoPath string, index int) error {
	return s.runStashOp(ctx, repoPath, index, "pop")
}

// StashApply applies the stash entry at index and keeps it.
func (s *Service) StashApply(repoPath string, index int) error {
	return s.StashApplyContext(context.Background(), repoPath, index)
}

// StashApplyContext applies a stash entry while honoring ctx.
func (s *Service) StashApplyContext(ctx context.Context, repoPath string, index int) error {
	return s.runStashOp(ctx, repoPath, index, "apply")
}

// StashDrop removes the stash entry at index without applying it.
func (s *Service) StashDrop(repoPath string, index int) error {
	return s.StashDropContext(context.Background(), repoPath, index)
}

// StashDropContext removes a stash entry while honoring ctx.
func (s *Service) StashDropContext(ctx context.Context, repoPath string, index int) error {
	return s.runStashOp(ctx, repoPath, index, "drop")
}

func (s *Service) runStashOp(ctx context.Context, repoPath string, index int, op string) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	if index < 0 {
		return fmt.Errorf("invalid stash index %d", index)
	}
	_, err = runGit(normContext(ctx), repo, "stash", op, fmt.Sprintf("stash@{%d}", index))
	return err
}

// resolveCommitRef validates sha as hex or a resolvable ref and returns the full commit id.
func resolveCommitRef(ctx context.Context, repo, sha string) (string, error) {
	sha = strings.TrimSpace(sha)
	if sha == "" || strings.HasPrefix(sha, "-") {
		return "", fmt.Errorf("invalid commit %q", sha)
	}
	out, ok := runGitAllowExit(ctx, repo, "rev-parse", "--verify", "--quiet", sha+"^{commit}")
	full := strings.TrimSpace(out)
	if !ok || full == "" {
		if shaPattern.MatchString(sha) {
			return "", fmt.Errorf("commit %q not found", sha)
		}
		return "", fmt.Errorf("invalid commit %q", sha)
	}
	return full, nil
}

func parseCommitRecords(raw string) []CommitInfo {
	commits := []CommitInfo{}
	for _, rec := range strings.Split(raw, commitRecordSep) {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		f := strings.Split(rec, commitFieldSep)
		if len(f) != commitFieldCount {
			continue
		}
		parents := []string{}
		if p := strings.TrimSpace(f[2]); p != "" {
			parents = strings.Fields(p)
		}
		refs := []string{}
		for _, r := range strings.Split(f[3], ", ") {
			if r = strings.TrimSpace(r); r != "" {
				refs = append(refs, r)
			}
		}
		commits = append(commits, CommitInfo{
			SHA:          f[0],
			ShortSHA:     f[1],
			Parents:      parents,
			Subject:      f[4],
			Body:         strings.TrimSpace(f[5]),
			Author:       f[6],
			AuthorEmail:  f[7],
			CommittedAt:  f[8],
			RelativeTime: f[9],
			Refs:         refs,
		})
	}
	return commits
}

// parseStashSubject splits "On main: msg" or "WIP on main: sha subject" into branch and message.
func parseStashSubject(subject string) (branch, message string) {
	rest := subject
	for _, prefix := range []string{"WIP on ", "On "} {
		if strings.HasPrefix(rest, prefix) {
			rest = strings.TrimPrefix(rest, prefix)
			break
		}
	}
	if idx := strings.Index(rest, ": "); idx >= 0 {
		return rest[:idx], rest[idx+2:]
	}
	return "", subject
}

// truncateUTF8 cuts s to at most n bytes without splitting a rune.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
