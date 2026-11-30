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
func (s *Service) GetDiffContext(ctx context.Context, repoPath, scope string, ignoreWhitespace bool) (*Snapshot, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return nil, err
	}
	ctx = normContext(ctx)
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		normScope = "working"
	}

	diffArgs := []string{"diff", "--no-color", "--find-renames"}
	statArgs := []string{"diff", "--numstat", "--find-renames"}
	nameArgs := []string{"diff", "--name-status", "--find-renames"}
	if ignoreWhitespace {
		diffArgs = append(diffArgs, "-w")
		statArgs = append(statArgs, "-w")
	}

	hasHead := gitHasHead(ctx, repo)
	baseRef := ""
	includeUntracked := false
	staged := false

	switch normScope {
	case "staged":
		staged = true
		if hasHead {
			diffArgs = append(diffArgs, "--cached", "HEAD")
			statArgs = append(statArgs, "--cached", "HEAD")
			nameArgs = append(nameArgs, "--cached", "HEAD")
		} else {
			diffArgs = append(diffArgs, "--cached")
			statArgs = append(statArgs, "--cached")
			nameArgs = append(nameArgs, "--cached")
		}
	case "unstaged":
		includeUntracked = true
	case "branch":
		if !hasHead {
			return &Snapshot{Scope: normScope, Files: []FileStat{}}, nil
		}
		baseRef = resolveBranchBaseRef(ctx, repo)
		rng := baseRef + "..HEAD"
		diffArgs = append(diffArgs, rng)
		statArgs = append(statArgs, rng)
		nameArgs = append(nameArgs, rng)
	default:
		normScope = "working"
		includeUntracked = true
		if hasHead {
			diffArgs = append(diffArgs, "HEAD")
			statArgs = append(statArgs, "HEAD")
			nameArgs = append(nameArgs, "HEAD")
		}
	}

	rawDiff, err := runGit(ctx, repo, diffArgs...)
	if err != nil {
		return nil, err
	}
	numRaw, err := runGit(ctx, repo, statArgs...)
	if err != nil {
		return nil, err
	}
	nameRaw, err := runGit(ctx, repo, nameArgs...)
	if err != nil {
		return nil, err
	}
	files := parseGitNameStatus(nameRaw, parseGitNumstat(numRaw), staged)

	var diffBuf strings.Builder
	diffBuf.WriteString(rawDiff)

	if includeUntracked {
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

	truncated := false
	if len(fullRaw) > maxDiffBytes {
		fullRaw = fullRaw[:maxDiffBytes]
		truncated = true
	}

	return &Snapshot{
		Scope:     normScope,
		BaseRef:   baseRef,
		RawDiff:   fullRaw,
		Files:     files,
		TotalAdds: totalAdds,
		TotalDels: totalDels,
		Truncated: truncated,
	}, nil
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
		data, ferr := os.ReadFile(abs)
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
