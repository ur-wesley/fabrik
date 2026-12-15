package initer

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/hostplugin"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func filterShimApps(selected []string) []string {
	native := hostplugin.NativeHosts(selected)
	nativeKey := map[string]string{
		apps.Cursor:      "cursor",
		apps.Pi:          "pi",
		apps.OpenCode:    "opencode",
		apps.Antigravity: "antigravity",
		apps.Gemini:      "antigravity",
	}
	var out []string
	for _, a := range selected {
		if k, ok := nativeKey[a]; ok && native[k] {
			continue
		}
		out = append(out, a)
	}
	return out
}

func resolveApps(cfg Config, d Deps, abs string) ([]string, error) {
	if len(cfg.Apps) > 0 {
		return apps.Normalize(cfg.Apps)
	}
	projectCfg, err := store.LoadProjectConfig(abs)
	if err != nil {
		return nil, err
	}
	if len(projectCfg.Project.Apps) > 0 {
		return apps.Normalize(projectCfg.Project.Apps)
	}
	selected, err := d.SelectApps(apps.All, cfg.Yes)
	if err != nil {
		return nil, err
	}
	return apps.Normalize(selected)
}

func readConfigApps(path string) []string {
	//nolint:gosec // G304: path is a repo-root-joined config path from in-package callers.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	inApps := false
	for _, l := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "apps:") {
			inApps = true
			continue
		}
		if inApps {
			if strings.HasPrefix(trimmed, "- ") {
				if app := strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")); app != "" {
					out = append(out, app)
				}
			} else if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				break
			}
		}
	}
	return out
}

func writeConfigYaml(out io.Writer, dry bool, abs string, selectedApps []string) error {
	hadTOML := exists(store.ProjectConfigTOMLPath(abs))
	if err := writeCanonicalProjectConfig(out, dry, abs, selectedApps); err != nil {
		return err
	}
	if hadTOML {
		// A TOML-only repo must not gain a legacy config.yaml mirror; an
		// existing legacy file is still repaired when its apps list is empty.
		return writeLegacyConfigYaml(out, dry, abs, selectedApps, false)
	}
	return writeLegacyConfigYaml(out, dry, abs, selectedApps, true)
}

func writeLegacyConfigYaml(out io.Writer, dry bool, abs string, selectedApps []string, create bool) error {
	dst := filepath.Join(abs, ".fabrik", "config.yaml")
	if exists(dst) {
		if len(selectedApps) > 0 && len(readConfigApps(dst)) == 0 {
			//nolint:gosec // G304: dst is <abs>/.fabrik/config.yaml, a fixed filename.
			existingBody, err := os.ReadFile(dst)
			if err == nil {
				return write(out, dry, dst, renderConfigYaml(string(existingBody), selectedApps))
			}
		}
		return nil
	}
	if !create {
		return nil
	}
	baseTmpl, err := tmpl.Read("fabrik/config.yaml")
	if err != nil {
		return fmt.Errorf("template fabrik/config.yaml: %w", err)
	}
	return write(out, dry, dst, renderConfigYaml(baseTmpl, selectedApps))
}

func writeCanonicalProjectConfig(out io.Writer, dry bool, abs string, selectedApps []string) error {
	tomlPath := store.ProjectConfigTOMLPath(abs)
	var cfg store.ProjectConfig
	if store.ProjectConfigExists(abs) {
		loaded, err := store.LoadProjectConfig(abs)
		if err != nil {
			return err
		}
		cfg = loaded
		if len(cfg.Project.Apps) == 0 && len(selectedApps) > 0 {
			cfg.Project.Apps = selectedApps
		} else if exists(tomlPath) {
			return nil
		}
	} else {
		loaded, err := templateProjectConfig(selectedApps)
		if err != nil {
			return err
		}
		cfg = loaded
		if len(selectedApps) > 0 {
			cfg.Project.Apps = selectedApps
		}
	}
	if dry {
		outf(out, "dry-run: write %s\n", tomlPath)
		return nil
	}
	return store.SaveProjectConfig(abs, cfg)
}

// templateProjectConfig parses the embedded config.yaml template into the
// canonical ProjectConfig shape so init can persist it as config.toml.
func templateProjectConfig(selectedApps []string) (store.ProjectConfig, error) {
	baseTmpl, err := tmpl.Read("fabrik/config.yaml")
	if err != nil {
		return store.ProjectConfig{}, fmt.Errorf("template fabrik/config.yaml: %w", err)
	}
	dir, err := os.MkdirTemp("", "fabrik-config-template-*")
	if err != nil {
		return store.ProjectConfig{}, err
	}
	defer func() {
		_ = os.RemoveAll(dir) //nolint:errcheck // best-effort temp cleanup
	}()
	path := filepath.Join(dir, ".fabrik", "config.yaml")
	if merr := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); merr != nil {
		return store.ProjectConfig{}, merr
	}
	if werr := os.WriteFile(path, []byte(renderConfigYaml(baseTmpl, selectedApps)), fileutil.ConfigPerm); werr != nil {
		return store.ProjectConfig{}, werr
	}
	return store.LoadProjectConfig(dir)
}

