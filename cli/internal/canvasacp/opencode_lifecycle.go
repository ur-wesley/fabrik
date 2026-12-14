package canvasacp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxOpenCodeServers   = 3
	openCodeIdleTTL      = 10 * time.Minute
	openCodeReapInterval = 1 * time.Minute
)

func openCodeServerKey(workDir, cfgDir string) string {
	return workDir + "\x00" + cfgDir
}

func (a *OpenCodeAdapter) startReaperLocked() {
	if a.reaperTimer {
		return
	}
	if a.stopReaper == nil {
		a.stopReaper = make(chan struct{})
	}
	stop := a.stopReaper
	a.reaperTimer = true
	go func() {
		ticker := time.NewTicker(openCodeReapInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				a.reapIdleServers(openCodeIdleTTL)
			}
		}
	}()
}

func (a *OpenCodeAdapter) reapIdleServers(ttl time.Duration) {
	now := time.Now()
	a.mu.Lock()
	toClose := a.collectIdleLocked(now, ttl)
	a.mu.Unlock()
	for _, srv := range toClose {
		srv.Close()
	}
}

func (a *OpenCodeAdapter) collectIdleLocked(now time.Time, ttl time.Duration) []*openCodeServerClient {
	var toClose []*openCodeServerClient
	for k, srv := range a.servers {
		if srv == nil || !srv.alive() {
			delete(a.servers, k)
			continue
		}
		lastUsed, idle := srv.idleInfo()
		if idle && now.Sub(lastUsed) > ttl {
			delete(a.servers, k)
			toClose = append(toClose, srv)
		}
	}
	return toClose
}

func (a *OpenCodeAdapter) collectLRUEvictionsLocked(limit int) []*openCodeServerClient {
	var toClose []*openCodeServerClient
	for len(a.servers) >= limit {
		var oldestKey string
		var oldestSrv *openCodeServerClient
		var oldestAt time.Time
		for k, srv := range a.servers {
			if srv == nil || !srv.alive() {
				oldestKey = k
				oldestSrv = srv
				break
			}
			lastUsed, idle := srv.idleInfo()
			if !idle {
				continue
			}
			if oldestSrv == nil || lastUsed.Before(oldestAt) {
				oldestKey = k
				oldestSrv = srv
				oldestAt = lastUsed
			}
		}
		if oldestKey == "" {
			break
		}
		delete(a.servers, oldestKey)
		if oldestSrv != nil {
			toClose = append(toClose, oldestSrv)
		}
	}
	return toClose
}

func (a *OpenCodeAdapter) serverFor(
	ctx context.Context, cfgDir, workDir string, env []string,
) (*openCodeServerClient, error) {
	serverKey := openCodeServerKey(workDir, cfgDir)
	now := time.Now()
	a.mu.Lock()
	expired := a.collectIdleLocked(now, openCodeIdleTTL)
	srv := a.servers[serverKey]
	if srv == nil && workDir != "" {
		if legacy := a.servers[workDir]; legacy != nil && legacy.cmd == nil && legacy.alive() {
			srv = legacy
		}
	}
	if srv != nil && srv.alive() {
		srv.touch()
		a.mu.Unlock()
		for _, dead := range expired {
			dead.Close()
		}
		return srv, nil
	}
	if srv != nil {
		delete(a.servers, serverKey)
	}
	a.mu.Unlock()
	for _, dead := range expired {
		dead.Close()
	}

	opts := a.optionsSnapshot()
	mergedEnv := append(append([]string(nil), env...), opts.envSlice()...)
	started, err := startOpenCodeServer(ctx, opts.binaryName("opencode"), cfgDir, workDir, mergedEnv)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	if existing := a.servers[serverKey]; existing != nil && existing.alive() {
		existing.touch()
		a.mu.Unlock()
		started.Close()
		return existing, nil
	}
	evicted := a.collectLRUEvictionsLocked(maxOpenCodeServers)
	started.touch()
	a.servers[serverKey] = started
	a.startReaperLocked()
	a.mu.Unlock()
	for _, old := range evicted {
		old.Close()
	}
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
	bin := a.opts.binaryName("opencode")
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
	env := runtimeEnvFor(ProviderOpenCode, cfgDir, repoPath)
	workDir := cfgDir
	if rp := strings.TrimSpace(repoPath); rp != "" {
		workDir = rp
	}
	_, err = a.serverFor(ctx, cfgDir, workDir, env)
	return err
}

