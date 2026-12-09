package desktop

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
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

	info, statErr := os.Stat(abs)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			out.Exists = false
			return out, nil
		}
		return nil, statErr
	}
	out.Exists = true
	out.IsDir = info.IsDir()
	out.SizeBytes = info.Size()
	if out.IsDir {
		return out, nil
	}

	data, truncated, totalLines, err := readBoundedFile(abs, fullReadMaxBytes)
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

	info, statErr := os.Stat(abs)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			out.Exists = false
			return out, nil
		}
		return nil, statErr
	}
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

	f, err := os.Open(abs) //nolint:gosec // abs validated via repopath (CleanAbs/Resolve within repo)
	if err != nil {
		return nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()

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

// checkAllowedArtifactPath validates a session-artifact absolute path from
// canvas_chat_artifacts (the strict allowlist for out-of-repo provider
// files). It returns the canonical path to open. Missing files surface as
// os.IsNotExist so callers report Exists=false; directories, non-regular
// files, and symlinks escaping filepath.Dir(absPath) are rejected.
func checkAllowedArtifactPath(absPath string) (string, os.FileInfo, error) {
	trimmed := strings.TrimSpace(absPath)
	if trimmed == "" {
		return "", nil, fmt.Errorf("fabrik: artifact path is required")
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) {
		return "", nil, fmt.Errorf("fabrik: artifact path must be absolute")
	}
	info, lerr := os.Lstat(clean)
	if lerr != nil {
		return "", nil, lerr
	}
	if info.IsDir() {
		return "", nil, fmt.Errorf("fabrik: artifact path is a directory")
	}
	resolved, rerr := filepath.EvalSymlinks(clean)
	if rerr != nil {
		return "", nil, rerr
	}
	if info.Mode()&os.ModeSymlink != 0 && resolved != clean {
		parentResolved, perr := filepath.EvalSymlinks(filepath.Dir(clean))
		if perr != nil {
			return "", nil, perr
		}
		rel, relErr := filepath.Rel(parentResolved, resolved)
		if relErr != nil || rel == "." || rel == ".." ||
			strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", nil, fmt.Errorf("fabrik: artifact symlink escapes its directory")
		}
	}
	target, serr := os.Stat(resolved)
	if serr != nil {
		return "", nil, serr
	}
	if target.IsDir() || !target.Mode().IsRegular() {
		return "", nil, fmt.Errorf("fabrik: artifact path is not a regular file")
	}
	return resolved, target, nil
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

	canonical, info, err := checkAllowedArtifactPath(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			out.Exists = false
			return out, nil
		}
		return nil, err
	}
	out.Exists = true
	out.SizeBytes = info.Size()

	data, truncated, totalLines, err := readBoundedFile(canonical, fullReadMaxBytes)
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

	canonical, info, err := checkAllowedArtifactPath(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			out.Exists = false
			return out, nil
		}
		return nil, err
	}
	out.Exists = true
	out.SizeBytes = info.Size()
	if info.Size() > binaryReadMaxBytes {
		out.TooLarge = true
		return out, nil
	}

	f, err := os.Open(canonical) //nolint:gosec // canonical validated via checkAllowedArtifactPath
	if err != nil {
		return nil, err
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()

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
