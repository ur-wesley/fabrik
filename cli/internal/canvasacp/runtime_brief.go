package canvasacp

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Fenced static runtime brief markers. In-place workspaces get the brief
// injected between these markers and RemoveRuntimeBrief restores byte-exact state.
const (
	RuntimeBriefBegin = "<!-- BEGIN FABRIK-RUNTIME -->"
	RuntimeBriefEnd   = "<!-- END FABRIK-RUNTIME -->"
)

// WriteRuntimeBrief writes (or replaces) the fenced static brief section in path.
// Existing content outside the fence is preserved byte-exact.
func WriteRuntimeBrief(path, staticBrief string) error {
	clean := filepath.Clean(path)
	var existing string
	if raw, err := os.ReadFile(clean); err == nil {
		existing = string(raw)
	} else if !os.IsNotExist(err) {
		return err
	}
	section := RuntimeBriefBegin + "\n" + strings.TrimSpace(staticBrief) + "\n" + RuntimeBriefEnd + "\n"
	if existing == "" {
		return writeBriefFile(clean, section)
	}
	if strings.Contains(existing, RuntimeBriefBegin) && strings.Contains(existing, RuntimeBriefEnd) {
		start := strings.Index(existing, RuntimeBriefBegin)
		end := strings.Index(existing, RuntimeBriefEnd) + len(RuntimeBriefEnd)
		// Preserve one trailing newline convention.
		rest := existing[end:]
		rest = strings.TrimLeft(rest, "\r\n")
		if rest != "" {
			rest = "\n" + rest
		} else if !strings.HasSuffix(existing[:start], "\n") && start > 0 {
			section = "\n" + section
		}
		next := existing[:start] + section + strings.TrimLeft(rest, "\n")
		if rest != "" && !strings.HasSuffix(next, "\n") {
			next += "\n"
		}
		return writeBriefFile(clean, next)
	}
	next := strings.TrimRight(existing, "\r\n") + "\n\n" + section
	return writeBriefFile(clean, next)
}

