package desktop

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const (
	fullReadMaxBytes = 2 * 1024 * 1024
	// binaryReadMaxBytes stays below the 32 MiB WebSocket frame limit even after Base64 inflation (~4/3), so a
	// maximum-size image still arrives in one frame instead of dropping the connection.
	binaryReadMaxBytes = 22 * 1024 * 1024
)

// RepoFileContent carries full (bounded) read-only file contents for the in-app viewer.
type RepoFileContent struct {
	MimeType    string `json:"mime_type"`
	AbsPath     string `json:"abs_path"`
	Content     string `json:"content"`
	Path        string `json:"path"`
	PreviewKind string `json:"preview_kind"`
	Language    string `json:"language"`
	FocusCol    int    `json:"focus_col"`
	SizeBytes   int64  `json:"size_bytes"`
	FocusLine   int    `json:"focus_line"`
	LineCount   int    `json:"line_count"`
	IsDir       bool   `json:"is_dir"`
	Exists      bool   `json:"exists"`
	Binary      bool   `json:"binary"`
	Truncated   bool   `json:"truncated"`
}

// RepoBinaryContent carries bounded base64-encoded binary contents (images, PDFs) for in-app preview.
type RepoBinaryContent struct {
	Path        string `json:"path"`
	AbsPath     string `json:"abs_path"`
	MimeType    string `json:"mime_type"`
	PreviewKind string `json:"preview_kind"`
	DataBase64  string `json:"data_base64"`
	SizeBytes   int64  `json:"size_bytes"`
	Exists      bool   `json:"exists"`
	IsDir       bool   `json:"is_dir"`
	TooLarge    bool   `json:"too_large"`
}

// openRepoRootFile opens rel within repoPath through an os.Root so every path
// component is checked against the repository at open time rather than in a
// separate EvalSymlinks+Open check-then-open window.
func openRepoRootFile(repoPath, rel string) (*os.File, os.FileInfo, error) {
	absRepo := repopath.CleanAbs(repoPath)
	if absRepo == "" {
		return nil, nil, fmt.Errorf("fabrik: repository path is required")
	}
	root, err := os.OpenRoot(absRepo)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	return openRootedRepoFile(root, absRepo, rel)
}

func openRootedRepoFile(root *os.Root, absRepo, rel string) (*os.File, os.FileInfo, error) {
	name := filepath.FromSlash(strings.TrimPrefix(strings.TrimSpace(rel), "/"))
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) ||
		strings.HasPrefix(name, ".."+string(filepath.Separator)) {
		return nil, nil, fmt.Errorf("fabrik: path escapes repository")
	}
	f, err := root.Open(name)
	if err == nil {
		info, serr := f.Stat()
		if serr != nil {
			_ = f.Close()
			return nil, nil, serr
		}
		return f, info, nil
	}
	// os.Root rejects absolute symlinks even when their target stays inside the
	// root. Resolve such a link once, verify containment, and open the contained
	// target through the same root.
	linfo, lerr := root.Lstat(name)
	if lerr != nil || linfo.Mode()&os.ModeSymlink == 0 {
		return nil, nil, err
	}
	resolved, rerr := filepath.EvalSymlinks(filepath.Join(absRepo, name))
	if rerr != nil {
		return nil, nil, err
	}
	if verr := repopath.VerifyContainedSymlinks(absRepo, resolved); verr != nil {
		return nil, nil, fmt.Errorf("fabrik: path escapes repository: %w", verr)
	}
	targetRel, rerr := filepath.Rel(absRepo, resolved)
	if rerr != nil || targetRel == "." || targetRel == ".." ||
		strings.HasPrefix(targetRel, ".."+string(filepath.Separator)) {
		return nil, nil, fmt.Errorf("fabrik: path escapes repository")
	}
	f2, ferr := root.Open(targetRel)
	if ferr != nil {
		return nil, nil, ferr
	}
	info, serr := f2.Stat()
	if serr != nil {
		_ = f2.Close()
		return nil, nil, serr
	}
	return f2, info, nil
}

