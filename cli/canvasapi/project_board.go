package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// normalizeRepoKey returns a cleaned key for comparing repository paths across
// platforms. Paths are cleaned, symlinks resolved when the target exists, and
// converted to forward slashes; Windows comparison is case-insensitive.
func normalizeRepoKey(p string) string {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return ""
	}
	clean = filepath.Clean(clean)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && strings.TrimSpace(resolved) != "" {
		clean = filepath.Clean(resolved)
	}
	key := filepath.ToSlash(clean)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// EnsureProjectBoardForRepo returns the canvas project linked to repoPath and
// one of its boards, creating the project and a "Main" board when missing. It
// is idempotent: repeated calls for the same repository path reuse the project
// and its first existing board.
func EnsureProjectBoardForRepo(ctx context.Context, repoPath string) (Project, Board, error) {
	ctx = nonNilContext(ctx)
	trimmed := strings.TrimSpace(repoPath)
	if trimmed == "" {
		return Project{}, Board{}, errors.New("fabrik: repo path is required")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return Project{}, Board{}, fmt.Errorf("fabrik: invalid repo path %q: %w", trimmed, err)
	}
	clean := filepath.Clean(abs)
	fi, err := os.Stat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return Project{}, Board{}, fmt.Errorf("fabrik: repo path %q does not exist", clean)
		}
		return Project{}, Board{}, fmt.Errorf("fabrik: repo path %q unreadable: %w", clean, err)
	}
	if !fi.IsDir() {
		return Project{}, Board{}, fmt.Errorf("fabrik: repo path %q is not a directory", clean)
	}

	targetKey := normalizeRepoKey(clean)
	projects, err := canvasstore.ListProjects(ctx)
	if err != nil {
		return Project{}, Board{}, err
	}
	var proj Project
	found := false
	for _, p := range projects {
		if p.RepoPath == nil {
			continue
		}
		if normalizeRepoKey(*p.RepoPath) == targetKey {
			proj = p
			found = true
			break
		}
	}
	if !found {
		title := strings.TrimSpace(filepath.Base(clean))
		if title == "" || title == "." || title == string(filepath.Separator) {
			title = clean
		}
		proj, err = canvasstore.CreateProject(ctx, title, clean)
		if err != nil {
			return Project{}, Board{}, err
		}
	}
	// Best-effort touch: updating last_opened_at must never block opening a repo.
	_, _ = canvasstore.TouchProject(ctx, proj.ID)

	boards, err := canvasstore.ListBoards(ctx, proj.ID)
	if err != nil {
		return Project{}, Board{}, err
	}
	if len(boards) > 0 {
		return proj, boards[0], nil
	}
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	if err != nil {
		return Project{}, Board{}, err
	}
	return proj, board, nil
}
