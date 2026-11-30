package hostplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func buildOpenCode(staging, _ string, w writeSink) error {
	if err := w.removeDir(filepath.Join(staging, "agents")); err != nil {
		return err
	}
	if err := w.write(filepath.Join(staging, "package.json"), openCodePackageJSON()); err != nil {
		return err
	}
	if err := materializeSkills(staging, w); err != nil {
		return err
	}
	manifest, err := openCodeSkillManifest(staging)
	if err != nil {
		return err
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := w.write(filepath.Join(staging, "manifest.json"), string(manifestBytes)+"\n"); err != nil {
		return err
	}
	return w.write(filepath.Join(staging, "index.ts"), openCodePluginTS())
}

func publishOpenCode(home, staging string) []string {
	_ = home
	return []string{staging}
}

func afterPublishOpenCode(ctx context.Context, home, _, staging string, dryRun bool, out io.Writer, w writeSink) error {
	agentsDir := filepath.Join(home, ".config", "opencode", "agents")
	pins, err := deps.Load()
	if err != nil {
		return err
	}
	roster, err := agentdef.Roster(pins.Subagents)
	if err != nil {
		return err
	}
	for _, d := range roster {
		mode := "subagent"
		if d.Primary() {
			mode = "primary"
		}
		content := fmt.Sprintf("---\ndescription: %q\nmode: %s\n---\n\n%s", d.Description, mode, d.Prompt())
		dst := filepath.Join(agentsDir, d.Name+".md")
		if err := w.write(dst, content); err != nil {
			return err
		}
	}
	_ = staging
	_ = out
	return nil
}

type openCodeManifest struct {
	Skills []openCodeManifestSkill `json:"skills"`
}

type openCodeManifestSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	RelPath     string `json:"relPath"`
}

func openCodeSkillManifest(staging string) (openCodeManifest, error) {
	var out openCodeManifest
	for _, p := range tmpl.List("skills") {
		base := strings.TrimSuffix(filepath.Base(p), ".md")
		if base == "" {
			continue
		}
		body, err := tmpl.Read("skills/" + base + ".md")
		if err != nil {
			continue
		}
		name, desc := parseSkillFrontmatter(body, base)
		out.Skills = append(out.Skills, openCodeManifestSkill{
			ID:          base,
			Name:        name,
			Description: desc,
			RelPath:     filepath.ToSlash(filepath.Join("skills", base, "SKILL.md")),
		})
	}
	if _, err := readPluginEmbedded("skills/fabrik/SKILL.md"); err == nil {
		out.Skills = append(out.Skills, openCodeManifestSkill{
			ID:          "fabrik",
			Name:        "fabrik",
			Description: "Fabrik CLI commands and navigation reference.",
			RelPath:     "skills/fabrik/SKILL.md",
		})
	}
	_ = staging
	return out, nil
}

func parseSkillFrontmatter(body, fallbackName string) (name, desc string) {
	name = fallbackName
	desc = "Fabrik skill " + fallbackName
	if !strings.HasPrefix(body, "---\n") {
		return name, desc
	}
	end := strings.Index(body[4:], "\n---")
	if end < 0 {
		return name, desc
	}
	block := body[4 : 4+end]
	for _, line := range strings.Split(block, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			switch k {
			case "name":
				if v != "" {
					name = v
				}
			case "description":
				if v != "" {
					desc = v
				}
			}
		}
	}
	return name, desc
}

// MergeOpenCodePlugin adds the fabrik plugin directory to repo opencode.json plugin list.
func MergeOpenCodePlugin(repoAbs, staging string, dryRun bool, out io.Writer) error {
	if repoAbs == "" {
		return nil
	}
	path := filepath.Join(repoAbs, "opencode.json")
	return patchJSONFile(path, func(root map[string]any) {
		plugin := mergeOpenCodePluginPaths(root, staging)
		root["plugin"] = plugin
		delete(root, "plugins")
	}, dryRun, out)
}

func mergeOpenCodePluginPaths(root map[string]any, staging string) []any {
	var out []any
	seen := map[string]bool{}
	add := func(p string) {
		clean := filepath.Clean(p)
		if clean == "" || seen[clean] {
			return
		}
		seen[clean] = true
		out = append(out, p)
	}
	for _, key := range []string{"plugin", "plugins"} {
		items, ok := root[key].([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	}
	add(staging)
	return out
}

func OpenCodeStagingDir() (string, error) {
	root, err := store.PluginsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "opencode"), nil
}

func openCodePackageJSON() string {
	raw := map[string]any{
		"name":        "@fabrik/opencode-plugin",
		"version":     PluginVersion,
		"description": "Fabrik agents, skills, and usage hooks for OpenCode",
		"type":        "module",
		"exports":     "./index.ts",
	}
	b, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return ""
	}
	return string(b) + "\n"
}

func openCodePluginTS() string {
	return `import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";
import { Plugin, Skill } from "@opencode/plugin";

const root = dirname(fileURLToPath(import.meta.url));

function usageHook(event: string, payload: Record<string, unknown>) {
  spawnSync("fabrik", ["usage", "hook", "opencode", event], {
    input: JSON.stringify(payload ?? {}),
    encoding: "utf8",
    stdio: ["pipe", "ignore", "ignore"],
  });
}

export default Plugin.define({
  id: "fabrik",
  async setup(ctx) {
    await ctx.mcp.transform((editor) => {
      editor.set("fabrik", {
        type: "local",
        command: ["fabrik", "mcp"],
      });
    });

    const manifest = JSON.parse(
      readFileSync(join(root, "manifest.json"), "utf8"),
    ) as { skills: { id: string; name: string; description: string; relPath: string }[] };

    await ctx.skill.transform((editor) => {
      for (const s of manifest.skills) {
        const content = readFileSync(join(root, s.relPath), "utf8");
        editor.add({
          id: Skill.ID.make(s.id),
          name: Skill.Name.make(s.name),
          description: s.description,
          path: Skill.Info.fields.path.make(join(root, s.relPath)),
          content,
        });
      }
    });

    await ctx.session.hook("prompt", (event) => {
      usageHook("beforeSubmitPrompt", event as Record<string, unknown>);
    });

    const controller = new AbortController();
    void (async () => {
      for await (const event of ctx.event.subscribe({
        types: ["tool.execute.after", "session.idle"],
        signal: controller.signal,
      })) {
        if (event.type === "tool.execute.after") {
          usageHook("postToolUse", event as Record<string, unknown>);
        }
      }
    })();

    return () => controller.abort();
  },
});
`
}
