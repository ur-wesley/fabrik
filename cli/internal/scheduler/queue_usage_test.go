package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestSequentialQueueRecordsOneUsageEventPerJob(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	_, b := setupBoard(t, ctx)

	q := NewSequentialQueue(nil, func(runCtx context.Context, _ canvasstore.QueueJob) (string, string, error) {
		ReportQueueTokens(runCtx, 100, 10)
		return "ok", "", nil
	})
	for i := range 2 {
		_, err := canvasstore.CreateQueueJob(ctx, b.ID, canvasstore.QueueJobInput{
			Kind: "build", Lane: "sequential", Status: "queued", Provider: "claude", Model: "sonnet",
			StepIndex: i,
		})
		require.NoError(t, err)
	}
	require.NoError(t, q.ProcessBoard(ctx, b.ID))

	got, err := canvasstore.QueryUsageInsights(ctx, time.Now().UTC().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, got.Sources, 1)
	assert.Equal(t, canvasstore.TokenUsageSourceQueue, got.Sources[0].Source)
	assert.Equal(t, 2, got.Sources[0].Events, "one event per finished job")
	assert.Equal(t, 200, got.Sources[0].TokensIn)
	assert.Equal(t, 20, got.Sources[0].TokensOut)
}
