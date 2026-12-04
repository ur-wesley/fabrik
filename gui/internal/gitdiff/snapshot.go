package gitdiff

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// GetDiff inspects a git repository's diff for scope:
// "working" (default: HEAD + untracked), "unstaged" (index vs tree + untracked),
// "staged" (HEAD vs index), or "branch" (base ref vs HEAD).
func (s *Service) GetDiff(repoPath, scope string, ignoreWhitespace bool) (*Snapshot, error) {
	return s.GetDiffContext(context.Background(), repoPath, scope, ignoreWhitespace)
}

// GetDiffContext inspects a git repository's diff while honoring ctx cancellation.
func (s *Service) GetDiffContext(
	ctx context.Context,
	repoPath, scope string,
	ignoreWhitespace bool,
) (*Snapshot, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	ctx = normContext(ctx)
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		normScope = "working"
	}

	hasHead := gitHasHead(ctx, repo)
	plan := resolveDiffScope(ctx, repo, normScope, hasHead, ignoreWhitespace)
	if plan.empty {
		return &Snapshot{Scope: plan.normScope, Files: []FileStat{}}, nil
	}

	rawDiffBytes, diffTruncated, err := runGitLimited(ctx, repo, maxDiffBytes, plan.diffArgs...)
	if err != nil {
		return nil, err
	}
	numRaw, err := runGit(ctx, repo, plan.statArgs...)
	if err != nil {
		return nil, err
	}
	nameRaw, err := runGit(ctx, repo, plan.nameArgs...)
	if err != nil {
		return nil, err
	}
	files := parseGitNameStatus(nameRaw, parseGitNumstat(numRaw), plan.staged)

	var diffBuf strings.Builder
	diffBuf.Write(rawDiffBytes)

	if plan.includeUntracked && !diffTruncated {
		files = appendUntrackedFiles(ctx, repo, files, &diffBuf)
	}

	fullRaw := diffBuf.String()
	totalAdds, totalDels := 0, 0
	for i := range files {
		totalAdds += files[i].Additions
		totalDels += files[i].Deletions
		if !files[i].Binary && (strings.Contains(fullRaw, "Binary files a/"+files[i].Path) ||
			strings.Contains(fullRaw, "Binary files /dev/null and b/"+files[i].Path)) {
			files[i].Binary = true
		}
	}
	if files == nil {
		files = []FileStat{}
	}

	truncated := diffTruncated
	if len(fullRaw) > maxDiffBytes {
		fullRaw = fullRaw[:maxDiffBytes]
		truncated = true
	}

	return &Snapshot{
		Scope:     plan.normScope,
		BaseRef:   plan.baseRef,
		RawDiff:   fullRaw,
		Files:     files,
		TotalAdds: totalAdds,
		TotalDels: totalDels,
		Truncated: truncated,
	}, nil
}

// diffScopePlan holds the git arguments and flags for one diff scope.
type diffScopePlan struct {
	baseRef          string
	normScope        string
	diffArgs         []string
	statArgs         []string
	nameArgs         []string
	includeUntracked bool
	staged           bool
	empty            bool
}

// resolveDiffScope maps a scope name to the git arguments and flags GetDiffContext needs.
func resolveDiffScope(
	ctx context.Context,
	repo, normScope string,
	hasHead, ignoreWhitespace bool,
) diffScopePlan {
	plan := diffScopePlan{
		diffArgs:  []string{"diff", "--no-color", "--find-renames"},
		statArgs:  []string{"diff", "--numstat", "--find-renames"},
		nameArgs:  []string{"diff", "--name-status", "--find-renames"},
		normScope: normScope,
	}
	if ignoreWhitespace {
		plan.diffArgs = append(plan.diffArgs, "-w")
		plan.statArgs = append(plan.statArgs, "-w")
	}
	switch normScope {
	case "staged":
		plan.staged = true
		cached := []string{"--cached"}
		if hasHead {
			cached = append(cached, "HEAD")
		}
		plan.diffArgs = append(plan.diffArgs, cached...)
		plan.statArgs = append(plan.statArgs, cached...)
		plan.nameArgs = append(plan.nameArgs, cached...)
	case "unstaged":
		plan.includeUntracked = true
	case "branch":
		if !hasHead {
			plan.empty = true
			return plan
		}
		plan.baseRef = resolveBranchBaseRef(ctx, repo)
		rng := plan.baseRef + "..HEAD"
		plan.diffArgs = append(plan.diffArgs, rng)
		plan.statArgs = append(plan.statArgs, rng)
		plan.nameArgs = append(plan.nameArgs, rng)
	default:
		plan.normScope = "working"
		plan.includeUntracked = true
		if hasHead {
			plan.diffArgs = append(plan.diffArgs, "HEAD")
			plan.statArgs = append(plan.statArgs, "HEAD")
			plan.nameArgs = append(plan.nameArgs, "HEAD")
		}
	}
	return plan
}

func appendUntrackedFiles(ctx context.Context, repo string, files []FileStat, diffBuf *strings.Builder) []FileStat {
	untrackedRaw, err := runGit(ctx, repo, "ls-files", "--others", "--exclude-standard")
	if err != nil || strings.TrimSpace(untrackedRaw) == "" {
		return files
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f.Path] = true
	}
	addedCount := 0
	for _, rawRel := range strings.Split(untrackedRaw, "\n") {
		rel := strings.TrimSpace(rawRel)
		if rel == "" || seen[rel] || addedCount >= maxUntracked {
			continue
		}
		abs, rerr := repopath.Resolve(repo, rel)
		if rerr != nil {
			continue
		}
		info, serr := os.Stat(abs)
		if serr != nil || info.IsDir() || info.Size() > maxFilePairBytes {
			continue
		}
		data, ferr := os.ReadFile(abs) //nolint:gosec // abs validated via repo walk, size-checked
		if ferr != nil {
			continue
		}
		patch, adds, bin := synthesizeUntrackedPatch(rel, data)
		if diffBuf.Len() > 0 && !strings.HasSuffix(diffBuf.String(), "\n") {
			diffBuf.WriteByte('\n')
		}
		diffBuf.WriteString(patch)
		files = append(files, FileStat{
			Path:      filepath.ToSlash(rel),
			Status:    "?",
			Additions: adds,
			Binary:    bin,
		})
		addedCount++
	}
	return files
}
