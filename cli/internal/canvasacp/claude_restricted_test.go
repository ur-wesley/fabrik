package canvasacp

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaudeQuestionOmitsToolsAndResume(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		args := claudeRunArgsForTurn(SessionHandle{TurnPolicy: TurnPolicyRead, Agent: "build", ProviderSessionID: "previous-full", AccessMode: "full"}, AdapterOptions{}, "Would that work?", "dir", interactive, false)
		for _, deny := range []string{"--resume", "--agent", "--plugin-dir", "--dangerously-skip-permissions", "--allow-dangerously-skip-permissions"} {
			require.NotContains(t, args, deny)
		}
		for _, must := range []string{"--bare", "--strict-mcp-config", "--tools"} {
			require.Contains(t, args, must)
		}
	}
}

// TestClaudeRestrictedArgsKeepDisplayTool pins Review Focus 1 on the Claude
// side: an answer turn keeps exactly one tool — the chat_render_html display
// tool — through its own single-server MCP config. The deny-all flag is gone,
// because Claude lets a deny override an allow.
func TestClaudeRestrictedArgsKeepDisplayTool(t *testing.T) {
	for _, policy := range []string{TurnPolicyRead, TurnPolicyTools, TurnPolicyAgent} {
		for _, interactive := range []bool{false, true} {
			h := SessionHandle{
				TurnPolicy: policy, Agent: "build", AccessMode: "full",
				ProviderSessionID: "previous-full", HostSessionID: "chat-1",
			}
			dir := t.TempDir()
			display, err := writeDisplayMCPConfig(dir, "", runtimeProfileFromHandle(h))
			require.NoError(t, err)
			require.Equal(t, filepath.Join(dir, displayMCPConfigFile), display)

			args := claudeRunArgsForTurn(h, AdapterOptions{}, "Show the issue counts per status as a chart", dir, interactive, false)
			require.Contains(t, args, "--bare", "policy %q", policy)
			require.Contains(t, args, "--strict-mcp-config", "policy %q", policy)
			require.Contains(t, args, "--tools", "policy %q", policy)
			require.NotContains(t, args, "--disallowedTools",
				"a deny-all list would override the allowed display tool, policy %q", policy)

			idx := -1
			for i, a := range args {
				if a == "--mcp-config" {
					idx = i
				}
			}
			require.GreaterOrEqual(t, idx, 0, "the display config must be passed, policy %q", policy)
			require.Less(t, idx+1, len(args))
			require.True(t, strings.HasSuffix(args[idx+1], "mcp-display.json"),
				"mcp config must be the display config, got %q", args[idx+1])
			require.Equal(t, display, args[idx+1], "the config the args name must be the file the runtime wrote")

			require.Contains(t, args, "--allowedTools", "policy %q", policy)
			require.Equal(t, "mcp__fabrik__chat_render_html", args[idxOf(t, args, "--allowedTools")+1],
				"only the display tool may be allowed, policy %q", policy)

			for _, deny := range []string{
				"--plugin-dir", "--resume", "--agent", "--permission-mode",
				"--dangerously-skip-permissions", "--allow-dangerously-skip-permissions",
				"--add-dir", "--permission-prompt-tool",
			} {
				require.NotContains(t, args, deny, "policy %q", policy)
			}
		}
	}
}

// TestClaudeRestrictedArgsFabrikDisabledStaysToolFree keeps the old behaviour
// when the user turned the Fabrik MCP server off: no MCP config, no allowed
// tool, and the deny-all list back in place.
func TestClaudeRestrictedArgsFabrikDisabledStaysToolFree(t *testing.T) {
	h := SessionHandle{
		TurnPolicy: TurnPolicyRead, Agent: "build", AccessMode: "full",
		MCPOverrides: map[string]bool{"fabrik": false}, HostSessionID: "chat-1",
	}
	dir := t.TempDir()
	display, err := writeDisplayMCPConfig(dir, "", runtimeProfileFromHandle(h))
	require.NoError(t, err)
	require.Empty(t, display, "a disabled Fabrik MCP writes no display config")
	require.NoFileExists(t, filepath.Join(dir, displayMCPConfigFile))

	args := claudeRunArgsForTurn(h, AdapterOptions{}, "Would that work?", dir, false, false)
	require.NotContains(t, args, "--mcp-config")
	require.NotContains(t, args, "--allowedTools")
	set := disallowedToolSet(disallowedToolValues(t, args))
	require.True(t, set["*"], "a tool-free turn keeps the deny-all list, got %v", args)
}

// idxOf returns the index of the last occurrence of flag in args, failing the
// test when the flag is absent.
func idxOf(t *testing.T, args []string, flag string) int {
	t.Helper()
	idx := -1
	for i, a := range args {
		if a == flag {
			idx = i
		}
	}
	require.GreaterOrEqual(t, idx, 0, "missing flag %q in %v", flag, args)
	return idx
}
