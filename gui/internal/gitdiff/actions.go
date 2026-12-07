package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func resolveSlashRel(repoPath, filePath string) (abs, slash string, err error) {
	abs, err = repopath.Resolve(repoPath, filePath)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(repoPath, abs)
	if err != nil {
		return "", "", err
	}
	return abs, filepath.ToSlash(rel), nil
}

// StageFile stages a repo-relative file path.
func (s *Service) StageFile(repoPath, filePath string) error {
	return s.StageFileContext(context.Background(), repoPath, filePath)
}

// StageFileContext stages a repo-relative file path while honoring ctx.
func (s *Service) StageFileContext(ctx context.Context, repoPath, filePath string) error {
	_, slash, err := resolveSlashRel(repoPath, filePath)
	if err != nil {
		return err
	}
	_, err = runGit(ctx, repoPath, "add", "--", slash)
	return err
}

// UnstageFile unstages a repo-relative file path.
func (s *Service) UnstageFile(repoPath, filePath string) error {
	return s.UnstageFileContext(context.Background(), repoPath, filePath)
}

// UnstageFileContext unstages a repo-relative file path while honoring ctx.
func (s *Service) UnstageFileContext(ctx context.Context, repoPath, filePath string) error {
	_, slash, err := resolveSlashRel(repoPath, filePath)
	if err != nil {
		return err
	}
	ctx = normContext(ctx)
	if gitHasHead(ctx, repoPath) {
		_, err = runGit(ctx, repoPath, "reset", "HEAD", "--", slash)
		return err
	}
	_, err = runGit(ctx, repoPath, "rm", "--cached", "--", slash)
	return err
}

// DiscardFile discards working tree modifications for a tracked file or removes an untracked file.
func (s *Service) DiscardFile(repoPath, filePath string) error {
	return s.DiscardFileContext(context.Background(), repoPath, filePath)
}

// DiscardFileContext discards working tree modifications while honoring ctx.
func (s *Service) DiscardFileContext(ctx context.Context, repoPath, filePath string) error {
	abs, slash, err := resolveSlashRel(repoPath, filePath)
	if err != nil {
		return err
	}
	ctx = normContext(ctx)
	if _, tracked := runGitAllowExit(ctx, repoPath, "ls-files", "--error-unmatch", "--", slash); !tracked {
		return os.Remove(abs)
	}
	_, err = runGit(ctx, repoPath, "checkout", "--", slash)
	return err
}

// DiscardEntry discards all changes for one entry (index and working tree).
func (s *Service) DiscardEntry(repoPath, filePath, origPath string) error {
	return s.DiscardEntryContext(context.Background(), repoPath, filePath, origPath)
}

// DiscardEntryContext discards all changes for one entry while honoring ctx.
func (s *Service) DiscardEntryContext(ctx context.Context, repoPath, filePath, origPath string) error {
	abs, slash, err := resolveSlashRel(repoPath, filePath)
	if err != nil {
		return err
	}
	var origSlash string
	if origPath != "" {
		if _, origSlash, err = resolveSlashRel(repoPath, origPath); err != nil {
			return err
		}
	}
	ctx = normContext(ctx)
	if !gitHasHead(ctx, repoPath) {
		_, _ = runGitAllowExit(ctx, repoPath, "rm", "-f", "--cached", "--ignore-unmatch", "--", slash)
		if rmErr := os.Remove(abs); rmErr != nil && !os.IsNotExist(rmErr) {
			return rmErr
		}
		return nil
	}
	if _, inHead := runGitAllowExit(ctx, repoPath, "cat-file", "-e", "HEAD:"+slash); inHead {
		_, err = runGit(ctx, repoPath, "checkout", "HEAD", "--", slash)
		if err != nil {
			return err
		}
	} else {
		if _, tracked := runGitAllowExit(ctx, repoPath, "ls-files", "--error-unmatch", "--", slash); tracked {
			if _, err = runGit(ctx, repoPath, "rm", "-f", "--ignore-unmatch", "--", slash); err != nil {
				return err
			}
		}
		if rmErr := os.Remove(abs); rmErr != nil && !os.IsNotExist(rmErr) {
			return rmErr
		}
	}
	if origPath != "" && origPath != filePath && origSlash != "" {
		if _, inHead := runGitAllowExit(ctx, repoPath, "cat-file", "-e", "HEAD:"+origSlash); inHead {
			_, err = runGit(ctx, repoPath, "checkout", "HEAD", "--", origSlash)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// DiscardAll discards all changes in the repo.
func (s *Service) DiscardAll(repoPath string, includeUntracked bool) error {
	return s.DiscardAllContext(context.Background(), repoPath, includeUntracked)
}

// DiscardAllContext discards all changes while honoring ctx.
func (s *Service) DiscardAllContext(ctx context.Context, repoPath string, includeUntracked bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	ctx = normContext(ctx)
	if gitHasHead(ctx, repo) {
		if _, err = runGit(ctx, repo, "reset", "--hard", "HEAD"); err != nil {
			return err
		}
		if includeUntracked {
			_, err = runGit(ctx, repo, "clean", "-fd")
			return err
		}
		return nil
	}
	// Unborn repo: no HEAD to reset to. Clear the index and drop staged files.
	var staged []string
	if out, ok := runGitAllowExit(ctx, repo, "diff", "--cached", "--name-only", "-z"); ok {
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				staged = append(staged, p)
			}
		}
	}
	if _, err = runGit(ctx, repo, "read-tree", "--empty"); err != nil {
		return err
	}
	if includeUntracked {
		for _, p := range staged {
			if absPath, resolveErr := repopath.Resolve(repo, p); resolveErr == nil {
				_ = os.Remove(absPath)
			}
		}
		_, err = runGit(ctx, repo, "clean", "-fd")
		return err
	}
	return nil
}

// ApplyPatch applies or reverses a unified patch against the index or working tree.
func (s *Service) ApplyPatch(repoPath, patch string, cached, reverse bool) error {
	return s.ApplyPatchContext(context.Background(), repoPath, patch, cached, reverse)
}

// ApplyPatchContext applies or reverses a unified patch while honoring ctx.
func (s *Service) ApplyPatchContext(ctx context.Context, repoPath, patch string, cached, reverse bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(patch) == "" {
		return errors.New("empty patch")
	}
	args := []string{"apply", "--unidiff-zero"}
	if cached {
		args = append(args, "--cached")
	}
	if reverse {
		args = append(args, "--reverse")
	}
	args = append(args, "-")

	cctx, cancel := context.WithTimeout(normContext(ctx), diffTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	proc.HideWindow(cmd)
	cmd.Dir = repo
	cmd.Env = repopath.GitEnv()
	cmd.Stdin = strings.NewReader(patch)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("git apply: %s", msg)
	}
	return nil
}
