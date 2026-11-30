package desktop

import (
	"bytes"
	"encoding/base64"
	"io"
	"os"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

const (
	fullReadMaxBytes   = 2 * 1024 * 1024
	binaryReadMaxBytes = 25 * 1024 * 1024
)

// RepoFileContent carries full (bounded) read-only file contents for the in-app viewer.
type RepoFileContent struct {
	Path        string `json:"path"`
	AbsPath     string `json:"abs_path"`
	Exists      bool   `json:"exists"`
	IsDir       bool   `json:"is_dir"`
	SizeBytes   int64  `json:"size_bytes"`
	Language    string `json:"language"`
	MimeType    string `json:"mime_type"`
	PreviewKind string `json:"preview_kind"`
	FocusLine   int    `json:"focus_line"`
	FocusCol    int    `json:"focus_col"`
	LineCount   int    `json:"line_count"`
	Content     string `json:"content"`
	Binary      bool   `json:"binary"`
	Truncated   bool   `json:"truncated"`
}

// RepoBinaryContent carries bounded base64-encoded binary contents (images, PDFs) for in-app preview.
type RepoBinaryContent struct {
	Path        string `json:"path"`
	AbsPath     string `json:"abs_path"`
	Exists      bool   `json:"exists"`
	IsDir       bool   `json:"is_dir"`
	SizeBytes   int64  `json:"size_bytes"`
	MimeType    string `json:"mime_type"`
	PreviewKind string `json:"preview_kind"`
	DataBase64  string `json:"data_base64"`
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

// ReadRepoBinaryFile reads a bounded binary repo file (up to 25 MiB) encoded as base64.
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

	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()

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
