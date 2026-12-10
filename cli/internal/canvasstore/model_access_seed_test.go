package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkAllModelAccessSeededMarksEveryProvider(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	seeded, err := ModelAccessSeeded(ctx, ACPProviderCursor)
	require.NoError(t, err)
	assert.False(t, seeded)

	require.NoError(t, MarkAllModelAccessSeeded(ctx, []string{"  Cursor ", "opencode", "", "claude"}))

	for _, provider := range []string{ACPProviderCursor, ACPProviderOpenCode, ACPProviderClaude} {
		seeded, err = ModelAccessSeeded(ctx, provider)
		require.NoError(t, err)
		assert.True(t, seeded, "provider %s must be marked seeded", provider)
	}
	seeded, err = ModelAccessSeeded(ctx, ACPProviderAntigravity)
	require.NoError(t, err)
	assert.False(t, seeded, "providers outside the call stay unseeded")
}

func TestMarkAllModelAccessSeededIgnoresEmptyInput(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	require.NoError(t, MarkAllModelAccessSeeded(ctx, nil))
	require.NoError(t, MarkAllModelAccessSeeded(ctx, []string{"  ", ""}))

	seeded, err := ModelAccessSeeded(ctx, ACPProviderOpenCode)
	require.NoError(t, err)
	assert.False(t, seeded)
}

func TestMarkAllModelAccessSeededKeepsExistingMarkers(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	require.NoError(t, MarkModelAccessSeeded(ctx, ACPProviderACP))
	require.NoError(t, MarkAllModelAccessSeeded(ctx, []string{ACPProviderCursor}))

	for _, provider := range []string{ACPProviderACP, ACPProviderCursor} {
		seeded, err := ModelAccessSeeded(ctx, provider)
		require.NoError(t, err)
		assert.True(t, seeded, "provider %s must stay seeded", provider)
	}

	// A config reset starts a fresh setup: every marker is cleared.
	_, err := ResetCanvasConfig(ctx)
	require.NoError(t, err)
	for _, provider := range []string{ACPProviderACP, ACPProviderCursor} {
		seeded, err := ModelAccessSeeded(ctx, provider)
		require.NoError(t, err)
		assert.False(t, seeded, "a reset clears the marker for %s", provider)
	}
}
