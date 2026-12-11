// Scripted host-offline delegate scenario (Task 15): the thread_delegate MCP
// tool belongs here, so this scenario asserts its degraded, non-error result
// with the fallback object and the "Host offline: " prefix, reusing the seams
// from host_fallback_test.go.
package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// TestScenarioHostOfflineDelegate: with no live host, thread_delegate runs the
// real in-process RunSubagent instead of failing the turn, and the degraded
// result carries the fallback object plus the "Host offline: " prefix.
func TestScenarioHostOfflineDelegate(t *testing.T) {
	_, _, _ = setupOfflineRepo(t)
	// Routing is irrelevant here: skip the pool auto-fill (and its cold
	// provider-auth probes) so the scenario stays fast.
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.PreferCrossProvider = false
	_, err := canvasstore.SaveCanvasConfig(context.Background(),
		canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	out, err := ThreadDelegate(context.Background(), threadDelegateIn{
		Agent: "general", Prompt: "shape",
	})
	require.NoError(t, err, "host-offline delegate is a result, never an error")
	m, ok := out.(map[string]any)
	require.True(t, ok, "fallback result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	assert.Equal(t, "delegate", m["action"])

	text, ok := m["output"].(string)
	require.True(t, ok, "fallback result must carry output text, got %T", m["output"])
	assert.True(t, strings.HasPrefix(text, "Host offline: "),
		"degraded text must start with \"Host offline: \", got %q", text)

	notice, ok := m["notice"].(string)
	require.True(t, ok, "fallback result must carry a notice, got %T", m["notice"])
	assert.True(t, strings.HasPrefix(notice, "Host offline: "),
		"degraded notice must start with \"Host offline: \", got %q", notice)

	fb, ok := m["fallback"].(OfflineFallback)
	require.True(t, ok, "degraded result must carry a fallback object, got %T", m["fallback"])
	assert.Equal(t, "thread.delegate", fb.From)
	assert.NotEmpty(t, fb.To, "fallback.to must say what ran instead")
	assert.True(t, strings.HasPrefix(fb.Reason, "host offline:"),
		"fallback.reason %q must start with \"host offline:\"", fb.Reason)
}
