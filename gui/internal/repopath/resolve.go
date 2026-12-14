package repopath

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ExpandHome trims whitespace/quotes and expands a leading ~ to the user's home directory.
func ExpandHome(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 {
		first, last := trimmed[0], trimmed[len(trimmed)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		}
	}
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
		return trimmed
	}
	if strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, "~\\") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			rel := filepath.FromSlash(strings.ReplaceAll(trimmed[2:], "\\", "/"))
			return filepath.Join(home, rel)
		}
	}
	return trimmed
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func normalizeWindowsClean(cleaned string) string {
	if runtime.GOOS == "windows" && len(cleaned) >= 2 && isASCIIAlpha(cleaned[0]) && cleaned[1] == ':' {
		return strings.ToUpper(cleaned[:1]) + cleaned[1:]
	}
	return cleaned
}

// NormalizeKey returns a cleaned absolute path suitable as a map key across platforms.
func NormalizeKey(repoPath string) string {
	cleaned := CleanAbs(repoPath)
	if cleaned == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

// CleanAbs returns a cleaned absolute path preserving original casing (except canonicalizing Windows drive letters).
func CleanAbs(repoPath string) string {
	trimmed := ExpandHome(repoPath)
	if trimmed == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		trimmed = strings.ReplaceAll(trimmed, "/", "\\")
		if len(trimmed) == 2 && isASCIIAlpha(trimmed[0]) && trimmed[1] == ':' {
			trimmed += "\\"
		}
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return normalizeWindowsClean(filepath.Clean(trimmed))
	}
	return normalizeWindowsClean(filepath.Clean(abs))
}

// IsGitRepo reports whether path contains a .git entry.
func IsGitRepo(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}

// IsFabrikRepo reports whether path holds a .fabrik directory or issues.db store.
func IsFabrikRepo(path string) bool {
	if fi, err := os.Stat(filepath.Join(path, ".fabrik", "issues.db")); err == nil && !fi.IsDir() {
		return true
	}
	if fi, err := os.Stat(filepath.Join(path, ".fabrik")); err == nil && fi.IsDir() {
		return true
	}
	return false
}

// Resolve resolves filePath within repoPath and returns its cleaned absolute path, blocking traversal.
func Resolve(repoPath, filePath string) (string, error) {
	abs, _, err := ResolveWithRel(repoPath, filePath)
	return abs, err
}

// Resolver resolves many file refs inside one repository while evaluating the
// repository's own absolute path and symlinks only once, instead of per ref.
type Resolver struct {
	absRepo  string
	realRepo string
	realErr  error
}

// NewResolver prepares a resolver rooted at repoPath.
func NewResolver(repoPath string) (*Resolver, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return nil, errors.New("no repository path")
	}
	absRepo, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	realRepo, realErr := evalSymlinksWithMissingTail(absRepo)
	return &Resolver{absRepo: absRepo, realRepo: realRepo, realErr: realErr}, nil
}

// Resolve resolves filePath within the resolver's repository.
func (r *Resolver) Resolve(filePath string) (string, error) {
	abs, _, err := r.ResolveWithRel(filePath)
	return abs, err
}

// ResolveWithRel resolves filePath within the resolver's repository, falling
// back to a unique basename or suffix match.
func (r *Resolver) ResolveWithRel(filePath string) (abs string, rel string, err error) {
	return resolveInRepo(r.absRepo, r.realRepo, r.realErr, filePath)
}

// ResolveWithRel resolves filePath within repoPath, falling back to a unique basename or suffix match.
func ResolveWithRel(repoPath, filePath string) (abs string, rel string, err error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return "", "", errors.New("no repository path")
	}
	absRepo, err := filepath.Abs(repo)
	if err != nil {
		return "", "", err
	}
	realRepo, realErr := evalSymlinksWithMissingTail(absRepo)
	return resolveInRepo(absRepo, realRepo, realErr, filePath)
}

// resolveInRepo is the shared body of Resolve/ResolveWithRel with the repo path
// and its symlink target already computed.
func resolveInRepo(absRepo, realRepo string, realErr error, filePath string) (abs string, rel string, err error) {
	relIn := strings.TrimSpace(filePath)
	if relIn == "" {
		return "", "", errors.New("empty file path")
	}
	relIn = strings.TrimPrefix(relIn, "@")
	relIn = strings.TrimPrefix(relIn, "./")
	relSlash := strings.ReplaceAll(relIn, "\\", "/")
	relOS := filepath.FromSlash(relSlash)

	absPath := relOS
	if !filepath.IsAbs(relOS) {
		absPath = filepath.Join(absRepo, relOS)
	}
	absPath, err = filepath.Abs(absPath)
	if err != nil {
		return "", "", err
	}
	relOut, err := filepath.Rel(absRepo, absPath)
	if err != nil {
		return "", "", err
	}
	if strings.HasPrefix(relOut, ".."+string(filepath.Separator)) || relOut == ".." {
		return "", "", errors.New("path escapes repository")
	}
	if symErr := verifyContained(realRepo, realErr, absPath); symErr != nil {
		return "", "", symErr
	}
	relOutSlash := filepath.ToSlash(relOut)

	if st, statErr := os.Stat(absPath); statErr == nil && !st.IsDir() {
		return absPath, relOutSlash, nil
	}
	if resolved, ok := defaultIndex.FindUnique(absRepo, relSlash); ok {
		absResolved := filepath.Join(absRepo, filepath.FromSlash(resolved))
		if symErr := verifyContained(realRepo, realErr, absResolved); symErr == nil {
			if st, statErr := os.Stat(absResolved); statErr == nil && !st.IsDir() {
				return absResolved, resolved, nil
			}
		}
	}
	return absPath, relOutSlash, nil
}

// VerifyContainedSymlinks resolves symlinks on absRepo and absTarget (or its
// deepest existing ancestor) and returns an error if absTarget escapes absRepo.
func VerifyContainedSymlinks(absRepo, absTarget string) error {
	realRepo, err := evalSymlinksWithMissingTail(absRepo)
	if err != nil {
		return err
	}
	return verifyContained(realRepo, nil, absTarget)
}

// verifyContained checks absTarget against an already-resolved repo root.
func verifyContained(realRepo string, realErr error, absTarget string) error {
	if realErr != nil {
		return realErr
	}
	realTarget, err := evalSymlinksWithMissingTail(absTarget)
	if err != nil {
		return err
	}
	relReal, err := filepath.Rel(realRepo, realTarget)
	if err != nil {
		return err
	}
	if relReal == ".." || strings.HasPrefix(relReal, ".."+string(filepath.Separator)) {
		return errors.New("path escapes repository")
	}
	return nil
}

func evalSymlinksWithMissingTail(target string) (string, error) {
	cleaned := filepath.Clean(target)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved, nil
	}
	var tail []string
	cur := cleaned
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleaned, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
	}
}
