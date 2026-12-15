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
	previewMaxBytes         = 32 * 1024
	previewThumbMaxBytes    = 1024 * 1024
	previewWindowLines      = 18
	previewFocusWindowLines = 40
)

// FilePreview is a bounded snippet preview for hover cards.
type FilePreview struct {
	PreviewKind   string `json:"preview_kind"`
	AbsPath       string `json:"abs_path"`
	PreviewBase64 string `json:"preview_base64,omitempty"`
	Snippet       string `json:"snippet"`
	Path          string `json:"path"`
	Language      string `json:"language"`
	MimeType      string `json:"mime_type"`
	EndLine       int    `json:"end_line"`
	StartLine     int    `json:"start_line"`
	SizeBytes     int64  `json:"size_bytes"`
	TotalLines    int    `json:"total_lines"`
	IsDir         bool   `json:"is_dir"`
	Exists        bool   `json:"exists"`
	Binary        bool   `json:"binary"`
	Truncated     bool   `json:"truncated"`
}

// ExistingRepoFiles returns file refs that resolve to existing paths under repoPath.
func ExistingRepoFiles(repoPath string, fileRefs []string) []string {
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		return []string{}
	}
	// One resolver and one root per call: the repo's absolute path and symlink
	// target are evaluated once and every ref opens through the same root.
	resolver, err := repopath.NewResolver(repoPath)
	if err != nil {
		return []string{}
	}
	absRepo := repopath.CleanAbs(repoPath)
	if absRepo == "" {
		return []string{}
	}
	root, err := os.OpenRoot(absRepo)
	if err != nil {
		return []string{}
	}
	defer func() { _ = root.Close() }()
	seen := make(map[string]struct{})
	out := make([]string, 0, len(fileRefs))
	for _, ref := range fileRefs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		filePart, _, _ := repopath.SplitFileRef(ref)
		_, rel, err := resolver.ResolveWithRel(filePart)
		if err != nil {
			continue
		}
		f, _, err := openRootedRepoFile(root, absRepo, rel)
		if err != nil {
			continue
		}
		_ = f.Close()
		out = append(out, ref)
	}
	return out
}

// PreviewRepoFile reads a bounded snippet around focusLine from a repo file.
func PreviewRepoFile(repoPath, fileRef string, focusLine int) (*FilePreview, error) {
	filePart, lineFromRef, _ := repopath.SplitFileRef(fileRef)
	if focusLine <= 0 && lineFromRef > 0 {
		focusLine = lineFromRef
	}
	abs, rel, err := repopath.ResolveWithRel(repoPath, filePart)
	if err != nil {
		return nil, err
	}

	kind, mimeType, _ := classifyRepoFile(rel, nil)
	preview := &FilePreview{
		Path:        rel,
		AbsPath:     abs,
		Language:    languageFromExt(rel),
		MimeType:    mimeType,
		PreviewKind: string(kind),
	}
	f, info, openErr := openRepoRootFile(repoPath, rel)
	if openErr != nil {
		if errors.Is(openErr, fs.ErrNotExist) {
			preview.Exists = false
			preview.Snippet = "File not found"
			return preview, nil
		}
		return nil, openErr
	}
	defer func() {
		//nolint:errcheck // best-effort: close failure after a completed read has no caller to report to.
		_ = f.Close()
	}()
	preview.Exists = true
	preview.IsDir = info.IsDir()
	preview.SizeBytes = info.Size()
	if preview.IsDir {
		preview.Snippet = "Directory"
		return preview, nil
	}

	data, truncated, totalLines, err := readBoundedFile(f, previewMaxBytes)
	if err != nil {
		return nil, err
	}
	preview.Truncated = truncated
	kind, mimeType, isBin := classifyRepoFile(rel, data)
	preview.PreviewKind = string(kind)
	preview.MimeType = mimeType
	if isBin {
		previewBinarySnippet(preview, kind, info.Size(), f)
		return preview, nil
	}

	previewTextSnippet(preview, data, truncated, totalLines, focusLine)
	return preview, nil
}

// previewBinarySnippet fills Snippet/PreviewBase64 for binary content.
func previewBinarySnippet(preview *FilePreview, kind FileKind, size int64, f *os.File) {
	preview.Binary = true
	switch kind {
	case FileKindImage:
		preview.Snippet = "Image file"
		if thumb := loadThumbnail(f, size); thumb != nil {
			preview.PreviewBase64 = base64.StdEncoding.EncodeToString(thumb)
		}
	case FileKindPDF:
		preview.Snippet = "PDF document"
	case FileKindCode, FileKindMarkdown, FileKindSVG, FileKindCSV, FileKindTSV,
		FileKindJSON, FileKindJSONL, FileKindBinary:
		preview.Snippet = "Binary file"
	}
}

