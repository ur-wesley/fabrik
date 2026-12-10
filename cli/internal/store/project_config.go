package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// Project config file names live under <repoRoot>/.fabrik/. The TOML file is
// canonical; config.yaml is read as a non-destructive legacy fallback.
const (
	projectConfigTOMLName = "config.toml"
	projectConfigYAMLName = "config.yaml"
)

// SyncConfig controls which Fabrik data sets sync through git for a project.
//
// Quick Reach is intentionally absent: it is machine-local and must never be
// synced. Do not add a quickreach/quick_reach field to this struct.
type SyncConfig struct {
	Branch     string `toml:"branch,omitempty" yaml:"branch,omitempty" json:"branch,omitempty"`
	Issues     bool   `toml:"issues" yaml:"issues" json:"issues"`
	Memory     bool   `toml:"memory" yaml:"memory" json:"memory"`
	Canvas     bool   `toml:"canvas" yaml:"canvas" json:"canvas"`
	AutoImport bool   `toml:"auto_import" yaml:"auto_import" json:"auto_import"`
	AutoExport bool   `toml:"auto_export" yaml:"auto_export" json:"auto_export"`
}

// WikiConfig controls code-wiki generation for a project.
type WikiConfig struct {
	Site        *bool  `toml:"site,omitempty" yaml:"site,omitempty" json:"site,omitempty"`
	Dir         string `toml:"dir,omitempty" yaml:"dir,omitempty" json:"dir,omitempty"`
	Mode        string `toml:"mode,omitempty" yaml:"mode,omitempty" json:"mode,omitempty"`
	RootLLMsTxt bool   `toml:"root_llms_txt" yaml:"root_llms_txt" json:"root_llms_txt"`
}

// SessionConfig controls agent session behaviour for a project.
type SessionConfig struct {
	AutoLock   bool `toml:"auto_lock" yaml:"auto_lock" json:"auto_lock"`
	AutoCommit bool `toml:"auto_commit" yaml:"auto_commit" json:"auto_commit"`
}

// ProjectSettings is the human-editable [project] section.
type ProjectSettings struct {
	Models    map[string]string `toml:"models,omitempty" yaml:"models,omitempty" json:"models,omitempty"`
	Tools     map[string]any    `toml:"tools,omitempty" yaml:"tools,omitempty" json:"tools,omitempty"`
	Agent     string            `toml:"agent,omitempty" yaml:"agent,omitempty" json:"agent,omitempty"`
	Apps      []string          `toml:"apps,omitempty" yaml:"apps,omitempty" json:"apps,omitempty"`
	Skills    []string          `toml:"skills,omitempty" yaml:"skills,omitempty" json:"skills,omitempty"`
	Subagents []string          `toml:"subagents,omitempty" yaml:"subagents,omitempty" json:"subagents,omitempty"`
}

// ProjectConfig is the full .fabrik/config.toml document.
type LeadConfig struct {
	Type                 string `toml:"type,omitempty" yaml:"type,omitempty" json:"type,omitempty"`
	ID                   string `toml:"id,omitempty" yaml:"id,omitempty" json:"id,omitempty"`
	AutoTriageUnassigned bool   `toml:"auto_triage_unassigned" yaml:"auto_triage_unassigned" json:"auto_triage_unassigned"`
}

// ColumnHandoffRule routes a kanban column entry to an owner (Phase 4A).
type ColumnHandoffRule struct {
	Status       string `toml:"status" yaml:"status" json:"status"`
	HandlerType  string `toml:"handler_type" yaml:"handler_type" json:"handler_type"`
	HandlerID    string `toml:"handler_id,omitempty" yaml:"handler_id,omitempty" json:"handler_id,omitempty"`
	Prompt       string `toml:"prompt,omitempty" yaml:"prompt,omitempty" json:"prompt,omitempty"`
	OnDoneStatus string `toml:"on_done_status,omitempty" yaml:"on_done_status,omitempty" json:"on_done_status,omitempty"`
	//nolint:lll // three serialization tags for one field cannot fit in 120 columns.
	OnRejectStatus string `toml:"on_reject_status,omitempty" yaml:"on_reject_status,omitempty" json:"on_reject_status,omitempty"`
}

// ColumnWorkflowConfig holds ordered column handoff rules.
type ColumnWorkflowConfig struct {
	Handoffs []ColumnHandoffRule `toml:"handoffs,omitempty" yaml:"handoffs,omitempty" json:"handoffs,omitempty"`
}