// RemoveRuntimeBrief removes the fenced brief section, restoring surrounding content.
func RemoveRuntimeBrief(path string) error {
	clean := filepath.Clean(path)
	raw, err := os.ReadFile(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	existing := string(raw)
	if !strings.Contains(existing, RuntimeBriefBegin) || !strings.Contains(existing, RuntimeBriefEnd) {
		return nil
	}
	start := strings.Index(existing, RuntimeBriefBegin)
	end := strings.Index(existing, RuntimeBriefEnd) + len(RuntimeBriefEnd)
	before := existing[:start]
	after := existing[end:]
	// Collapse excessive blank lines left by removal, keep byte-exact otherwise.
	after = strings.TrimLeft(after, "\r\n")
	beforeTrimmed := strings.TrimRight(before, "\r\n")
	var next string
	if beforeTrimmed == "" && after == "" {
		next = ""
	} else if beforeTrimmed == "" {
		next = after
	} else if after == "" {
		next = beforeTrimmed + "\n"
	} else {
		next = beforeTrimmed + "\n\n" + after
	}
	if next == "" {
		if err := os.Remove(clean); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeBriefFile(clean, next)
}

// writeBriefFile writes a runtime brief, creating its parent directory on demand.
// clean is a path fabrik resolved from its own provider runtime layout.
func writeBriefFile(clean, content string) error {
	if err := os.MkdirAll(filepath.Dir(clean), 0o750); err != nil {
		return err
	}
	//nolint:gosec // G306,G703: brief path comes from fabrik's runtime layout, never from agent input.
	return os.WriteFile(clean, []byte(content), 0o600)
}

// BriefSHA256 returns the hex sha256 of a static brief payload.
func BriefSHA256(staticBrief string) string {
	sum := sha256.Sum256([]byte(staticBrief))
	return hex.EncodeToString(sum[:])
}

// SkillBundle is one enabled skill with its file payloads ("" key = SKILL.md body).
type SkillBundle struct {
	Files map[string]string
	Slug  string
	Body  string
}

// MaterializedContextReceipt summarizes provider-native skill materialization.
type MaterializedContextReceipt struct {
	Provider     string   `json:"provider"`
	BriefSHA256  string   `json:"brief_sha256"`
	WorkspaceDir string   `json:"workspace_dir"`
	Skills       []string `json:"skills"`
	Paths        []string `json:"paths"`
}

// providerSkillsDir maps a provider to its native skills path under workspace.
func providerSkillsDir(workspace string, provider Provider) string {
	switch provider {
	case ProviderClaude:
		return filepath.Join(workspace, ".claude", "skills")
	case ProviderOpenCode:
		return filepath.Join(workspace, ".opencode", "skills")
	case ProviderCursor:
		return filepath.Join(workspace, ".cursor", "skills")
	case ProviderAntigravity:
		return filepath.Join(workspace, ".agents", "skills")
	case ProviderACP:
		return filepath.Join(workspace, ".fabrik-runtime", "skills")
	default:
		return filepath.Join(workspace, ".fabrik-runtime", "skills")
	}
}

func slugPath(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "skill"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		return "skill"
	}
	return out
}

// MaterializeSkillBundles writes skill bundles into provider-native paths without
// overwriting existing repo skills (collision-free slug suffix). It returns a receipt.
func MaterializeSkillBundles(
	workspace string, provider Provider, brief string, bundles []SkillBundle,
) (MaterializedContextReceipt, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return MaterializedContextReceipt{}, fmt.Errorf("fabrik: workspace path is required")
	}
	if _, err := NormalizeProvider(string(provider)); err != nil {
		return MaterializedContextReceipt{}, err
	}
	root := providerSkillsDir(workspace, provider)
	if err := os.MkdirAll(root, 0o750); err != nil {
		return MaterializedContextReceipt{}, err
	}
	receipt := MaterializedContextReceipt{
		Provider:     string(provider),
		BriefSHA256:  BriefSHA256(brief),
		WorkspaceDir: workspace,
	}
	for _, b := range bundles {
		slug := slugPath(b.Slug)
		if slug == "" {
			continue
		}
		target := filepath.Join(root, slug)
		if _, err := os.Stat(target); err == nil {
			// Collision with an existing repo skill: pick a free suffix.
			found := ""
			for i := 2; i < 1000; i++ {
				cand := filepath.Join(root, fmt.Sprintf("%s-%d", slug, i))
				if _, serr := os.Stat(cand); os.IsNotExist(serr) {
					found = cand
					break
				}
			}
			if found == "" {
				return receipt, fmt.Errorf("fabrik: no free skill dir for %q", slug)
			}
			target = found
		}
		if err := os.MkdirAll(target, 0o750); err != nil {
			return receipt, err
		}
		body := strings.TrimSpace(b.Body)
		if body == "" {
			body = "# " + slug
		}
		if err := writeFileIfChanged(filepath.Join(target, "SKILL.md"), []byte(body+"\n"), 0o644); err != nil {
			return receipt, err
		}
		for rel, content := range b.Files {
			rel = strings.TrimSpace(filepath.ToSlash(rel))
			if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
				continue
			}
			p := filepath.Join(target, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				return receipt, err
			}
			if err := writeFileIfChanged(p, []byte(content), 0o644); err != nil {
				return receipt, err
			}
		}
		relDir, relErr := filepath.Rel(workspace, target)
		if relErr != nil {
			relDir = target
		}
		receipt.Skills = append(receipt.Skills, slug)
		receipt.Paths = append(receipt.Paths, filepath.ToSlash(relDir))
	}
	if receipt.Skills == nil {
		receipt.Skills = []string{}
	}
	if receipt.Paths == nil {
		receipt.Paths = []string{}
	}
	return receipt, nil
}