// WarmupSession primes the warm path for one existing chat session: it
// materializes the turn-independent runtime and starts/reuses the managed
// opencode server for the session's repo, so the next Send hits a warm server
// even when the shared daemon rebinds the MCP session per turn. Call it while
// the session is idle — an active turn already owns its daemon binding.
func (a *OpenCodeAdapter) WarmupSession(ctx context.Context, handle SessionHandle) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	useServe := a.useServe
	bin := a.opts.binaryName("opencode")
	a.mu.Unlock()
	if !useServe {
		return nil
	}
	if _, err := a.runner.LookPath(bin); err != nil {
		return err
	}
	cfgDir, env, _, err := a.runtimeFor(ctx, handle)
	if err != nil {
		return err
	}
	workDir := cfgDir
	if rp := strings.TrimSpace(handle.RepoPath); rp != "" {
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
	psid := firstNonEmpty(a.turnProvider[handle.ID], handle.ProviderSessionID, stored.ProviderSessionID)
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

// resetIdleTurn gives the active turn a fresh idle window. Call it after a
// user reply so the agent has the full window to respond.
func (a *OpenCodeAdapter) resetIdleTurn(handle SessionHandle) {
	a.mu.Lock()
	turn := a.active[handle.ID]
	a.mu.Unlock()
	if turn != nil {
		resetIdleFunc(turn.resetIdle)
	}
}

// ReplyQuestion submits the user's answers for a pending OpenCode form.
func (a *OpenCodeAdapter) ReplyQuestion(
	ctx context.Context, handle SessionHandle, formID string, answer map[string]any,
) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	if err := srv.replyForm(ctx, psid, strings.TrimSpace(formID), answer); err != nil {
		return err
	}
	a.resetIdleTurn(handle)
	return nil
}

// RejectQuestion cancels/dismisses a pending OpenCode form.
func (a *OpenCodeAdapter) RejectQuestion(ctx context.Context, handle SessionHandle, formID string) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	if err := srv.cancelForm(ctx, psid, strings.TrimSpace(formID)); err != nil {
		return err
	}
	a.resetIdleTurn(handle)
	return nil
}

// ReplyPermission submits the user's decision (once|always|reject) for a pending permission prompt.
func (a *OpenCodeAdapter) ReplyPermission(
	ctx context.Context, handle SessionHandle, requestID, decision, message string,
) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	if err := srv.replyPermission(
		ctx, psid, strings.TrimSpace(requestID), strings.TrimSpace(decision), message,
	); err != nil {
		return err
	}
	a.resetIdleTurn(handle)
	return nil
}

