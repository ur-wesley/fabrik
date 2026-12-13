package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaudeQuestionOmitsToolsAndResume(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		args := claudeRunArgsForTurn(SessionHandle{TurnPolicy: TurnPolicyRead, Agent: "build", ProviderSessionID: "previous-full", AccessMode: "full"}, AdapterOptions{}, "Would that work?", "dir", interactive, false)
		for _, deny := range []string{"--resume", "--agent", "--plugin-dir", "--mcp-config", "--dangerously-skip-permissions", "--allow-dangerously-skip-permissions"} {
			require.NotContains(t, args, deny)
		}
		for _, must := range []string{"--bare", "--strict-mcp-config", "--tools", "--disallowedTools", "*"} {
			require.Contains(t, args, must)
		}
	}
}
