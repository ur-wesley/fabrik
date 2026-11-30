package launcher

import (
	"context"
	"runtime"
	"sync"
)

// ExecuteStack runs an ordered sequence of StackSteps under a shared cancellable context.
func (m *Manager) ExecuteStack(parentCtx context.Context, plan StackExecutionPlan) ([]LaunchResult, error) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	if plan.StackID != "" {
		m.mu.Lock()
		if prev, ok := m.stackCancel[plan.StackID]; ok && prev != nil {
			prev()
		}
		m.stackCancel[plan.StackID] = cancel
		m.mu.Unlock()
	}

	results := make([]LaunchResult, 0, len(plan.Steps))
	var firstErr error

	var wg sync.WaitGroup
	for _, step := range plan.Steps {
		if ctx.Err() != nil {
			break
		}
		req := applyOSOverride(step.Request, step.OSOverrides)
		req.Variables = mergeVarsMap(plan.Variables, req.Variables)
		if len(req.Secrets) == 0 {
			req.Secrets = plan.Secrets
		}
		if len(req.ExtraPaths) == 0 {
			req.ExtraPaths = plan.ExtraPaths
		}
		if req.RepoPath == "" {
			req.RepoPath = plan.RepoPath
		}
		req.StackID = plan.StackID
		req.ActionID = step.ID
		req.ActionName = step.Name
		req.RunID = plan.RunID

		stepDoneCh := make(chan ActionStateEvent, 1)
		hooks := LaunchHooks{
			BrowserOpen: plan.BrowserOpen,
			OnLog:       plan.OnLog,
			OnState: func(ev ActionStateEvent) {
				if ev.Status == "completed" || ev.Status == "failed" || ev.Status == "cancelled" {
					select {
					case stepDoneCh <- ev:
					default:
					}
					if plan.OnStepDone != nil {
						plan.OnStepDone(step, plan.RunID, ev.ExitCode, ev.Error)
					}
				}
			},
		}

		res, err := m.LaunchSingle(ctx, req, hooks)
		results = append(results, res)

		if plan.OnStepStart != nil {
			plan.OnStepStart(step, plan.RunID, res.PID)
		}

		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if plan.OnStepDone != nil {
				code := -1
				plan.OnStepDone(step, plan.RunID, &code, err.Error())
			}
			continue
		}

		// For non-process actions (open dir/file/url/delay) or untracked detached launches, mark complete immediately.
		isProcessKind := req.Kind == KindBinary || req.Kind == KindCLI || req.Kind == KindCommand || req.Kind == KindTool || req.Kind == ""
		if !isProcessKind || (req.Detached && !req.TrackProcess) {
			if plan.OnStepDone != nil {
				code := 0
				plan.OnStepDone(step, plan.RunID, &code, "")
			}
			continue
		}

		// Wait in background or inline depending on whether caller wants sequential wait;
		// for non-detached actions in a stack, wait only for short-lived commands if needed?
		// Wait: non-detached long-running servers (like `bun run dev`) would block subsequent steps if we blocked forever!
		// Instead, monitor completion asynchronously while proceeding to the next step unless it's a Delay.
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-ctx.Done():
			case <-stepDoneCh:
			}
		}()
	}

	go func() {
		wg.Wait()
		cancel()
		if plan.StackID != "" {
			m.mu.Lock()
			delete(m.stackCancel, plan.StackID)
			m.mu.Unlock()
		}
	}()

	return results, firstErr
}

func applyOSOverride(base LaunchRequest, overrides map[string]LaunchRequest) LaunchRequest {
	if len(overrides) == 0 {
		return base
	}
	osKey := runtime.GOOS
	if osKey == "darwin" {
		if ov, ok := overrides["macos"]; ok {
			return mergeLaunchRequest(base, ov)
		}
	}
	if ov, ok := overrides[osKey]; ok {
		return mergeLaunchRequest(base, ov)
	}
	return base
}

func mergeLaunchRequest(base, ov LaunchRequest) LaunchRequest {
	out := base
	if ov.Kind != "" {
		out.Kind = ov.Kind
	}
	if ov.Target != "" {
		out.Target = ov.Target
	}
	if len(ov.Args) > 0 {
		out.Args = ov.Args
	}
	if ov.RawArgs != "" {
		out.RawArgs = ov.RawArgs
	}
	if ov.WorkingDir != "" {
		out.WorkingDir = ov.WorkingDir
	}
	if ov.TimeoutSecs > 0 {
		out.TimeoutSecs = ov.TimeoutSecs
	}
	return out
}

func mergeVarsMap(base, extra map[string]string) map[string]string {
	if len(base) == 0 {
		return extra
	}
	if len(extra) == 0 {
		return base
	}
	out := make(map[string]string, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
