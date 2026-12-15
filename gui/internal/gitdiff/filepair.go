package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func readRootFileLimited(root *os.Root, rel string, maxBytes int64) ([]byte, bool, error) {
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if info.Size() > maxBytes {
		return nil, true, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > maxBytes {
		return nil, true, nil
	}
	return data, false, nil
}

func readFileLimited(repo, rel string, maxBytes int64) ([]byte, bool, error) {
	absRepo := repopath.CleanAbs(repo)
	if absRepo == "" {
		return nil, false, errors.New("repository path is required")
	}
	root, err := os.OpenRoot(absRepo)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = root.Close() }()
	return readRootFileLimited(root, rel, maxBytes)
}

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
	_, rel, err := repopath.ResolveWithRel(repo, filePath)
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
	var oldTooLarge, newTooLarge bool
	hasHead := gitHasHead(ctx, repo)

	showLimited := func(ref string) ([]byte, bool) {
		data, trunc, serr := runGitLimited(ctx, repo, maxFilePairBytes, "show", ref)
		if serr != nil {
			return nil, false
		}
		return data, trunc
	}

	switch normScope {
	case "staged":
		if hasHead {
			oldBytes, oldTooLarge = showLimited("HEAD:" + slashRel)
		}
		newBytes, newTooLarge = showLimited(":" + slashRel)
	case "unstaged":
		if data, trunc, okErr := runGitLimited(ctx, repo, maxFilePairBytes, "show", ":"+slashRel); okErr == nil {
			oldBytes, oldTooLarge = data, trunc
		} else if hasHead {
			oldBytes, oldTooLarge = showLimited("HEAD:" + slashRel)
		}
		if data, tooLarge, rerr := readFileLimited(repo, slashRel, maxFilePairBytes); rerr == nil {
			newBytes, newTooLarge = data, tooLarge
		}
	case "branch":
		if hasHead {
			baseRef := resolveBranchBaseRef(ctx, repo)
			oldBytes, oldTooLarge = showLimited(baseRef + ":" + slashRel)
			newBytes, newTooLarge = showLimited("HEAD:" + slashRel)
		}
	default:
		if hasHead {
			oldBytes, oldTooLarge = showLimited("HEAD:" + slashRel)
		}
		if data, tooLarge, rerr := readFileLimited(repo, slashRel, maxFilePairBytes); rerr == nil {
			newBytes, newTooLarge = data, tooLarge
		}
	}

	if oldTooLarge || newTooLarge || len(oldBytes) > maxFilePairBytes || len(newBytes) > maxFilePairBytes {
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
