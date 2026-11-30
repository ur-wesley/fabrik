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
