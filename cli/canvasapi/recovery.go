package canvasapi

import (
	"context"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// interruptedRestartReason marks runtime rows orphaned by a crash/restart.
const interruptedRestartReason = "interrupted: app restarted"

// StartupRecoverySummary counts what ReconcileRuntimeOnStartup repaired.
type StartupRecoverySummary struct {
	FailedJobs      int `json:"failed_jobs"`
	CascadedJobs    int `json:"cascaded_jobs"`
	FailedDelegates int `json:"failed_delegates"`
	PausedSessions  int `json:"paused_sessions"`
}

// ReconcileRuntimeOnStartup sweeps ALL boards for orphaned running queue jobs
// and running delegated tasks left behind by a crash (SIGKILL / power loss),
// marks them failed("interrupted: app restarted"), cascades dependent queued
// jobs, and pauses affected origin sessions so restarts never fire unsolicited
// turns (E3). It finishes with PauseQueuedSessionsOnStartup.
func ReconcileRuntimeOnStartup() (StartupRecoverySummary, error) {
	ctx := background()
	var out StartupRecoverySummary
	paused := map[string]bool{}

	pauseOrigin := func(sessionID string) {
		sessionID = strings.TrimSpace(sessionID)
		if sessionID == "" || paused[sessionID] {
			return
		}
		paused[sessionID] = true
		if err := canvasstore.SetChatQueuePaused(ctx, sessionID, true); err == nil {
			out.PausedSessions++
		}
	}

	running, err := canvasstore.ListRunningQueueJobs(ctx)
	if err != nil {
		return out, err
	}
	failedIDs := map[string]bool{}
	for i := range running {
		job := running[i]
		if _, err = canvasstore.UpdateQueueJob(ctx, job.ID, canvasstore.QueueJobUpdate{
			Status:    canvasstore.QueueStatusFailed,
			ErrorText: interruptedRestartReason,
		}); err != nil {
			continue
		}
		out.FailedJobs++
		failedIDs[job.ID] = true
		pauseOrigin(job.OriginSessionID)
	}

	if len(failedIDs) > 0 {
		out.CascadedJobs = cascadeInterruptedDependents(ctx, failedIDs, pauseOrigin)
	}

	delegates, err := canvasstore.ListRunningDelegatedTasks(ctx)
	if err != nil {
		return out, err
	}
	for i := range delegates {
		if _, err := canvasstore.UpdateDelegatedTask(ctx, delegates[i].ID,
			canvasstore.DelegatedStatusFailed, "", interruptedRestartReason, 0); err != nil {
			continue
		}
		out.FailedDelegates++
		pauseOrigin(delegates[i].ParentSessionID)
	}

	// Sweep every session that still holds queued rows so nothing auto-fires
	// into a freshly opened window (spec R1.5).
	if _, serr := PauseQueuedSessionsOnStartup(); serr != nil {
		log.Printf("canvasapi: pause queued sessions on startup: %v", serr)
	}
	return out, nil
}

// cascadeInterruptedDependents transitively fails queued jobs depending on
// failedIDs and pauses their origin sessions.
func cascadeInterruptedDependents(
	ctx context.Context,
	failedIDs map[string]bool,
	pauseOrigin func(string),
) int {
	cascaded := 0
	changed := true
	for changed {
		changed = false
		boards := map[string]bool{}
		for id := range failedIDs {
			if job, err := canvasstore.GetQueueJob(ctx, id); err == nil {
				boards[job.BoardID] = true
			}
		}
		for boardID := range boards {
			jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
			if err != nil {
				continue
			}
			for i := range jobs {
				j := jobs[i]
				if j.Status != canvasstore.QueueStatusQueued || failedIDs[j.ID] {
					continue
				}
				blocked := false
				for _, dep := range j.DependsOnJobIDs {
					if failedIDs[dep] {
						blocked = true
						break
					}
				}
				if !blocked && failedIDs[j.DependsOnJobID] {
					blocked = true
				}
				if !blocked {
					continue
				}
				if _, err := canvasstore.UpdateQueueJob(ctx, j.ID, canvasstore.QueueJobUpdate{
					Status:    canvasstore.QueueStatusFailed,
					ErrorText: "blocked: dependency interrupted (app restarted)",
				}); err != nil {
					continue
				}
				failedIDs[j.ID] = true
				cascaded++
				changed = true
				pauseOrigin(j.OriginSessionID)
			}
		}
	}
	return cascaded
}
