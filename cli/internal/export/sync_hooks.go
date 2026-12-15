package export

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	syncHookBegin = "# BEGIN FABRIK SYNC HOOK"
	syncHookEnd   = "# END FABRIK SYNC HOOK"
)

type syncHookSpec struct {
	name   string
	action string
}

// InstallSyncHooks appends non-destructive Fabrik blocks to post-merge,
// post-checkout, and pre-commit. Any existing hook content is preserved.
func InstallSyncHooks(ctx context.Context, repoRoot string) ([]string, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return nil, err
	}
	dir, err := hooksDir(ctx, root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}

	specs := []syncHookSpec{
		{name: "post-merge", action: "import"},
		{name: "post-checkout", action: "import"},
		{name: "pre-commit", action: "export"},
	}
	var installed []string
	for _, spec := range specs {
		path := filepath.Join(dir, spec.name)
		if err := writeHookBlock(path, spec.action); err != nil {
			return installed, err
		}
		installed = append(installed, path)
	}
	return installed, nil
}

// RemoveSyncHooks removes only the Fabrik blocks, leaving user hook content.
func RemoveSyncHooks(ctx context.Context, repoRoot string) ([]string, error) {
	root, err := normalizeRepoRoot(repoRoot)
	if err != nil {
		return nil, err
	}
	dir, err := hooksDir(ctx, root)
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, name := range []string{"post-merge", "post-checkout", "pre-commit"} {
		path := filepath.Join(dir, name)
		ok, rerr := stripHookBlock(path)
		if rerr != nil {
			return removed, rerr
		}
		if ok {
			removed = append(removed, path)
		}
	}
	return removed, nil
}

func hooksDir(ctx context.Context, repoRoot string) (string, error) {
	out, err := runGit(ctx, repoRoot, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(out)
	if dir == "" {
		return filepath.Join(repoRoot, ".git", "hooks"), nil
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(repoRoot, dir)
	}
	return filepath.Clean(dir), nil
}

func writeHookBlock(path, action string) error {
	cleanPath := filepath.Clean(path)
	existing, err := os.ReadFile(cleanPath)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	desiredMode := os.FileMode(0o700)
	if existed {
		if info, statErr := os.Stat(cleanPath); statErr == nil {
			desiredMode = info.Mode().Perm() | 0o100
		}
	}
	content := stripHookBlockText(string(existing))
	if strings.TrimSpace(content) == "" {
		content = "#!/bin/sh\n"
	} else if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += buildHookBlock(action)
	if err := os.WriteFile(cleanPath, []byte(content), 0o600); err != nil {
		return err
	}
	// Preserve existing hook permissions and ensure the owner-exec bit; only
	// brand-new hooks fall back to 0o700.
	chmodErr := os.Chmod(cleanPath, desiredMode) //nolint:gosec // G302: git hooks must be executable
	if chmodErr != nil && !errors.Is(chmodErr, fs.ErrInvalid) {
		return chmodErr
	}
	return nil
}

func buildHookBlock(action string) string {
	command := fmt.Sprintf("fabrik sync %s --quiet", action)
	return syncHookBegin + "\n" +
		"if command -v fabrik >/dev/null 2>&1; then\n" +
		"  " + command + " >/dev/null 2>&1 || true\n" +
		"fi\n" +
		syncHookEnd + "\n"
}

func stripHookBlock(path string) (bool, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	original := string(raw)
	stripped := stripHookBlockText(original)
	if stripped == original {
		return false, nil
	}
	trimmed := strings.TrimSpace(stripped)
	if trimmed == "" || trimmed == "#!/bin/sh" {
		if err := os.Remove(filepath.Clean(path)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		return true, nil
	}
	if err := os.WriteFile(filepath.Clean(path), []byte(stripped), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func stripHookBlockText(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	inside := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case syncHookBegin:
			inside = true
			continue
		case syncHookEnd:
			inside = false
			continue
		}
		if inside {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
