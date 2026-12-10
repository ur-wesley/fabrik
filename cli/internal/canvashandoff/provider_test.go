package canvashandoff

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// TestResolveHandoffProviderAcceptsAgentInstance: a handoff may drive a named
// agent instance, not just the five built-in drivers.
func TestResolveHandoffProviderAcceptsAgentInstance(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"work": {ID: "work", Driver: "exec", Command: []string{"work"}, Enabled: true},
		"off":  {ID: "off", Driver: "acp", Command: []string{"off"}, Enabled: false},
	}
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	prov, inst, err := resolveHandoffProvider(ctx, "WORK")
	require.NoError(t, err)
	assert.Equal(t, canvasacp.Provider("work"), prov)
	require.NotNil(t, inst)
	assert.Equal(t, "exec", inst.Driver)

	_, _, err = resolveHandoffProvider(ctx, "off")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")

	_, _, err = resolveHandoffProvider(ctx, "nope")
	require.Error(t, err)

	builtin, inst, err := resolveHandoffProvider(ctx, "claude")
	require.NoError(t, err)
	assert.Equal(t, canvasacp.ProviderClaude, builtin)
	assert.Nil(t, inst)
}