func renderConfigYaml(baseTmpl string, selectedApps []string) string {
	appLines := make([]string, 0, len(selectedApps))
	for _, a := range selectedApps {
		appLines = append(appLines, fmt.Sprintf("  - %s", a))
	}
	appsBlock := "apps:\n" + strings.Join(appLines, "\n")
	if !strings.Contains(baseTmpl, "apps:") {
		return appsBlock + "\n\n" + baseTmpl
	}
	var newLines []string
	inApps := false
	replaced := false
	for _, l := range strings.Split(baseTmpl, "\n") {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "apps:") {
			inApps = true
			if !replaced {
				newLines = append(newLines, appsBlock)
				replaced = true
			}
			continue
		}
		if inApps {
			if strings.HasPrefix(trimmed, "- ") {
				continue
			}
			inApps = false
		}
		newLines = append(newLines, l)
	}
	return strings.Join(newLines, "\n")
}

func frontmatterSkillShim(s string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: Fabrik skill %s\n---\n\n"+
		"# Fabrik skill %s\n\nRun: fabrik show skill %s\n",
		s, s, s, s)
}

func skillShim(s string) string {
	return "# Fabrik skill " + s + "\n\nRun: fabrik show skill " + s + "\n"
}

func rootAgentsPointer() string {
	return "# Agent instructions\n\n## Fabrik workflow\n\nRun `fabrik show workflow` for the full workflow.\n"
}

func agentsPointerAppend() string {
	return "\n## Fabrik workflow\n\nRun `fabrik show workflow` for the full workflow.\n"
}

func initThin(out io.Writer, dry bool, abs string, subagents []string, selectedApps []string, shimApps []string) error {
	for _, dir := range []string{
		filepath.Join(abs, ".fabrik", "docs"),
		filepath.Join(abs, ".fabrik", "specs"),
	} {
		if err := mkdir(out, dry, dir); err != nil {
			return err
		}
	}
	if err := writeConfigYaml(out, dry, abs, selectedApps); err != nil {
		return err
	}
	if apps.Contains(selectedApps, apps.OpenCode) {
		if err := copyMissing(out, dry, "opencode.json", filepath.Join(abs, "opencode.json")); err != nil {
			return err
		}
	}
	for _, s := range tmpl.SkillNames() {
		shim, agShim := skillShim(s), frontmatterSkillShim(s)
		targets := []struct {
			app, dst, content string
		}{
			{apps.Cursor, filepath.Join(abs, ".cursor", "rules", s+".mdc"), shim},
			{apps.OpenCode, filepath.Join(abs, ".opencode", "skills", s+".md"), shim},
			{apps.Pi, filepath.Join(abs, ".pi", "skills", s+".md"), shim},
			{apps.Antigravity, filepath.Join(abs, ".agents", "skills", s, "SKILL.md"), agShim},
			{apps.Gemini, filepath.Join(abs, ".gemini", "skills", s, "SKILL.md"), agShim},
			{apps.DeepSeek, filepath.Join(abs, ".dsh", "skills", s, "SKILL.md"), agShim},
		}
		for _, t := range targets {
			if apps.Contains(shimApps, t.app) {
				if err := writeMissing(out, dry, t.dst, t.content); err != nil {
					return err
				}
			}
		}
	}
	return writeHostSubagents(out, dry, abs, subagents, shimApps, false)
}

func initFull(out io.Writer, dry bool, abs string, subagents []string, selectedApps []string, shimApps []string) error {
	for _, dir := range []string{"docs", "specs", "styleguide", "agents"} {
		if err := mkdir(out, dry, filepath.Join(abs, ".fabrik", dir)); err != nil {
			return err
		}
	}
	for _, f := range []string{"PROMPT_plan.md", "PROMPT_build.md", "AGENTS.md"} {
		if err := copyMissing(out, dry, "hub/"+f, filepath.Join(abs, ".fabrik", f)); err != nil {
			return err
		}
	}
	for _, f := range []string{"README.md", "CONTEXT.md", "skills.md"} {
		if err := copyMissing(out, dry, "fabrik/"+f, filepath.Join(abs, ".fabrik", f)); err != nil {
			return err
		}
	}
	if err := writeConfigYaml(out, dry, abs, selectedApps); err != nil {
		return err
	}
	if err := copyMissing(out, dry, "fabrik/gitignore", filepath.Join(abs, ".fabrik", ".gitignore")); err != nil {
		return err
	}
	if err := copyMissing(out, dry, "hub/STYLEGUIDE.md",
		filepath.Join(abs, ".fabrik", "styleguide", "STYLEGUIDE.md")); err != nil {
		return err
	}
	if apps.Contains(selectedApps, apps.OpenCode) {
		if err := copyMissing(out, dry, "opencode.json", filepath.Join(abs, "opencode.json")); err != nil {
			return err
		}
	}
	for _, a := range subagents {
		if _, err := tmpl.Read("agents/" + a + ".md"); err == nil {
			if err := copyMissing(out, dry, "agents/"+a+".md", filepath.Join(abs, ".fabrik", "agents", a+".md")); err != nil {
				return err
			}
		}
	}
	if err := writeFullHostSkills(out, dry, abs, shimApps); err != nil {
		return err
	}
	return writeHostSubagents(out, dry, abs, subagents, shimApps, true)
}

