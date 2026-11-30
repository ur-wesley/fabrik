package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// GetFilePair returns old and new full contents for filePath under scope.
func (s *Service) GetFilePair(repoPath, filePath, scope string) (*FilePair, error) {
	return s.GetFilePairContext(context.Background(), repoPath, filePath, scope)
}

// GetFilePairContext returns old and new full contents for filePath while honoring ctx.
func (s *Service) GetFilePairContext(ctx context.Context, repoPath, filePath, scope string) (*FilePair, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return nil, errors.New("repository path is required")
	}
	abs, err := repopath.Resolve(repo, filePath)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(repo, abs)
	if err != nil {
		return nil, err
	}
	slashRel := filepath.ToSlash(rel)
	ctx = normContext(ctx)
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		normScope = "working"
	}

	var oldBytes, newBytes []byte
	hasHead := gitHasHead(ctx, repo)

	switch normScope {
	case "staged":
		if hasHead {
			if out, ok := runGitAllowExit(ctx, repo, "show", "HEAD:"+slashRel); ok {
				oldBytes = []byte(out)
			}
		}
		if out, ok := runGitAllowExit(ctx, repo, "show", ":"+slashRel); ok {
			newBytes = []byte(out)
		}
	case "unstaged":
		if out, ok := runGitAllowExit(ctx, repo, "show", ":"+slashRel); ok {
			oldBytes = []byte(out)
		} else if hasHead {
			if out, ok := runGitAllowExit(ctx, repo, "show", "HEAD:"+slashRel); ok {
				oldBytes = []byte(out)
			}
		}
		if data, rerr := os.ReadFile(abs); rerr == nil { //nolint:gosec // abs validated via repopath.Resolve within repo
			newBytes = data
		}
	case "branch":
		if hasHead {
			baseRef := resolveBranchBaseRef(ctx, repo)
			if out, ok := runGitAllowExit(ctx, repo, "show", baseRef+":"+slashRel); ok {
				oldBytes = []byte(out)
			}
			if out, ok := runGitAllowExit(ctx, repo, "show", "HEAD:"+slashRel); ok {
				newBytes = []byte(out)
			}
		}
	default:
		if hasHead {
			if out, ok := runGitAllowExit(ctx, repo, "show", "HEAD:"+slashRel); ok {
				oldBytes = []byte(out)
			}
		}
		if data, rerr := os.ReadFile(abs); rerr == nil { //nolint:gosec // abs validated via repopath.Resolve within repo
			newBytes = data
		}
	}

	if len(oldBytes) > maxFilePairBytes || len(newBytes) > maxFilePairBytes {
		return &FilePair{Path: slashRel, TooLarge: true}, nil
	}
	if bytes.IndexByte(oldBytes, 0) >= 0 || bytes.IndexByte(newBytes, 0) >= 0 {
		return &FilePair{Path: slashRel, Binary: true}, nil
	}
	return &FilePair{
		Path:       slashRel,
		OldContent: string(oldBytes),
		NewContent: string(newBytes),
	}, nil
}
