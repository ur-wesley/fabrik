package flow

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// TestResolveFlowProviderKeepsAgentInstance: an explicit provider that is not a
// built-in driver is passed through unchanged, so a named agent instance
// reaches the ACP layer instead of being replaced by the default provider.
func TestResolveFlowProviderKeepsAgentInstance(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	assert.Equal(t, "vibe", ResolveFlowProvider(t.Context(), "vibe"))
	assert.Equal(t, "claude", ResolveFlowProvider(t.Context(), "CLAUDE"))
	assert.Equal(t, "opencode", ResolveFlowProvider(t.Context(), ""))
}
