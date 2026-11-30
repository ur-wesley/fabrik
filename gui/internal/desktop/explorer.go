package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// RevealInExplorer opens the OS file manager at dir.
func RevealInExplorer(dir string) error {
	return launcher.OpenDirectory(dir)
}

// RevealRepoFileInExplorer opens the OS file manager revealing/selecting fileRef inside repoPath.
func RevealRepoFileInExplorer(repoPath, fileRef string) error {
	abs, _, err := resolveRepoExplorerTarget(repoPath, fileRef)
	if err != nil {
		return err
	}
	fi, statErr := os.Stat(abs)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			parent := nearestExistingDir(filepath.Dir(abs), repoPath)
			if parent != "" {
				return launcher.OpenDirectory(parent)
			}
		}
		return statErr
	}
	if fi.IsDir() {
		return launcher.OpenDirectory(abs)
	}
	return launcher.RevealFile(abs)
}

func resolveRepoExplorerTarget(repoPath, fileRef string) (string, string, error) {
	filePart, _, _ := repopath.SplitFileRef(fileRef)
	if strings.TrimSpace(filePart) == "" {
		return "", "", errors.New("empty file path")
	}
	return repopath.ResolveWithRel(repoPath, filePart)
}

func nearestExistingDir(start, repoRoot string) string {
	absRoot, err := filepath.Abs(strings.TrimSpace(repoRoot))
	if err != nil {
		return ""
	}
	cur := filepath.Clean(start)
	for cur != "" {
		if rel, relErr := filepath.Rel(absRoot, cur); relErr != nil ||
			rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			break
		}
		if fi, err := os.Stat(cur); err == nil && fi.IsDir() {
			return cur
		}
		next := filepath.Dir(cur)
		if next == cur {
			break
		}
		cur = next
	}
	if fi, err := os.Stat(absRoot); err == nil && fi.IsDir() {
		return absRoot
	}
	return ""
}
