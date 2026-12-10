package canvasapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// setupProviderResolveTest isolates the canvas store and clears the fake mode so
// resolution tests see the real provider/instance split.
func setupProviderResolveTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "0")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

// TestResolveProviderOrInstance: built-in drivers, shipped instances and
// driver-prefixed instance ids all resolve, and a typo suggests the instance.
func TestResolveProviderOrInstance(t *testing.T) {
	setupProviderResolveTest(t)
	stubAgentLookPath(t, "vibe", "vibe-acp")

	id, isInstance, err := resolveProviderOrInstance(t.Context(), "CLAUDE")
	require.NoError(t, err)
	assert.Equal(t, "claude", id, "built-in drivers normalize to their lowercase name")
	assert.False(t, isInstance)

	id, isInstance, err = resolveProviderOrInstance(t.Context(), "vibe")
	require.NoError(t, err)
	assert.Equal(t, "vibe", id, "a shipped instance resolves to its id")
	assert.True(t, isInstance)

	id, isInstance, err = resolveProviderOrInstance(t.Context(), "ACP:Vibe-acp")
	require.NoError(t, err)
	assert.Equal(t, "vibe-acp", id, "a driver-prefixed instance resolves case-insensitively")
	assert.True(t, isInstance)

	_, _, err = resolveProviderOrInstance(t.Context(), "vibee")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "vibe", "an unknown name suggests the closest instance")
	assert.Contains(t, err.Error(), "did you mean")
}

// TestResolveProviderOrInstanceRejectsDisabled: a stored instance that is
// disabled fails closed instead of falling back to a built-in driver.
func TestResolveProviderOrInstanceRejectsDisabled(t *testing.T) {
	setupProviderResolveTest(t)
	stubAgentLookPath(t)

	_, _, err := resolveProviderOrInstance(t.Context(), "vibe")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disabled")
}

// TestResolveQueueProviderAndModelKeepsExplicit: an explicit provider or model is
// never replaced by a default, and an instance contributes its own default model.
func TestResolveQueueProviderAndModelKeepsExplicit(t *testing.T) {
	setupProviderResolveTest(t)
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.DefaultProvider = "claude"
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"work": {
			ID: "work", Driver: "exec", Command: []string{"work"},
			DefaultModel: "w1", Enabled: true,
		},
	}
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	provider, model := resolveQueueProviderAndModel(t.Context(), "nope", "some-model")
	assert.Equal(t, "nope", provider, "an unknown explicit provider is returned unchanged")
	assert.Equal(t, "some-model", model, "an explicit model is preserved")

	provider, model = resolveQueueProviderAndModel(t.Context(), "work", "")
	assert.Equal(t, "work", provider)
	assert.Equal(t, "w1", model, "an instance contributes its default model")

	provider, model = resolveQueueProviderAndModel(t.Context(), "CLAUDE", "opus")
	assert.Equal(t, "claude", provider)
	assert.Equal(t, "opus", model)
}

// TestStartChatWithAgentInstance: a chat session may start on a named agent
// instance and inherits the instance default model.
func TestStartChatWithAgentInstance(t *testing.T) {
	_, board := setupToolsTestBoard(t)
	stubAgentLookPath(t, "vibe")

	sess, err := StartChatWithOptions(board.ID, "vibe", "", "[]", StartChatOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	assert.Equal(t, "vibe", sess.Provider)
	assert.Equal(t, DefaultVibeModel, sess.Model, "an instance session starts on the instance model")
}

// TestResolveDelegationTargetAcceptsAgentInstance: delegating a child thread to
// a named instance passes validation and inherits the instance model.
func TestResolveDelegationTargetAcceptsAgentInstance(t *testing.T) {
	boardID, parent := setupDelegateBoard(t)
	stubAgentLookPath(t, "vibe")

	provider, model, err := resolveDelegationTarget(background(), parent, "general", StartDelegatedTaskInput{
		BoardID: boardID, ParentSessionID: parent.ID, Task: "do it", Provider: "vibe",
	})
	require.NoError(t, err)
	assert.Equal(t, "vibe", provider)
	assert.Equal(t, DefaultVibeModel, model)
}
