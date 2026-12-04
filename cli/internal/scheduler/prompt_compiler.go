package scheduler

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

// CompileSubagentPrompt merges agent template, attached skills, and upstream JSON constraints.
func CompileSubagentPrompt(agentKind string, skillIDs []string, upstream map[string]json.RawMessage,
	userPrompt string) (string, error) {
	agentID := strings.TrimPrefix(strings.TrimSpace(agentKind), "subagent.")
	if agentID == "" {
		return "", fmt.Errorf("fabrik: invalid subagent kind %q", agentKind)
	}
	base, err := flowcatalog.AgentTemplate(agentID)
	if err != nil {
		return "", err
	}
	var parts []string
	parts = append(parts, base)
	for _, sid := range skillIDs {
		sid = strings.TrimSpace(sid)
		if sid == "" {
			continue
		}
		body, err := flowcatalog.SkillTemplate(sid)
		if err != nil {
			return "", err
		}
		parts = append(parts, "\n---\n## Skill: "+sid+"\n"+body)
	}
	if len(upstream) > 0 {
		b, merr := json.MarshalIndent(upstream, "", "  ")
		if merr != nil {
			return "", merr
		}
		parts = append(parts, "\n---\n## Upstream context (JSON)\n```json\n"+string(b)+"\n```")
	}
	if strings.TrimSpace(userPrompt) != "" {
		parts = append(parts, "\n---\n## Task\n"+strings.TrimSpace(userPrompt))
	}
	return strings.Join(parts, "\n"), nil
}
