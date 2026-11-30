package canvasacp

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Attachment describes a user-supplied media, file, or large-paste attachment.
type Attachment struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	MimeType    string `json:"mime_type"`
	Kind        string `json:"kind"` // image | file | pasted
	Path        string `json:"path,omitempty"`
	DataBase64  string `json:"data_base64,omitempty"`
	TextContent string `json:"text_content,omitempty"`
	Size        int64  `json:"size"`
}

// AttachmentProvider is an optional extension of ACPProvider for backends
// that accept media and file attachments alongside a prompt.
type AttachmentProvider interface {
	SendWithAttachments(
		ctx context.Context, handle SessionHandle, userMsg string, attachments []Attachment,
	) (<-chan PatchEvent, error)
}

func safeAttachmentName(name string, index int) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return fmt.Sprintf("attachment-%d.txt", index+1)
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r == '.' || r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	clean := strings.Trim(b.String(), "._")
	if clean == "" {
		return fmt.Sprintf("attachment-%d.txt", index+1)
	}
	return clean
}

// stageAttachments writes attachments under <baseDir>/attachments and returns
// staged copies with Path populated plus a prompt suffix for text/file refs.
func stageAttachments(baseDir string, attachments []Attachment) ([]Attachment, string, error) {
	if len(attachments) == 0 {
		return nil, "", nil
	}
	dir := filepath.Join(baseDir, "attachments")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, "", fmt.Errorf("fabrik: create attachment dir: %w", err)
	}
	stamp := time.Now().UTC().Format("20060102T150405.000000000")
	staged := make([]Attachment, 0, len(attachments))
	var refs []string
	for i, att := range attachments {
		safe := safeAttachmentName(att.Name, i)
		target := filepath.Join(dir, fmt.Sprintf("%s-%d-%s", stamp, i+1, safe))
		var data []byte
		if att.DataBase64 != "" {
			decoded, err := base64.StdEncoding.DecodeString(att.DataBase64)
			if err != nil {
				return nil, "", fmt.Errorf("fabrik: decode attachment %q: %w", att.Name, err)
			}
			data = decoded
		} else {
			data = []byte(att.TextContent)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return nil, "", fmt.Errorf("fabrik: write attachment %q: %w", att.Name, err)
		}
		cp := att
		cp.Path = target
		if cp.Size == 0 {
			cp.Size = int64(len(data))
		}
		staged = append(staged, cp)
		refs = append(refs, fmt.Sprintf("- %s (%s)", att.Name, target))
	}
	suffix := "Attached files (read from disk as needed):\n" + strings.Join(refs, "\n")
	return staged, suffix, nil
}

func openCodePromptParts(text string, staged []Attachment) []map[string]any {
	parts := []map[string]any{
		{"type": "text", "text": text},
	}
	for _, att := range staged {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(att.MimeType)), "image/") && att.DataBase64 != "" {
			parts = append(parts, map[string]any{
				"type":     "file",
				"mime":     att.MimeType,
				"filename": att.Name,
				"url":      fmt.Sprintf("data:%s;base64,%s", att.MimeType, att.DataBase64),
			})
		}
	}
	return parts
}