// ReadRepoFile reads a repo file up to 2 MiB for read-only in-app viewing.
func ReadRepoFile(repoPath, fileRef string) (*RepoFileContent, error) {
	filePart, lineFromRef, colFromRef := repopath.SplitFileRef(fileRef)
	abs, rel, err := repopath.ResolveWithRel(repoPath, filePart)
	if err != nil {
		return nil, err
	}

	kind, mimeType, _ := classifyRepoFile(rel, nil)
	out := &RepoFileContent{
		Path:        rel,
		AbsPath:     abs,
		Language:    languageFromExt(rel),
		MimeType:    mimeType,
		PreviewKind: string(kind),
		FocusLine:   lineFromRef,
		FocusCol:    colFromRef,
	}

	f, info, openErr := openRepoRootFile(repoPath, rel)
	if openErr != nil {
		if errors.Is(openErr, fs.ErrNotExist) {
			out.Exists = false
			return out, nil
		}
		return nil, openErr
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()
	out.Exists = true
	out.IsDir = info.IsDir()
	out.SizeBytes = info.Size()
	if out.IsDir {
		return out, nil
	}

	data, truncated, totalLines, err := readBoundedFile(f, fullReadMaxBytes)
	if err != nil {
		return nil, err
	}
	out.Truncated = truncated

	kind, mimeType, isBin := classifyRepoFile(rel, data)
	out.PreviewKind = string(kind)
	out.MimeType = mimeType
	if isBin {
		out.Binary = true
		return out, nil
	}

	out.Content = string(data)
	if truncated {
		out.LineCount = totalLines
	} else {
		out.LineCount = countContentLines(data)
	}
	return out, nil
}

// ReadRepoBinaryFile reads a bounded binary repo file (up to 22 MiB) encoded as base64.
func ReadRepoBinaryFile(repoPath, fileRef string) (*RepoBinaryContent, error) {
	filePart, _, _ := repopath.SplitFileRef(fileRef)
	abs, rel, err := repopath.ResolveWithRel(repoPath, filePart)
	if err != nil {
		return nil, err
	}

	kind, mimeType, _ := classifyRepoFile(rel, nil)
	out := &RepoBinaryContent{
		Path:        rel,
		AbsPath:     abs,
		MimeType:    mimeType,
		PreviewKind: string(kind),
	}

	f, info, openErr := openRepoRootFile(repoPath, rel)
	if openErr != nil {
		if errors.Is(openErr, fs.ErrNotExist) {
			out.Exists = false
			return out, nil
		}
		return nil, openErr
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()
	out.Exists = true
	out.IsDir = info.IsDir()
	out.SizeBytes = info.Size()
	if out.IsDir {
		return out, nil
	}
	if info.Size() > binaryReadMaxBytes {
		out.TooLarge = true
		return out, nil
	}

	limited := io.LimitReader(f, binaryReadMaxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > binaryReadMaxBytes {
		out.TooLarge = true
		return out, nil
	}

	kind, mimeType, _ = classifyRepoFile(rel, data)
	out.PreviewKind = string(kind)
	out.MimeType = mimeType
	out.DataBase64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}

func countContentLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// openAllowedArtifactFile validates a session-artifact absolute path from
// canvas_chat_artifacts (the strict allowlist for out-of-repo provider files)
// and returns the open file and its info. Missing files surface as
// fs.ErrNotExist so callers report Exists=false; directories, non-regular
// files, and symlinks escaping filepath.Dir(absPath) are rejected. Every open
// goes through os.OpenRoot so containment is enforced at open time.
func openAllowedArtifactFile(absPath string) (*os.File, os.FileInfo, error) {
	trimmed := strings.TrimSpace(absPath)
	if trimmed == "" {
		return nil, nil, fmt.Errorf("fabrik: artifact path is required")
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) {
		return nil, nil, fmt.Errorf("fabrik: artifact path must be absolute")
	}
	parent := filepath.Dir(clean)
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(clean)
	f, err := root.Open(name)
	if err == nil {
		return checkedArtifactFile(f)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	// os.Root rejects absolute symlinks even when they stay inside the artifact
	// directory. Resolve such a link once, verify it stays under the directory,
	// then open the contained target through a root on the resolved directory.
	linfo, lerr := root.Lstat(name)
	if lerr != nil || linfo.Mode()&os.ModeSymlink == 0 {
		return nil, nil, err
	}
	resolved, rerr := filepath.EvalSymlinks(clean)
	if rerr != nil {
		return nil, nil, rerr
	}
	parentResolved, perr := filepath.EvalSymlinks(parent)
	if perr != nil {
		return nil, nil, perr
	}
	rel, relErr := filepath.Rel(parentResolved, resolved)
	if relErr != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, nil, fmt.Errorf("fabrik: artifact symlink escapes its directory")
	}
	targetRoot, terr := os.OpenRoot(parentResolved)
	if terr != nil {
		return nil, nil, terr
	}
	defer func() { _ = targetRoot.Close() }()
	f2, oerr := targetRoot.Open(rel)
	if oerr != nil {
		return nil, nil, oerr
	}
	return checkedArtifactFile(f2)
}

func checkedArtifactFile(f *os.File) (*os.File, os.FileInfo, error) {
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("fabrik: artifact path is a directory")
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("fabrik: artifact path is not a regular file")
	}
	return f, info, nil
}

// artifactDisplayPath falls back to the cleaned absolute path when the
// recorded display path is blank.
func artifactDisplayPath(absPath, displayPath string) string {
	if rel := strings.TrimSpace(displayPath); rel != "" {
		return rel
	}
	return filepath.ToSlash(filepath.Clean(strings.TrimSpace(absPath)))
}

// ReadAllowedArtifactFile reads a session artifact (repo or external) up to
// 2 MiB for read-only in-app viewing. absPath must be the exact canonical
// path recorded in canvas_chat_artifacts for the session; displayPath is the
// recorded artifact path shown in the UI.
func ReadAllowedArtifactFile(absPath, displayPath string) (*RepoFileContent, error) {
	rel := artifactDisplayPath(absPath, displayPath)
	kind, mimeType, _ := classifyRepoFile(rel, nil)
	out := &RepoFileContent{
		Path:        rel,
		AbsPath:     strings.TrimSpace(absPath),
		Language:    languageFromExt(rel),
		MimeType:    mimeType,
		PreviewKind: string(kind),
	}

	f, info, err := openAllowedArtifactFile(absPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			out.Exists = false
			return out, nil
		}
		return nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()
	out.Exists = true
	out.SizeBytes = info.Size()

	data, truncated, totalLines, err := readBoundedFile(f, fullReadMaxBytes)
	if err != nil {
		return nil, err
	}
	out.Truncated = truncated

	kind, mimeType, isBin := classifyRepoFile(rel, data)
	out.PreviewKind = string(kind)
	out.MimeType = mimeType
	if isBin {
		out.Binary = true
		return out, nil
	}

	out.Content = string(data)
	if truncated {
		out.LineCount = totalLines
	} else {
		out.LineCount = countContentLines(data)
	}
	return out, nil
}

// ReadAllowedArtifactBinaryFile reads a bounded session-artifact binary (up
// to 22 MiB) encoded as base64. The same allowlist rules as
// ReadAllowedArtifactFile apply.
func ReadAllowedArtifactBinaryFile(absPath, displayPath string) (*RepoBinaryContent, error) {
	rel := artifactDisplayPath(absPath, displayPath)
	kind, mimeType, _ := classifyRepoFile(rel, nil)
	out := &RepoBinaryContent{
		Path:        rel,
		AbsPath:     strings.TrimSpace(absPath),
		MimeType:    mimeType,
		PreviewKind: string(kind),
	}

	f, info, err := openAllowedArtifactFile(absPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			out.Exists = false
			return out, nil
		}
		return nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()
	out.Exists = true
	out.SizeBytes = info.Size()
	if info.Size() > binaryReadMaxBytes {
		out.TooLarge = true
		return out, nil
	}

	limited := io.LimitReader(f, binaryReadMaxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > binaryReadMaxBytes {
		out.TooLarge = true
		return out, nil
	}

	kind, mimeType, _ = classifyRepoFile(rel, data)
	out.PreviewKind = string(kind)
	out.MimeType = mimeType
	out.DataBase64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}
