package canvasacp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// disallowedToolValues collects every --disallowedTools value in args.
func disallowedToolValues(t *testing.T, args []string) []string {
	t.Helper()
	var out []string
	for i, a := range args {
		if a == "--disallowedTools" {
			require.Less(t, i+1, len(args), "every --disallowedTools needs a value")
			out = append(out, args[i+1])
		}
	}
	return out
}

func disallowedToolSet(values []string) map[string]bool {
	set := map[string]bool{}
	for _, v := range values {
		for _, tool := range strings.Split(v, ",") {
			if clean := strings.TrimSpace(tool); clean != "" {
				set[clean] = true
			}
		}
	}
	return set
}

// TestClaudeArgsDisallowNativeTaskWhenPoolActive guards Task 10 (F7/F8): when
// a cross-provider subagent pool is active, Claude must not reach native
// subagent tools — Task and Agent ride the --disallowedTools list.
func TestClaudeArgsDisallowNativeTaskWhenPoolActive(t *testing.T) {
	h := SessionHandle{
		ID: "s1", Provider: ProviderClaude, BoardID: "b", Model: "m",
		Agent: "general", AccessMode: "full", NativeSubagentsBlocked: true,
	}
	args := claudeRunArgsForTurn(h, AdapterOptions{}, "do it", t.TempDir(), false, false)
	set := disallowedToolSet(disallowedToolValues(t, args))
	assert.True(t, set["Task"], "pool mode must disallow Task, got %v", args)
	assert.True(t, set["Agent"], "pool mode must disallow Agent, got %v", args)
}

// TestClaudeArgsKeepTaskWhenNoPool keeps the native task tool available when
// no pool is active: no --disallowedTools value may name Task or Agent.
func TestClaudeArgsKeepTaskWhenNoPool(t *testing.T) {
	h := SessionHandle{
		ID: "s1", Provider: ProviderClaude, BoardID: "b", Model: "m",
		Agent: "general", AccessMode: "full",
	}
	args := claudeRunArgsForTurn(h, AdapterOptions{}, "do it", t.TempDir(), false, false)
	set := disallowedToolSet(disallowedToolValues(t, args))
	assert.False(t, set["Task"], "no pool must keep Task, got %v", args)
	assert.False(t, set["Agent"], "no pool must keep Agent, got %v", args)
}

// TestClaudeArgsKeepTaskWhenFabrikMCPDisabled never blocks native tools when
// the Fabrik MCP is off: without subagent_run there is no pool route, so
// blocking Task/Agent would strand delegation entirely.
func TestClaudeArgsKeepTaskWhenFabrikMCPDisabled(t *testing.T) {
	h := SessionHandle{
		ID: "s1", Provider: ProviderClaude, BoardID: "b", Model: "m",
		Agent: "general", AccessMode: "full", NativeSubagentsBlocked: true,
		MCPOverrides: map[string]bool{"fabrik": false},
	}
	args := claudeRunArgsForTurn(h, AdapterOptions{}, "do it", t.TempDir(), false, false)
	set := disallowedToolSet(disallowedToolValues(t, args))
	assert.False(t, set["Task"], "disabled Fabrik MCP must keep Task, got %v", args)
	assert.False(t, set["Agent"], "disabled Fabrik MCP must keep Agent, got %v", args)
}