type ProjectConfig struct {
	Project  ProjectSettings      `toml:"project" yaml:"project" json:"project"`
	Wiki     WikiConfig           `toml:"wiki" yaml:"wiki" json:"wiki"`
	Lead     LeadConfig           `toml:"lead" yaml:"lead" json:"lead"`
	Sync     SyncConfig           `toml:"sync" yaml:"sync" json:"sync"`
	Workflow ColumnWorkflowConfig `toml:"workflow" yaml:"workflow" json:"workflow"`
	Session  SessionConfig        `toml:"session" yaml:"session" json:"session"`
}

// DefaultProjectConfig returns the settings applied when a file omits a field.
func DefaultProjectConfig() ProjectConfig {
	site := true
	return ProjectConfig{
		Sync: SyncConfig{
			Issues:     true,
			Memory:     true,
			Canvas:     false,
			AutoImport: true,
			AutoExport: true,
		},
		Wiki: WikiConfig{
			Dir:         ".fabrik/wiki",
			Mode:        "auto",
			Site:        &site,
			RootLLMsTxt: false,
		},
		Session: SessionConfig{
			AutoLock:   true,
			AutoCommit: false,
		},
		Project: ProjectSettings{
			Apps:      []string{},
			Skills:    []string{},
			Subagents: []string{},
		},
	}
}

// ProjectConfigTOMLPath returns the canonical project config path.
func ProjectConfigTOMLPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", projectConfigTOMLName)
}

// ProjectConfigYAMLPath returns the legacy project config path.
func ProjectConfigYAMLPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".fabrik", projectConfigYAMLName)
}

