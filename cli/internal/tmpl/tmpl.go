// Package tmpl exposes embedded setup/init file templates.
//
// Sources are embedded copies of install/templates/* (hub docs, agents,
// fabrik hub files, opencode.json), workflow-note.md, and skills/*.md.
// No runners: run/loop live in cli/internal/flow as `fabrik run|loop`.
// Sync tests guard against drift; re-copy on change.
package tmpl

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

//go:embed workflow-note.md opencode.json fabrik/* agents/*.md hub/*.md skills/*.md
var files embed.FS

// Read returns the embedded file at path (e.g. "fabrik/config.yaml").
func Read(path string) (string, error) {
	b, err := files.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read template %s: %w", path, err)
	}
	return string(b), nil
}

// MustRead panics on missing template (programmer error).
func MustRead(path string) string {
	s, err := Read(path)
	if err != nil {
		panic(err) //nolint:forbidigo // MustRead panics by design on missing embedded template.
	}
	return s
}

// List returns embedded paths under dir.
func List(dir string) []string {
	var out []string
	if err := fs.WalkDir(files, dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return nil
	}); err != nil {
		// Embedded FS is compile-time; return partial list on unexpected error.
		return out
	}
	return out
}

// SkillNames returns embedded skill stems (skills/*.md without extension).
func SkillNames() []string {
	var out []string
	for _, p := range List("skills") {
		if stem := strings.TrimSuffix(path.Base(p), ".md"); stem != "" {
			out = append(out, stem)
		}
	}
	return out
}

// WorkflowNote is the personal workflow note for Cursor/OpenCode/Pi.
func WorkflowNote() string { return MustRead("workflow-note.md") }