// loadThumbnail reads f from the start when it fits the thumbnail budget.
func loadThumbnail(f *os.File, size int64) []byte {
	if size > previewThumbMaxBytes {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	thumbData, rerr := io.ReadAll(io.LimitReader(f, previewThumbMaxBytes+1))
	if rerr != nil || int64(len(thumbData)) > previewThumbMaxBytes {
		return nil
	}
	return thumbData
}

// previewTextSnippet fills Snippet and line window for text content.
func previewTextSnippet(preview *FilePreview, data []byte, truncated bool, totalLines, focusLine int) {
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	buffered := len(lines)
	if truncated {
		preview.TotalLines = totalLines
	} else {
		preview.TotalLines = buffered
	}
	if preview.TotalLines == 0 {
		preview.Snippet = ""
		preview.StartLine = 1
		preview.EndLine = 1
		return
	}

	start, end := computePreviewWindow(preview.TotalLines, buffered, focusLine)
	preview.StartLine = start
	preview.EndLine = end
	var buf bytes.Buffer
	for i := start; i <= end; i++ {
		fmt.Fprintf(&buf, "%4d | %s\n", i, lines[i-1])
	}
	preview.Snippet = strings.TrimRight(buf.String(), "\n")
}

func readBoundedFile(f io.Reader, maxBytes int) (head []byte, truncated bool, totalLines int, err error) {
	headBuf := make([]byte, maxBytes+1)
	n, rerr := io.ReadFull(f, headBuf)
	if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
		return nil, false, 0, rerr
	}
	if n <= maxBytes {
		return headBuf[:n], false, 0, nil
	}

	head = headBuf[:maxBytes]
	lines := bytes.Count(head, []byte{'\n'})
	lastByte := headBuf[n-1]
	if headBuf[maxBytes] == '\n' {
		lines++
	}
	chunk := make([]byte, 32*1024)
	for {
		m, cerr := f.Read(chunk)
		if m > 0 && m <= len(chunk) {
			lines += bytes.Count(chunk[:m], []byte{'\n'})
			lastByte = chunk[m-1] //nolint:gosec // m bounds-checked above (0 < m <= len)
		}
		if cerr == io.EOF {
			break
		}
		if cerr != nil {
			return nil, false, 0, cerr
		}
	}
	if lastByte != '\n' {
		lines++
	}
	return head, true, lines, nil
}

func computePreviewWindow(totalLines, buffered, focusLine int) (start, end int) {
	start = 1
	end = totalLines
	window := previewWindowLines
	if focusLine > 0 {
		start, end = focusWindow(totalLines, focusLine)
	} else if totalLines > window {
		end = window
	}
	if end > buffered {
		end = buffered
	}
	if start > end {
		start = end - window + 1
		if start < 1 {
			start = 1
		}
	}
	return start, end
}

// focusWindow centers a previewFocusWindowLines window on focusLine, clamped to [1, totalLines].
func focusWindow(totalLines, focusLine int) (start, end int) {
	window := previewFocusWindowLines
	start = focusLine - window/2
	if start < 1 {
		start = 1
	}
	end = start + window - 1
	if end > totalLines {
		end = totalLines
		start = end - window + 1
		if start < 1 {
			start = 1
		}
	}
	return start, end
}

func languageFromExt(rel string) string {
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".go":
		return "Go"
	case ".ts", ".tsx":
		return "TypeScript"
	case ".js", ".jsx":
		return "JavaScript"
	case ".py":
		return "Python"
	case ".rs":
		return "Rust"
	case ".md":
		return "Markdown"
	case ".css":
		return "CSS"
	case ".html", ".htm":
		return "HTML"
	case ".json":
		return "JSON"
	case ".jsonl", ".ndjson":
		return "JSONL"
	case ".csv":
		return "CSV"
	case ".tsv":
		return "TSV"
	case ".svg":
		return "SVG"
	case ".pdf":
		return "PDF"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".avif", ".bmp":
		return "Image"
	case ".yaml", ".yml":
		return "YAML"
	case ".sql":
		return "SQL"
	default:
		if ext != "" {
			return strings.TrimPrefix(ext, ".")
		}
		return "text"
	}
}

func looksBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	check := len(data)
	if check > 8000 {
		check = 8000
	}
	return bytes.IndexByte(data[:check], 0) >= 0
}
