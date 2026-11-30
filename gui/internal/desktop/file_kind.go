package desktop

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
)

// FileKind identifies how a repository file should be previewed in the UI.
type FileKind string

const (
	FileKindCode     FileKind = "code"
	FileKindMarkdown FileKind = "markdown"
	FileKindSVG      FileKind = "svg"
	FileKindCSV      FileKind = "csv"
	FileKindTSV      FileKind = "tsv"
	FileKindJSON     FileKind = "json"
	FileKindJSONL    FileKind = "jsonl"
	FileKindImage    FileKind = "image"
	FileKindPDF      FileKind = "pdf"
	FileKindBinary   FileKind = "binary"
)

//nolint:gochecknoglobals // process-wide extension table; immutable after init, safe for concurrent reads.
var imageExtMimes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".ico":  "image/x-icon",
	".avif": "image/avif",
	".bmp":  "image/bmp",
}

func classifyRepoFile(rel string, head []byte) (FileKind, string, bool) {
	ext := strings.ToLower(filepath.Ext(rel))
	if mime, ok := imageExtMimes[ext]; ok {
		return FileKindImage, mime, true
	}
	if ext == ".pdf" || bytes.HasPrefix(head, []byte("%PDF-")) {
		return FileKindPDF, "application/pdf", true
	}

	if len(head) > 0 {
		sniff := http.DetectContentType(head)
		if strings.HasPrefix(sniff, "image/") && ext != ".svg" {
			return FileKindImage, sniff, true
		}
		if sniff == "application/pdf" {
			return FileKindPDF, sniff, true
		}
	}

	if looksBinary(head) {
		return FileKindBinary, "application/octet-stream", true
	}

	switch ext {
	case ".md", ".mdx", ".markdown":
		return FileKindMarkdown, "text/markdown", false
	case ".svg":
		return FileKindSVG, "image/svg+xml", false
	case ".csv":
		return FileKindCSV, "text/csv", false
	case ".tsv":
		return FileKindTSV, "text/tab-separated-values", false
	case ".json", ".jsonc":
		return FileKindJSON, "application/json", false
	case ".jsonl", ".ndjson":
		return FileKindJSONL, "application/x-ndjson", false
	default:
		return FileKindCode, "text/plain", false
	}
}
