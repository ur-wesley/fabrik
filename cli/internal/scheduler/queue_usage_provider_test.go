package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestQueueJobUsageRecordsEffectiveProviderNotUnknown(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cfg.ACP.DefaultProvider = canvasstore.ACPProviderClaude
	pc := cfg.ACP.Providers[canvasstore.ACPProviderClaude]
	pc.DefaultModel = "sonnet"
	cfg.ACP.Providers[canvasstore.ACPProviderClaude] = pc
	_, err = canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	q := NewSequentialQueue(nil, func(runCtx context.Context, _ canvasstore.QueueJob) (string, string, error) {
		ReportQueueTokens(runCtx, 7, 3)
		return "ok", "", nil
	})
	_, err = canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
		Kind: "build", Lane: "sequential", Status: "queued",
	})
	require.NoError(t, err)
	require.NoError(t, q.ProcessBoard(ctx, b.ID))

	got, err := canvasstore.QueryUsageInsights(ctx, time.Now().UTC().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, got.Models, 1)
	assert.Equal(t, canvasstore.ACPProviderClaude, got.Models[0].Provider)
	assert.Equal(t, "sonnet", got.Models[0].Model)
}
