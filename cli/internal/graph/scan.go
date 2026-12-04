package graph

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const maxFileSize = 1 << 20

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var skipDirs = map[string]bool{
	".git": true, ".fabrik": true, "vendor": true, "node_modules": true,
	"dist": true, "build": true, "target": true, "graphify-out": true,
	"bin": true, "obj": true, ".gradle": true,
	".venv": true, "venv": true, "__pycache__": true,
	".next": true, ".nuxt": true, ".svelte-kit": true,
	".cache": true, ".turbo": true, "out": true,
	"coverage": true, ".pnpm-store": true, ".worktrees": true,
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var extLang = map[string]string{
	".go":   "go",
	".rs":   "rust",
	".ts":   "typescript",
	".tsx":  "tsx",
	".js":   "javascript",
	".jsx":  "jsx",
	".py":   "python",
	".java": "java",
	".kt":   "kotlin",
	".kts":  "kotlin",
	".cs":   "c_sharp",
}

func langForPath(rel string) string {
	ext := strings.ToLower(filepath.Ext(rel))
	return extLang[ext]
}

func walkSourceFiles(repo string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(repo, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if langForPath(rel) == "" {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	return out, err
}

// fileStat returns mtime (unix seconds, UTC) and size for freshness
// bookkeeping (spec section 5: mtime + size, hash on size change only).
func fileStat(path string) (mtime, size int64, err error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}
	return st.ModTime().UTC().Unix(), st.Size(), nil
}
