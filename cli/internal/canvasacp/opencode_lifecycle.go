package canvasacp

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func openCodeServerKey(workDir, cfgDir string) string {
	return workDir + "\x00" + cfgDir
}

func (a *OpenCodeAdapter) serverFor(
	ctx context.Context, cfgDir, workDir string, env []string,
) (*openCodeServerClient, error) {
	serverKey := openCodeServerKey(workDir, cfgDir)
	a.mu.Lock()
	srv := a.servers[serverKey]
	if srv == nil && workDir != "" {
		if legacy := a.servers[workDir]; legacy != nil && legacy.cmd == nil && legacy.alive() {
			srv = legacy
		}
	}
	if srv != nil && srv.alive() {
		a.mu.Unlock()
		return srv, nil
	}
	if srv != nil {
		delete(a.servers, serverKey)
	}
	a.mu.Unlock()

	mergedEnv := append(append([]string(nil), env...), a.opts.envSlice()...)
	started, err := startOpenCodeServer(ctx, a.binName(), cfgDir, workDir, mergedEnv)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	if existing := a.servers[serverKey]; existing != nil && existing.alive() {
		a.mu.Unlock()
		started.Close()
		return existing, nil
	}
	a.servers[serverKey] = started
	a.mu.Unlock()
	return started, nil
}

// Warmup pre-materializes runtime config and starts/reuses the managed
// opencode server for the target working directory so turn 1 has no cold start.
func (a *OpenCodeAdapter) Warmup(ctx context.Context, boardID, repoPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	useServe := a.useServe
	bin := a.binName()
	a.mu.Unlock()
	if !useServe {
		return nil
	}
	if _, err := a.runner.LookPath(bin); err != nil {
		return err
	}
	cfgDir, _, err := MaterializeRuntime(ctx, ProviderOpenCode, boardID, repoPath)
	if err != nil {
		return err
	}
	env := runtimeEnv(ProviderOpenCode, cfgDir)
	workDir := cfgDir
	if rp := strings.TrimSpace(repoPath); rp != "" {
		workDir = rp
	}
	_, err = a.serverFor(ctx, cfgDir, workDir, env)
	return err
}

func (a *OpenCodeAdapter) interactiveTarget(handle SessionHandle) (*openCodeServerClient, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		return nil, "", fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	psid := firstNonEmpty(handle.ProviderSessionID, stored.ProviderSessionID)
	if psid == "" {
		return nil, "", fmt.Errorf("fabrik: session %q has no active provider session", handle.ID)
	}
	workDir := a.sessionWork[handle.ID]
	srv := a.servers[workDir]
	if srv == nil || !srv.alive() {
		return nil, "", fmt.Errorf("fabrik: no live opencode server for session %q", handle.ID)
	}
	return srv, psid, nil
}

// ReplyQuestion submits the user's answers for a pending OpenCode form.
func (a *OpenCodeAdapter) ReplyQuestion(
	ctx context.Context, handle SessionHandle, formID string, answer map[string]any,
) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	return srv.replyForm(ctx, psid, strings.TrimSpace(formID), answer)
}

// RejectQuestion cancels/dismisses a pending OpenCode form.
func (a *OpenCodeAdapter) RejectQuestion(ctx context.Context, handle SessionHandle, formID string) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	return srv.cancelForm(ctx, psid, strings.TrimSpace(formID))
}

// ReplyPermission submits the user's decision (once|always|reject) for a pending permission prompt.
func (a *OpenCodeAdapter) ReplyPermission(
	ctx context.Context, handle SessionHandle, requestID, decision, message string,
) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	return srv.replyPermission(ctx, psid, strings.TrimSpace(requestID), strings.TrimSpace(decision), message)
}

// Close shuts down any managed `opencode serve` subprocesses.
func (a *OpenCodeAdapter) Close() {
	a.mu.Lock()
	srvs := make([]*openCodeServerClient, 0, len(a.servers))
	for k, srv := range a.servers {
		srvs = append(srvs, srv)
		delete(a.servers, k)
	}
	a.mu.Unlock()
	for _, srv := range srvs {
		srv.Close()
	}
}

// Interrupt aborts the in-flight turn without permanently cancelling the session.
func (a *OpenCodeAdapter) Interrupt(handle SessionHandle) error {
	a.mu.Lock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	if turn, ok := a.active[handle.ID]; ok && turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	psid := firstNonEmpty(stored.ProviderSessionID, handle.ProviderSessionID)
	srv := a.servers[a.sessionWork[handle.ID]]
	a.mu.Unlock()
	if srv != nil && psid != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		//nolint:errcheck,gosec // best effort: the turn is already stopped locally; teardown continues regardless.
		srv.interruptSession(ctx, psid)
	}
	return nil
}

// Cancel marks the session cancelled, aborts any running call, and stops later Sends.
func (a *OpenCodeAdapter) Cancel(handle SessionHandle) error {
	a.mu.Lock()
	stored, ok := a.sessions[handle.ID]
	if !ok {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: unknown session %q", handle.ID)
	}
	if a.cancelled[handle.ID] {
		a.mu.Unlock()
		return fmt.Errorf("fabrik: session %q already cancelled", handle.ID)
	}
	a.cancelled[handle.ID] = true
	if turn, ok := a.active[handle.ID]; ok && turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	psid := firstNonEmpty(stored.ProviderSessionID, handle.ProviderSessionID)
	srv := a.servers[a.sessionWork[handle.ID]]
	a.mu.Unlock()
	if srv != nil && psid != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			//nolint:errcheck,gosec // best effort: the session is marked cancelled locally; the server reaps idle sessions.
			srv.interruptSession(ctx, psid)
		}()
	}
	return nil
}

func (a *OpenCodeAdapter) runtimeFor(ctx context.Context, h SessionHandle) (dir string, env []string, err error) {
	profile := runtimeProfileFromHandle(h)
	key := profileKey(profile)
	a.mu.Lock()
	slot, ok := a.runtime[h.ID]
	a.mu.Unlock()
	if ok && slot.workspace == key {
		return slot.dir, slot.env, nil
	}
	dir, _, err = MaterializeRuntimeWithProfile(ctx, ProviderOpenCode, h.BoardID, h.RepoPath, profile)
	if err != nil {
		return "", nil, err
	}
	env = runtimeEnv(ProviderOpenCode, dir)
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: key}
	a.mu.Unlock()
	return dir, env, nil
}
