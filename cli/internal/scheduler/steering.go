package scheduler

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SteerActiveJob delivers a mid-run supplement to a running job.
// When the job has a registered live handle it records a delivered supplement;
// otherwise it records a pending (queue_after) supplement so the next run picks it up.
func SteerActiveJob(ctx context.Context, jobID, text string) error {
	jobID = strings.TrimSpace(jobID)
	text = strings.TrimSpace(text)
	if jobID == "" {
		return fmt.Errorf("fabrik: job id is required")
	}
	if text == "" {
		return fmt.Errorf("fabrik: supplement text is required")
	}
	job, err := canvasstore.GetQueueJob(ctx, jobID)
	if err != nil {
		return err
	}
	_, active := defaultCoordinator.activeHandleFor(jobID)
	if !active && job.Status != canvasstore.QueueStatusRunning {
		// Queue-after: pending supplement for the next run.
		_, serr := canvasstore.CreateSupplement(ctx, jobID, job.SessionID, "", text)
		return serr
	}
	sup, serr := canvasstore.CreateSupplement(ctx, jobID, job.SessionID, "", text)
	if serr != nil {
		return serr
	}
	if active {
		//nolint:errcheck // supplement status is advisory.
		_ = canvasstore.MarkSupplement(ctx, sup.ID, "delivered")
	}
	return nil
}
