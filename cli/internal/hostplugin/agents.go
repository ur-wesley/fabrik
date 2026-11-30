package hostplugin

import (
	"path"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func materializeSkills(baseDir string, w writeSink) error {
	for _, p := range tmpl.List("skills") {
		base := strings.TrimSuffix(path.Base(p), ".md")
		if base == "" {
			continue
		}
		body, err := tmpl.Read("skills/" + base + ".md")
		if err != nil {
			continue
		}
		dst := joinPath(baseDir, "skills", base, "SKILL.md")
		if err := w.write(dst, body); err != nil {
			return err
		}
	}
	if fabrikSkill, err := readPluginEmbedded("skills/fabrik/SKILL.md"); err == nil {
		dst := joinPath(baseDir, "skills", "fabrik", "SKILL.md")
		if err := w.write(dst, string(fabrikSkill)); err != nil {
			return err
		}
	}
	return nil
}

func materializeAgents(baseDir, layout string, w writeSink) error {
	pins, err := deps.Load()
	if err != nil {
		return err
	}
	roster, err := agentdef.Roster(pins.Subagents)
	if err != nil {
		return err
	}
	for _, d := range roster {
		var content string
		switch layout {
		case "cursor":
			content = d.Cursor()
		case "antigravity":
			content = d.Antigravity()
		default:
			content = d.Prompt()
		}
		dst := joinPath(baseDir, "agents", d.Name+".md")
		if err := w.write(dst, content); err != nil {
			return err
		}
	}
	return nil
}