// ProjectConfigExists reports whether either config file exists.
func ProjectConfigExists(repoRoot string) bool {
	for _, path := range []string{ProjectConfigTOMLPath(repoRoot), ProjectConfigYAMLPath(repoRoot)} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// LoadProjectConfig reads .fabrik/config.toml and overlays it on defaults plus
// any legacy .fabrik/config.yaml values. Missing sections fall back per field;
// the YAML file is never modified or removed.
func LoadProjectConfig(repoRoot string) (ProjectConfig, error) {
	cfg := DefaultProjectConfig()

	var yamlErr error
	yamlPath := ProjectConfigYAMLPath(repoRoot)
	if raw, err := os.ReadFile(filepath.Clean(yamlPath)); err == nil {
		candidate := cfg
		if uerr := yaml.Unmarshal(raw, &candidate); uerr != nil {
			yamlErr = fmt.Errorf("load %s: %w", yamlPath, uerr)
		} else {
			applyLegacyYAMLProject(raw, &candidate)
			cfg = candidate
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		yamlErr = fmt.Errorf("load %s: %w", yamlPath, err)
	}

	tomlPath := ProjectConfigTOMLPath(repoRoot)
	if raw, err := os.ReadFile(filepath.Clean(tomlPath)); err == nil {
		if derr := toml.Unmarshal(raw, &cfg); derr != nil {
			return cfg, fmt.Errorf("load %s: %w", tomlPath, derr)
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		// The canonical file may not exist yet. Surface a broken YAML fallback
		// only when there is nothing better to read.
		if yamlErr != nil {
			return cfg, yamlErr
		}
	} else {
		return cfg, fmt.Errorf("load %s: %w", tomlPath, err)
	}

	normalizeProjectConfig(&cfg)
	return cfg, nil
}

// applyLegacyYAMLProject maps the flat agent/apps/skills/subagents/models/tools
// keys used by pre-TOML config.yaml files into the [project] section.
func applyLegacyYAMLProject(raw []byte, cfg *ProjectConfig) {
	var legacy ProjectSettings
	if err := yaml.Unmarshal(raw, &legacy); err != nil {
		return
	}
	if cfg.Project.Agent == "" {
		cfg.Project.Agent = legacy.Agent
	}
	if len(cfg.Project.Apps) == 0 {
		cfg.Project.Apps = legacy.Apps
	}
	if len(cfg.Project.Skills) == 0 {
		cfg.Project.Skills = legacy.Skills
	}
	if len(cfg.Project.Subagents) == 0 {
		cfg.Project.Subagents = legacy.Subagents
	}
	if len(cfg.Project.Models) == 0 {
		cfg.Project.Models = legacy.Models
	}
	if len(cfg.Project.Tools) == 0 {
		cfg.Project.Tools = legacy.Tools
	}
}

// normalizeProjectConfig fills defaults that can be omitted in either file.
func normalizeProjectConfig(cfg *ProjectConfig) {
	if strings.TrimSpace(cfg.Wiki.Dir) == "" {
		cfg.Wiki.Dir = ".fabrik/wiki"
	}
	if strings.TrimSpace(cfg.Wiki.Mode) == "" {
		cfg.Wiki.Mode = "auto"
	}
	if cfg.Wiki.Site == nil {
		site := true
		cfg.Wiki.Site = &site
	}
	if cfg.Project.Apps == nil {
		cfg.Project.Apps = []string{}
	}
	if cfg.Project.Skills == nil {
		cfg.Project.Skills = []string{}
	}
	if cfg.Project.Subagents == nil {
		cfg.Project.Subagents = []string{}
	}
	cfg.Sync.Branch = strings.TrimSpace(cfg.Sync.Branch)
	cfg.Lead.Type = strings.ToLower(strings.TrimSpace(cfg.Lead.Type))
	cfg.Lead.ID = strings.TrimSpace(cfg.Lead.ID)
}

// EncodeProjectConfig writes cfg as canonical TOML to w.
func EncodeProjectConfig(w io.Writer, cfg ProjectConfig) error {
	enc := toml.NewEncoder(w)
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("encode project config: %w", err)
	}
	return nil
}

// ValidateProjectConfig rejects values that would make the config unsafe.
func ValidateProjectConfig(cfg ProjectConfig) error {
	if branch := strings.TrimSpace(cfg.Sync.Branch); branch != "" && !validProjectGitRef(branch) {
		return fmt.Errorf("sync.branch %q is not a safe git ref name", branch)
	}
	if mode := strings.ToLower(strings.TrimSpace(cfg.Wiki.Mode)); mode != "" {
		switch mode {
		case "auto", "deterministic", "ai":
		default:
			return fmt.Errorf("wiki.mode %q must be auto, deterministic, or ai", cfg.Wiki.Mode)
		}
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Lead.Type)) {
	case "", "agent", "squad":
	default:
		return fmt.Errorf("lead.type %q must be agent or squad", cfg.Lead.Type)
	}
	for i, h := range cfg.Workflow.Handoffs {
		st := strings.ToLower(strings.TrimSpace(h.Status))
		if st == "" {
			return fmt.Errorf("workflow.handoffs[%d].status is required", i)
		}
		if !isWorkflowHandoffStatus(st) {
			return fmt.Errorf("workflow.handoffs[%d].status %q must be backlog, open, "+
				"active, in_review, needs_testing, blocked, done, or cancelled", i, h.Status)
		}
		switch strings.ToLower(strings.TrimSpace(h.HandlerType)) {
		case "none", "agent", "squad", "project_lead", "human":
		default:
			return fmt.Errorf("workflow.handoffs[%d].handler_type %q must be none, agent, "+
				"squad, project_lead, or human", i, h.HandlerType)
		}
		ht := strings.ToLower(strings.TrimSpace(h.HandlerType))
		if (ht == "agent" || ht == "squad") && strings.TrimSpace(h.HandlerID) == "" {
			return fmt.Errorf("workflow.handoffs[%d].handler_id is required for %s", i, ht)
		}
	}
	return nil
}

// isWorkflowHandoffStatus reports whether status is a known kanban column.
func isWorkflowHandoffStatus(st string) bool {
	switch st {
	case "backlog", "open", "active", "in_review", "needs_testing", "blocked", "done", "cancelled":
		return true
	}
	return false
}

// validProjectGitRef reports whether name is a safe branch/ref for sync.
func validProjectGitRef(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, ".") {
		return false
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, " \t\n\r~^:?*[]\\") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// SaveProjectConfig validates cfg and atomically writes .fabrik/config.toml.
func SaveProjectConfig(repoRoot string, cfg ProjectConfig) error {
	cfg.Sync.Branch = strings.TrimSpace(cfg.Sync.Branch)
	if err := ValidateProjectConfig(cfg); err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := EncodeProjectConfig(&buf, cfg); err != nil {
		return err
	}

	path := ProjectConfigTOMLPath(repoRoot)
	if err := writeFileAtomic(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("save %s: %w", path, err)
	}
	return nil
}

// writeFileAtomic writes data to path through a same-directory temp file and
// rename so readers never observe a partially written file.
func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup
		}
	}()

	if _, werr := tmp.Write(data); werr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve the write error
		return werr
	}
	if cerr := tmp.Chmod(perm); cerr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve the chmod error
		return cerr
	}
	if serr := tmp.Sync(); serr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve the sync error
		return serr
	}
	if cerr := tmp.Close(); cerr != nil {
		return cerr
	}
	if rerr := os.Rename(tmpName, path); rerr != nil {
		return rerr
	}
	removeTmp = false
	return nil
}
