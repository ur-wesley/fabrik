// Package dshpresets installs Fabrik's agent roster as DeepSeek Harness agent
// presets.
//
// DSH 0.2.x no longer reads the legacy <dshHome>/.agent-presets directory.
// An agent preset is an @deepseek-ai/dsh-agent-preset declaration row in a
// Cordis patch layer. Fabrik therefore keeps one managed block inside every
// installed profile's cordis.patch.yml, so the presets appear in the picker
// without a bundle install and survive profile recomposition. Re-running
// `fabrik init` replaces only the managed block; user patch entries outside
// the markers are preserved.
//
// The same run publishes the embedded skill bodies to the DSH user skills
// root (<dshHome>/skills), so Fabrik skills are selectable in every workspace.
// Existing user skills are never overwritten. Legacy Fabrik preset directories
// are removed because this DSH release ignores them.
package dshpresets

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/dshpatch"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// Install declares one DSH agent preset per Fabrik agent in every installed
// DSH profile and publishes Fabrik skills to the DSH user skills root. It is
// a no-op when DeepSeek Harness is not installed (no DSH home).
func Install(dryRun bool, out io.Writer) error {
	home, err := dshpatch.Home()
	if err != nil {
		return err
	}
	if st, serr := os.Stat(home); serr != nil || !st.IsDir() {
		if dryRun {
			reportf(out, "dry-run: skip dsh presets (no DeepSeek Harness home at %s)\n", home)
		}
		return nil
	}

	agents, err := presetAgents()
	if err != nil {
		return err
	}
	block, err := presetsBlock(agents)
	if err != nil {
		return err
	}

	profiles, err := dshpatch.Profiles(home)
	if err != nil {
		return err
	}
	patched := 0
	for _, dir := range profiles {
		patchPath := filepath.Join(dir, "cordis.patch.yml")
		wrote, uerr := upsertProfile(patchPath, block, dryRun, out)
		if uerr != nil {
			return uerr
		}
		if wrote {
			patched++
		}
	}

	skills, err := installUserSkills(home, dryRun, out)
	if err != nil {
		return err
	}
	removed, err := removeLegacyPresetDirs(home, agents, dryRun, out)
	if err != nil {
		return err
	}

	if !dryRun {
		reportf(
			out, "dsh presets %d agents -> %s (%d profiles, %d skills)\n",
			len(agents), filepath.Join(home, "profiles"), patched, skills)
		if removed > 0 {
			reportf(out, "dsh presets removed %d legacy preset directories\n", removed)
		}
	}
	return nil
}

// presetAgents returns the pinned roster without shared fragments.
func presetAgents() ([]string, error) {
	pins, err := deps.Load()
	if err != nil {
		return nil, err
	}
	roster, err := agentdef.Roster(pins.Subagents)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(roster))
	for _, d := range roster {
		out = append(out, d.Name)
	}
	return out, nil
}

func presetsBlock(agents []string) (string, error) {
	var b strings.Builder
	b.WriteString("- insert:\n")
	for i, a := range agents {
		row, err := presetRow(a, 10+i)
		if err != nil {
			return "", err
		}
		b.WriteString(row)
	}
	return b.String(), nil
}

func presetRow(agent string, order int) (string, error) {
	d, err := agentdef.Load(agent)
	if err != nil {
		return "", err
	}
	intro := fmt.Sprintf("You are the Fabrik %s agent. Follow the role and workflow below.\n\n", displayName(agent))
	prompt := indentBlock(intro+strings.TrimRight(d.Prompt(), "\n"), 16)
	replacer := strings.NewReplacer(
		"{{AGENT_ID}}", "fabrik-"+agent,
		"{{NAME}}", yamlString("Fabrik "+displayName(agent)),
		"{{DESCRIPTION}}", yamlString(d.Description),
		"{{ORDER}}", strconv.Itoa(order),
		"{{PERSONA}}", prompt,
	)
	return replacer.Replace(presetRowTemplate), nil
}

// displayName matches initer's roster labels (style-smells reads "Style").
func displayName(agent string) string {
	if agent == "style-smells" {
		return "Style"
	}
	if agent == "" {
		return agent
	}
	return strings.ToUpper(agent[:1]) + agent[1:]
}

// yamlString emits a double-quoted YAML scalar.
func yamlString(s string) string {
	return strconv.Quote(s)
}

// indentBlock prefixes every non-empty line with n spaces for a YAML block
// scalar. Empty lines stay empty so they round-trip as blank lines.
func indentBlock(text string, n int) string {
	pad := strings.Repeat(" ", n)
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l == "" {
			continue
		}
		lines[i] = pad + l
	}
	return strings.Join(lines, "\n")
}

func upsertProfile(patchPath, block string, dryRun bool, out io.Writer) (bool, error) {
	data, err := os.ReadFile(filepath.Clean(patchPath)) //nolint:gosec // patchPath is a profile dir + fixed filename
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	updated := dshpatch.Upsert(string(data), dshpatch.PresetsKey, block)
	if updated == string(data) {
		return false, nil
	}
	if dryRun {
		reportf(out, "dry-run: write %s\n", patchPath)
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(patchPath), fileutil.DirPerm); err != nil {
		return false, err
	}
	//nolint:gosec // G703: patchPath is a profile dir + fixed filename
	if err := os.WriteFile(patchPath, []byte(updated), fileutil.ConfigPerm); err != nil {
		return false, err
	}
	return true, nil
}