// Close shuts down any managed `opencode serve` subprocesses.
func (a *OpenCodeAdapter) Close() {
	a.mu.Lock()
	if a.stopReaper != nil {
		close(a.stopReaper)
		a.stopReaper = nil
	}
	a.reaperTimer = false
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

// CloseWorkDir shuts down any managed `opencode serve` subprocess bound to workDir (e.g. finished worktrees).
func (a *OpenCodeAdapter) CloseWorkDir(workDir string) {
	clean := filepath.Clean(strings.TrimSpace(workDir))
	if clean == "" || clean == "." {
		return
	}
	a.mu.Lock()
	var srvs []*openCodeServerClient
	for k, srv := range a.servers {
		prefixMatch := strings.HasPrefix(k, workDir+"\x00") ||
			strings.HasPrefix(k, clean+"\x00") || k == workDir || k == clean
		dirMatch := srv != nil && filepath.Clean(strings.TrimSpace(srv.workDir)) == clean
		if prefixMatch || dirMatch {
			delete(a.servers, k)
			if srv != nil {
				srvs = append(srvs, srv)
			}
		}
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
	// A restricted turn runs its own provider session on its own isolated
	// server; interrupt that one, not the regular session's.
	psid := firstNonEmpty(a.turnProvider[handle.ID], stored.ProviderSessionID, handle.ProviderSessionID)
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
	turn, hasActive := a.active[handle.ID]
	if hasActive && turn != nil && turn.cancel != nil {
		turn.cancel()
	}
	psid := firstNonEmpty(a.turnProvider[handle.ID], stored.ProviderSessionID, handle.ProviderSessionID)
	srv := a.servers[a.sessionWork[handle.ID]]
	delete(a.sessions, handle.ID)
	delete(a.runtime, handle.ID)
	delete(a.sessionWork, handle.ID)
	delete(a.sessionState, handle.ID)
	delete(a.turnProvider, handle.ID)
	if !hasActive {
		delete(a.cancelled, handle.ID)
	}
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

// Compact summarizes the provider-native session via POST
// /api/session/<providerSessionID>/summarize on the live opencode serve
// client. It reports an error when there is no live server session, so the
// caller can fall back to a transcript replay.
func (a *OpenCodeAdapter) Compact(ctx context.Context, handle SessionHandle) error {
	srv, psid, err := a.interactiveTarget(handle)
	if err != nil {
		return err
	}
	return srv.summarizeSession(ctx, psid)
}

// CompactWithInstructions compacts the native session with free-form
// instructions. An empty instruction set uses the summarize endpoint; a
// non-empty one sends the provider's /compact slash command on the live
// session via Send and drains the stream.
func (a *OpenCodeAdapter) CompactWithInstructions(
	ctx context.Context, handle SessionHandle, instructions string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	instr := strings.TrimSpace(instructions)
	if instr == "" {
		return a.Compact(ctx, handle)
	}
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch, err := a.Send(cctx, handle, "/compact "+instr)
	if err != nil {
		return err
	}
	for ev := range ch {
		if ev.Kind == EventKindError {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = "opencode compact failed"
			}
			cancel()
			for range ch {
			}
			return fmt.Errorf("fabrik: opencode compact: %s", detail)
		}
		if err := ctx.Err(); err != nil {
			cancel()
			for range ch {
			}
			return err
		}
	}
	return nil
}

func (a *OpenCodeAdapter) runtimeFor(
	ctx context.Context, h SessionHandle,
) (dir string, env []string, warmShared bool, err error) {
	profile := runtimeProfileFromHandle(h)
	if warmDir, warmEnv, ok := a.rebindRuntimeFor(ctx, h, profile); ok {
		return warmDir, warmEnv, true, nil
	}
	dir, env, err = a.materializeRuntime(ctx, h, profile)
	return dir, env, false, err
}

// rebindRuntimeFor keeps one materialized runtime and one MCP daemon session
// per chat thread: it materializes the turn-independent base profile, then
// moves the live daemon session to this turn before dispatch. It reports
// ok=false without error whenever the rebind cannot be guaranteed — isolated
// tests, a missing or older daemon, an unknown session — so the caller keeps
// the strictly turn-pinned runtime.
func (a *OpenCodeAdapter) rebindRuntimeFor(
	ctx context.Context, h SessionHandle, profile RuntimeProfile,
) (dir string, env []string, ok bool) {
	if !profileTurnRebindEligible(profile) {
		return "", nil, false
	}
	info, live := daemonTurnRebindInfo(h.RepoPath)
	if !live || !canvasDaemonServesTurn(info, profile.turnPolicy()) {
		return "", nil, false
	}
	// The runtime must not carry the turn: the daemon session does. Clear the
	// policy before building the base profile so every turn of the thread
	// materializes the same config and hits the same warm server.
	base := h
	base.TurnPolicy = TurnPolicyRegular
	stable := runtimeProfileFromHandle(base)
	stable.DaemonTurnRebind = true
	session, registered := canvasDaemonSession(strings.TrimSpace(h.RepoPath), stable, info)
	if !registered {
		return "", nil, false
	}
	if !rebindDaemonSessionTurn(ctx, h.RepoPath, profile, session, info) {
		return "", nil, false
	}
	dir, env, err := a.materializeRuntime(ctx, h, stable)
	if err != nil {
		return "", nil, false
	}
	return dir, env, true
}

// materializeRuntime writes (or reuses) the provider runtime of profile for
// this handle. The per-session slot keeps the turn-independent profile from
// being re-materialized on every turn.
func (a *OpenCodeAdapter) materializeRuntime(
	ctx context.Context, h SessionHandle, profile RuntimeProfile,
) (dir string, env []string, err error) {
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
	env = runtimeEnvFor(ProviderOpenCode, dir, h.RepoPath, profile)
	a.mu.Lock()
	a.runtime[h.ID] = runtimeSlot{dir: dir, env: env, workspace: key}
	a.mu.Unlock()
	return dir, env, nil
}