func writeFullHostSkills(out io.Writer, dry bool, abs string, selectedApps []string) error {
	skillDirs := []struct{ app, dir string }{
		{apps.Cursor, filepath.Join(abs, ".cursor", "rules")},
		{apps.OpenCode, filepath.Join(abs, ".opencode", "skills")},
		{apps.Pi, filepath.Join(abs, ".pi", "skills")},
		{apps.Antigravity, filepath.Join(abs, ".agents", "skills")},
		{apps.Gemini, filepath.Join(abs, ".gemini", "skills")},
	}
	for _, sd := range skillDirs {
		if apps.Contains(selectedApps, sd.app) {
			if err := mkdir(out, dry, sd.dir); err != nil {
				return err
			}
		}
	}
	for _, s := range tmpl.SkillNames() {
		body, err := tmpl.Read("skills/" + s + ".md")
		if err != nil {
			continue
		}
		if apps.Contains(selectedApps, apps.Cursor) {
			mdc := filepath.Join(abs, ".cursor", "rules", s+".mdc")
			if !exists(mdc) {
				wrapped := fmt.Sprintf("---\ndescription: Fabrik skill %s\nalwaysApply: false\n---\n\n%s", s, body)
				if err := write(out, dry, mdc, wrapped); err != nil {
					return err
				}
			}
		}
		agWrapped := fmt.Sprintf("---\nname: %s\ndescription: Fabrik skill %s\n---\n\n%s", s, s, body)
		targets := []struct{ app, dst, content string }{
			{apps.OpenCode, filepath.Join(abs, ".opencode", "skills", s+".md"), body},
			{apps.Pi, filepath.Join(abs, ".pi", "skills", s+".md"), body},
			{apps.Antigravity, filepath.Join(abs, ".agents", "skills", s, "SKILL.md"), agWrapped},
			{apps.Gemini, filepath.Join(abs, ".gemini", "skills", s, "SKILL.md"), agWrapped},
			{apps.DeepSeek, filepath.Join(abs, ".dsh", "skills", s, "SKILL.md"), body},
		}
		for _, t := range targets {
			if apps.Contains(selectedApps, t.app) {
				if err := writeMissing(out, dry, t.dst, t.content); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func writeHostSubagents(
	out io.Writer, dry bool, abs string, subagents []string, selectedApps []string, ensureDirs bool,
) error {
	if ensureDirs {
		dirs := []struct{ app, dir string }{
			{apps.Pi, filepath.Join(abs, ".pi", "agent", "agents")},
			{apps.Cursor, filepath.Join(abs, ".cursor", "agents")},
			{apps.Antigravity, filepath.Join(abs, ".agents", "agents")},
			{apps.Gemini, filepath.Join(abs, ".gemini", "agents")},
		}
		for _, dd := range dirs {
			if apps.Contains(selectedApps, dd.app) {
				if err := mkdir(out, dry, dd.dir); err != nil {
					return err
				}
			}
		}
	}
	roster, err := agentdef.Roster(subagents)
	if err != nil {
		return err
	}
	for _, d := range roster {
		targets := []struct{ app, dst, body string }{
			{apps.Pi, filepath.Join(abs, ".pi", "agent", "agents", d.Name+".md"), d.Pi()},
			{apps.Cursor, filepath.Join(abs, ".cursor", "agents", d.Name+".md"), d.Cursor()},
			{apps.Antigravity, filepath.Join(abs, ".agents", "agents", d.Name+".md"), d.Antigravity()},
			{apps.Gemini, filepath.Join(abs, ".gemini", "agents", d.Name+".md"), d.Antigravity()},
		}
		for _, t := range targets {
			if apps.Contains(selectedApps, t.app) {
				if err := writeManaged(out, dry, t.dst, t.body); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