func skillNames() []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range tmpl.List("skills") {
		name := path.Base(strings.TrimSuffix(p, ".md"))
		if name == "" || name == "." || name == "/" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func installUserSkills(home string, dryRun bool, out io.Writer) (int, error) {
	created := 0
	for _, name := range skillNames() {
		if name == "" || name == "." || name == "/" || strings.ContainsAny(name, `/\`) {
			continue
		}
		body, err := tmpl.Read("skills/" + name + ".md")
		if err != nil {
			continue
		}
		skillPath := filepath.Join(home, "skills", name, "SKILL.md")
		if _, err := os.Stat(skillPath); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return created, err
		}
		if dryRun {
			reportf(out, "dry-run: write %s\n", skillPath)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(skillPath), fileutil.DirPerm); err != nil {
			return created, err
		}
		if err := os.WriteFile(skillPath, []byte(body), fileutil.ConfigPerm); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func removeLegacyPresetDirs(home string, agents []string, dryRun bool, out io.Writer) (int, error) {
	removed := 0
	for _, a := range agents {
		dir := filepath.Join(home, ".agent-presets", "fabrik-"+a)
		if _, err := os.Stat(dir); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return removed, err
		}
		if dryRun {
			reportf(out, "dry-run: remove %s\n", dir)
			removed++
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// presetRowTemplate declares one DSH agent preset. The plugin rows track the
// shipped standard composition exactly (only the persona prompt differs), so
// every mounted plugin is one the running DSH already activates.
const presetRowTemplate = `    - id: preset-{{AGENT_ID}}
      name: '@deepseek-ai/dsh-agent-preset'
      config:
        id: {{AGENT_ID}}
        name: {{NAME}}
        description: {{DESCRIPTION}}
        order: {{ORDER}}
        plugins:
          - id: persona
            name: '@deepseek-ai/dsh-persona'
            config:
              prefix: |-
{{PERSONA}}
              suffix: Your working directory is {{cwd}}.
          - id: agent-instructions
            name: '@deepseek-ai/dsh-agent-instructions'
            config:
              maxBytes: 65536
          - id: time-context
            name: '@deepseek-ai/dsh-time-context'
          - id: tool-bash
            name: '@deepseek-ai/dsh-tool-bash'
            disabled: !!js process.platform === 'win32'
          - id: tool-pwsh
            name: '@deepseek-ai/dsh-tool-pwsh'
            disabled: !!js process.platform !== 'win32'
          - id: tool-fs
            name: '@deepseek-ai/dsh-tool-fs'
          - id: tool-fs-search
            name: '@deepseek-ai/dsh-tool-fs-search'
            config:
              sampleOverCapGlobResults: false
          - id: tool-jobs
            name: '@deepseek-ai/dsh-tool-jobs'
          - id: tool-schedule
            name: '@deepseek-ai/dsh-tool-schedule'
          - id: skill-filesystem
            name: '@deepseek-ai/dsh-skill-filesystem'
          - id: tool-skill
            name: '@deepseek-ai/dsh-tool-skill'
          - id: command-goal
            name: '@deepseek-ai/dsh-command-goal'
          - id: tool-goal
            name: '@deepseek-ai/dsh-tool-goal'
          - id: planning
            name: cordis:group
            group: true
            isolate:
              planMode: true
            config:
              - id: plan-mode
                name: '@deepseek-ai/dsh-plan-mode'
          - id: compaction
            name: cordis:group
            group: true
            isolate:
              compaction: true
              toolResultPruner: true
            config:
              - id: compaction-basic
                name: '@deepseek-ai/dsh-compaction-basic'
              - id: command-compact
                name: '@deepseek-ai/dsh-command-compact'
              - id: tool-result-pruner
                name: '@deepseek-ai/dsh-compaction-tool-result-pruner'
                config:
                  thresholdChars: 8192
                  headChars: 4096
                  tailChars: 1024
          - id: delegation
            name: cordis:group
            group: true
            isolate:
              workflowEngine: true
            config:
              - id: tool-subagent-control
                name: '@deepseek-ai/dsh-tool-subagent-control'
              - id: tool-subagent-list-agents
                name: '@deepseek-ai/dsh-tool-subagent-control/list-agents'
              - id: tool-subagent
                name: '@deepseek-ai/dsh-tool-subagent'
                config:
                  provider: spawn
                  toolName: subagent
                  modelSelectionSettings: true
              - id: tool-subagent-fork
                name: '@deepseek-ai/dsh-tool-subagent'
                config:
                  provider: fork
                  toolName: subagent_fork
              - id: workflow-ptc
                name: '@deepseek-ai/dsh-workflow-ptc'
                config:
                  provider: spawn
              - id: tool-workflow
                name: '@deepseek-ai/dsh-tool-workflow'
          - id: tool-ask-user
            name: '@deepseek-ai/dsh-tool-ask-user'
          - id: tool-todo
            name: '@deepseek-ai/dsh-tool-todo'
            config:
              allowParallelInProgress: true
          - id: tool-web
            name: '@deepseek-ai/dsh-tool-web'
            config:
              fetch: true
              searchTimeoutMs: 60000
          - id: present
            name: '@deepseek-ai/dsh-tool-present'
          - id: tool-plugin-manager
            name: '@deepseek-ai/dsh-plugin-manager/tools'
            disabled: true
          - id: tool-plugin-market
            name: '@deepseek-ai/dsh-plugin-market/tools'
            disabled: true
`
