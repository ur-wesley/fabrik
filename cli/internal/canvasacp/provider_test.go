package canvasacp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFakeRoundtrip(t *testing.T) {
	ctx := context.Background()
	f := NewFakeProvider(ProviderOpenCode)
	assert.Equal(t, ProviderOpenCode, f.Name())

	// ListModels: scripted, deterministic.
	models, err := f.ListModels(ctx)
	require.NoError(t, err)
	require.Len(t, models, len(DefaultFakeModels))
	assert.Equal(t, "fake-default", models[0].ID)

	// StartSession: unknown model rejected; happy path mints handle.
	_, err = f.StartSession(ctx, "board-1", "nope", nil)
	require.Error(t, err)
	_, err = f.StartSession(ctx, "", "fake-default", nil)
	require.Error(t, err)
	handle, err := f.StartSession(ctx, "board-1", "fake-default", []string{"thought-a"})
	require.NoError(t, err)
	assert.Equal(t, "fake-sess-1", handle.ID)
	assert.Equal(t, ProviderOpenCode, handle.Provider)
	assert.Equal(t, "board-1", handle.BoardID)

	// Send streams deterministic PatchEvents.
	ch, err := f.Send(ctx, handle, "hello canvas")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, got, 3)
	assert.Equal(t, "fake reply to: hello canvas", got[0].Reply)
	assert.Equal(t, PatchOpCreate, got[1].Op)
	assert.Contains(t, got[1].Reply, "created one thought")
	assert.Equal(t, PatchOpLink, got[2].Op)

	// Send rejects empty messages and unknown sessions.
	_, err = f.Send(ctx, handle, "   ")
	require.Error(t, err)
	_, err = f.Send(ctx, SessionHandle{ID: "missing"}, "hi")
	require.Error(t, err)

	// Cancel: first call ok, second errors; Sends fail after cancel.
	require.NoError(t, f.Cancel(handle))
	require.Error(t, f.Cancel(handle))
	require.Error(t, f.Cancel(SessionHandle{ID: "missing"}))
	_, err = f.Send(ctx, handle, "after cancel")
	require.Error(t, err)
}

func TestPatchEventValidate(t *testing.T) {
	require.NoError(t, PatchEvent{Reply: "hi"}.Validate())
	require.NoError(t, PatchEvent{Kind: EventKindThinking, Detail: "hmm"}.Validate())
	require.NoError(t, PatchEvent{Kind: EventKindBoardDirty, BoardDirty: true}.Validate())
	require.NoError(t, PatchEvent{
		Kind: EventKindSuggestedActions,
		SuggestedActions: []SuggestedAction{
			{Label: "Split thought", Prompt: "Split this thought into smaller steps", Kind: "send"},
		},
	}.Validate())
	require.Error(t, PatchEvent{Kind: EventKindText, Op: PatchOpCreate}.Validate())
	require.Error(t, PatchEvent{}.Validate())
	require.Error(t, PatchEvent{Op: "bogus", Reply: "x"}.Validate())
	require.Error(t, PatchEvent{Op: PatchOpCreate}.Validate())
	require.Error(t, PatchEvent{Op: PatchOpMove, Payload: []byte("{nope")}.Validate())
	require.Error(t, PatchEvent{Reply: "x", Payload: []byte(`{}`)}.Validate())
}

func TestPatchOpValid(t *testing.T) {
	for _, op := range []PatchOp{
		PatchOpCreate, PatchOpSplit, PatchOpMerge, PatchOpMove, PatchOpLink,
		PatchOpUpdate, PatchOpDelete, PatchOpBranch, PatchOpCluster, PatchOpSort,
	} {
		assert.True(t, op.Valid(), string(op))
	}
	assert.False(t, PatchOp("bogus").Valid())
}

func TestNormalizeProvider(t *testing.T) {
	p, err := NormalizeProvider("  OpenCode ")
	require.NoError(t, err)
	assert.Equal(t, ProviderOpenCode, p)
	p, err = NormalizeProvider("Antigravity")
	require.NoError(t, err)
	assert.Equal(t, ProviderAntigravity, p)
	p, err = NormalizeProvider("  Claude ")
	require.NoError(t, err)
	assert.Equal(t, ProviderClaude, p)
	_, err = NormalizeProvider("bogus")
	require.Error(t, err)
}

func TestSupportsAutoAccess(t *testing.T) {
	assert.True(t, SupportsAutoAccess(ProviderClaude))
	assert.True(t, SupportsAutoAccess(ProviderCursor))
	assert.True(t, SupportsAutoAccess(ProviderAntigravity))
	assert.False(t, SupportsAutoAccess(ProviderOpenCode))
	assert.False(t, SupportsAutoAccess(Provider("bogus")))
}
