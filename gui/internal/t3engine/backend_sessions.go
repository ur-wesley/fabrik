package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// shellSnapshot subscribes to orchestration.subscribeShell long enough to read
// its initial snapshot item, then cancels the subscription.
func (b *Backend) shellSnapshot(ctx context.Context) (*ShellSnapshot, error) {
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var snap *ShellSnapshot
	err := b.rpcSubscribe(subCtx, MethodOrchestrationSubscribeShell, map[string]any{},
		func(raw json.RawMessage) error {
			var item ShellStreamItem
			if err := json.Unmarshal(raw, &item); err != nil {
				return err
			}
			if item.Kind == "snapshot" && item.Snapshot != nil {
				copySnap := *item.Snapshot
				snap = &copySnap
				return errStreamComplete
			}
			return nil
		})
	if snap != nil {
		return snap, nil
	}
	if err == nil || errors.Is(err, errStreamComplete) || errors.Is(err, context.Canceled) {
		if snap != nil {
			return snap, nil
		}
		return nil, errors.New("t3engine: subscribeShell ended without a snapshot")
	}
	return nil, err
}

var errStreamComplete = errors.New("t3engine: stream complete")

// archivedShellSnapshot best-effort fetches the explicit archived-shell
// snapshot. Older t3 engines may not expose it; callers treat errors as "no
// archived snapshot".
func (b *Backend) archivedShellSnapshot(ctx context.Context) (*ShellSnapshot, error) {
	var out struct {
		ShellSnapshot
		Snapshot *ShellSnapshot `json:"snapshot,omitempty"`
	}
	if err := b.rpcCall(ctx, MethodOrchestrationGetArchivedShellSnapshot, map[string]any{}, &out); err != nil {
		return nil, err
	}
	if out.Snapshot != nil && (len(out.Snapshot.Threads) > 0 || len(out.Snapshot.ArchivedThreads) > 0) {
		return out.Snapshot, nil
	}
	snap := out.ShellSnapshot
	return &snap, nil
}

// lookupThreadShell best-effort resolves one thread shell from the active
// shell snapshot, falling back to the archived shell snapshot.
func (b *Backend) lookupThreadShell(ctx context.Context, threadID string) *ThreadShell {
	if snap, err := b.shellSnapshot(ctx); err == nil {
		if t := findThreadInSnapshot(snap, threadID); t != nil {
			return t
		}
	}
	if snap, err := b.archivedShellSnapshot(ctx); err == nil {
		if t := findThreadInSnapshot(snap, threadID); t != nil {
			return t
		}
	}
	return nil
}

func findThreadInSnapshot(snap *ShellSnapshot, threadID string) *ThreadShell {
	if snap == nil {
		return nil
	}
	for i := range snap.Threads {
		if snap.Threads[i].ID == threadID {
			return &snap.Threads[i]
		}
	}
	for i := range snap.ArchivedThreads {
		if snap.ArchivedThreads[i].ID == threadID {
			return &snap.ArchivedThreads[i]
		}
	}
	return nil
}

func (b *Backend) getThreadProjection(ctx context.Context, threadID string) (ThreadProjection, error) {
	var proj ThreadProjection
	err := b.rpcCall(ctx, MethodOrchestrationGetThreadProjection,
		map[string]any{"threadId": threadID}, &proj)
	return proj, err
}

// ListSessions returns the t3 threads of the repo's project (or the scratch
// project when repoPath is empty), overlaid with Fabrik metadata.
func (b *Backend) ListSessions(
	ctx context.Context,
	boardID, repoPath string,
) ([]canvasapi.ACPSession, error) {
	repo := strings.TrimSpace(repoPath)
	board := strings.TrimSpace(boardID)
	if repo == "" && board != "" && b.cfg.ResolveBoardRepo != nil {
		if resolved, err := b.cfg.ResolveBoardRepo(board); err == nil {
			repo = strings.TrimSpace(resolved)
		}
	}
	snap, err := b.shellSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	projectIDs := map[string]bool{}
	if repo == "" {
		if id, err := b.ensureScratchProject(ctx); err == nil && id != "" {
			projectIDs[id] = true
		}
	} else {
		for _, p := range snap.Projects {
			if sameRepoPath(p.WorkspaceRoot, repo) {
				projectIDs[p.ID] = true
			}
		}
	}
	all := make([]ThreadShell, 0, len(snap.Threads)+len(snap.ArchivedThreads))
	seenThread := make(map[string]bool, len(snap.Threads)+len(snap.ArchivedThreads))
	appendThread := func(t ThreadShell) {
		id := strings.TrimSpace(t.ID)
		if id == "" || seenThread[id] {
			return
		}
		seenThread[id] = true
		all = append(all, t)
	}
	for _, t := range snap.Threads {
		appendThread(t)
	}
	for _, t := range snap.ArchivedThreads {
		appendThread(t)
	}
	// Explicitly archived threads may be omitted from the active shell
	// snapshot; merge them best-effort. Active entries win on duplicate IDs.
	if archivedSnap, aerr := b.archivedShellSnapshot(ctx); aerr == nil && archivedSnap != nil {
		for _, t := range archivedSnap.Threads {
			appendThread(t)
		}
		for _, t := range archivedSnap.ArchivedThreads {
			appendThread(t)
		}
		for _, p := range archivedSnap.Projects {
			known := false
			for _, existing := range snap.Projects {
				if existing.ID == p.ID {
					known = true
					break
				}
			}
			if !known {
				snap.Projects = append(snap.Projects, p)
			}
		}
	}
	// Recompute project ids for a repo after merging archived projects so
	// archived-only threads under a known project are included.
	if repo != "" {
		for _, p := range snap.Projects {
			if sameRepoPath(p.WorkspaceRoot, repo) {
				projectIDs[p.ID] = true
			}
		}
	}
	out := make([]canvasapi.ACPSession, 0)
	repoKey := normalizeRepoKey(repo)
	for _, t := range all {
		if strings.TrimSpace(t.ID) == "" {
			continue
		}
		meta, merr := b.getMeta(t.ID)
		if merr != nil {
			return nil, merr
		}
		include := projectIDs[t.ProjectID]
		if !include && repoKey != "" && meta != nil && normalizeRepoKey(meta.RepoPath) == repoKey {
			include = true
		}
		if !include {
			continue
		}
		sess := MapThreadToSession(t, meta)
		if board != "" && strings.TrimSpace(sess.BoardID) == "" {
			sess.BoardID = board
		}
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetSession returns one thread overlaid with Fabrik metadata.
func (b *Backend) GetSession(ctx context.Context, threadID string) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	var shell ThreadShell
	proj, err := b.getThreadProjection(ctx, tid)
	if err == nil && strings.TrimSpace(proj.Thread.ID) != "" {
		shell = proj.Thread
	} else {
		var snap *ShellSnapshot
		if snap, err = b.shellSnapshot(ctx); err == nil {
			if t := findThreadInSnapshot(snap, tid); t != nil {
				shell = *t
				err = nil
			}
		}
		if strings.TrimSpace(shell.ID) == "" {
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("t3engine: thread %q not found", tid)
		}
	}
	meta, merr := b.getMeta(tid)
	if merr != nil {
		return nil, merr
	}
	sess := MapThreadToSession(shell, meta)
	return &sess, nil
}

func sessionContextFromMeta(meta *ThreadMeta) (boardID, repoPath string) {
	if meta == nil {
		return "", ""
	}
	return strings.TrimSpace(meta.BoardID), strings.TrimSpace(meta.RepoPath)
}

func (b *Backend) sessionContext(
	ctx context.Context,
	threadID string,
) (boardID, repoPath, title, provider string) {
	meta, _ := b.getMeta(threadID)
	boardID, repoPath = sessionContextFromMeta(meta)
	if sess, err := b.GetSession(ctx, threadID); err == nil && sess != nil {
		if strings.TrimSpace(sess.BoardID) != "" {
			boardID = strings.TrimSpace(sess.BoardID)
		}
		title = strings.TrimSpace(sess.Title)
		provider = strings.TrimSpace(sess.Provider)
	}
	if repoPath == "" && boardID != "" && b.cfg.ResolveBoardRepo != nil {
		if resolved, err := b.cfg.ResolveBoardRepo(boardID); err == nil {
			repoPath = strings.TrimSpace(resolved)
		}
	}
	return boardID, repoPath, title, provider
}

// StartSession creates a t3 thread with a Fabrik metadata overlay, optionally
// syncing linked issues from toolsConfigJSON.
func (b *Backend) StartSession(
	ctx context.Context,
	in StartSessionInput,
) (*canvasapi.ACPSession, error) {
	repo := strings.TrimSpace(in.RepoPath)
	board := strings.TrimSpace(in.BoardID)
	if repo == "" && board != "" && b.cfg.ResolveBoardRepo != nil {
		if resolved, err := b.cfg.ResolveBoardRepo(board); err == nil {
			repo = strings.TrimSpace(resolved)
		}
	}
	projectID, err := b.EnsureProject(ctx, repo)
	if err != nil {
		return nil, err
	}
	selection, provider, err := b.resolveModelSelection(ctx, in.Provider, in.Model)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "New chat"
	}
	scopeJSON, err := normalizeJSONDocument(in.ScopeJSON, DefaultRepoJSON)
	if err != nil {
		return nil, fmt.Errorf("t3engine: invalid scope json: %w", err)
	}
	toolsJSON, err := normalizeJSONDocument(in.ToolsConfigJSON, DefaultRepoJSON)
	if err != nil {
		return nil, fmt.Errorf("t3engine: invalid tools config json: %w", err)
	}
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = DefaultAgent
	}
	thinking := strings.TrimSpace(in.ThinkingLevel)
	if thinking == "" {
		thinking = DefaultThinkingLevel
	}
	access := strings.TrimSpace(in.AccessMode)
	if access == "" {
		access = DefaultAccessMode
	}
	runtimeMode := MapRuntimeMode(access)
	interactionMode := MapInteractionMode(agent)

	threadID := uuid.NewString()
	commandID := uuid.NewString()
	cmd := map[string]any{
		"type":            "thread.create",
		"commandId":       commandID,
		"threadId":        threadID,
		"projectId":       projectID,
		"title":           title,
		"modelSelection":  selection,
		"runtimeMode":     runtimeMode,
		"interactionMode": interactionMode,
		"branch":          nil,
		"worktreePath":    nil,
		"createdBy":       "user",
		"creationSource":  "web",
	}
	if err := b.dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	meta := ThreadMeta{
		T3ThreadID:      threadID,
		T3ProjectID:     projectID,
		BoardID:         board,
		RepoPath:        repo,
		ScopeJSON:       scopeJSON,
		ToolsConfigJSON: toolsJSON,
		FlowJSON:        DefaultRepoJSON,
		Agent:           agent,
		ThinkingLevel:   thinking,
		AccessMode:      access,
		UpdatedAt:       metaNow(),
	}
	meta = normalizeThreadMeta(meta)
	if b.cfg.Meta != nil {
		if err := b.cfg.Meta.Upsert(meta); err != nil {
			return nil, err
		}
		if err := b.cfg.Meta.UpdateToolsConfig(threadID, repo, toolsJSON); err != nil {
			return nil, err
		}
	}
	var sess *canvasapi.ACPSession
	if existing, err := b.GetSession(ctx, threadID); err == nil && existing != nil {
		sess = existing
	} else {
		instance := strings.TrimSpace(selection.InstanceID)
		if instance == "" {
			instance = NormalizeToT3Provider(provider.Driver)
		}
		now := metaNow()
		shell := ThreadShell{
			ID:                 threadID,
			ProjectID:          projectID,
			Title:              title,
			ProviderInstanceID: instance,
			ModelSelection:     selection,
			RuntimeMode:        runtimeMode,
			InteractionMode:    interactionMode,
			Status:             "idle",
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		metaCopy := meta
		mapped := MapThreadToSession(shell, &metaCopy)
		sess = &mapped
	}
	b.emit(EventChatSessionCreated, ChatSessionCreatedEvent{
		SessionID: sess.ID,
		BoardID:   sess.BoardID,
		RepoPath:  repo,
		Title:     sess.Title,
		Provider:  sess.Provider,
	})
	return sess, nil
}

func (b *Backend) refreshSession(
	ctx context.Context,
	threadID string,
	fallback *canvasapi.ACPSession,
) (*canvasapi.ACPSession, error) {
	sess, err := b.GetSession(ctx, threadID)
	if err == nil && sess != nil {
		return sess, nil
	}
	if fallback != nil {
		copySess := *fallback
		return &copySess, nil
	}
	return nil, err
}

// Rename updates a thread's title.
func (b *Backend) Rename(ctx context.Context, threadID, title string) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	trimmed := strings.TrimSpace(title)
	if tid == "" || trimmed == "" {
		return nil, errors.New("t3engine: thread id and title are required")
	}
	prev, _ := b.GetSession(ctx, tid)
	if err := b.dispatch(ctx, map[string]any{
		"type":      "thread.metadata.update",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"title":     trimmed,
	}); err != nil {
		return nil, err
	}
	if prev != nil {
		prev.Title = trimmed
	}
	return b.refreshSession(ctx, tid, prev)
}

// Archive archives or unarchives a thread. Unarchiving also unsettles a
// settled thread (t3 settled threads map to Fabrik Archived).
func (b *Backend) Archive(
	ctx context.Context,
	threadID string,
	archived bool,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	prev, _ := b.GetSession(ctx, tid)
	if archived {
		if err := b.dispatch(ctx, map[string]any{
			"type":      "thread.archive",
			"commandId": uuid.NewString(),
			"threadId":  tid,
		}); err != nil {
			return nil, err
		}
	} else {
		shell := b.lookupThreadShell(ctx, tid)
		needUnarchive := shell == nil || strings.TrimSpace(shell.ArchivedAt) != ""
		if needUnarchive {
			if err := b.dispatch(ctx, map[string]any{
				"type":      "thread.unarchive",
				"commandId": uuid.NewString(),
				"threadId":  tid,
			}); err != nil {
				return nil, err
			}
		}
		needUnsettle := shell != nil &&
			!strings.EqualFold(strings.TrimSpace(shell.SettledOverride), "active") &&
			(strings.TrimSpace(shell.SettledAt) != "" ||
				strings.EqualFold(strings.TrimSpace(shell.SettledOverride), "settled"))
		if needUnsettle {
			if err := b.dispatch(ctx, map[string]any{
				"type":      "thread.unsettle",
				"commandId": uuid.NewString(),
				"threadId":  tid,
				"reason":    "user",
			}); err != nil {
				return nil, err
			}
		}
	}
	if prev != nil {
		if archived {
			if prev.ArchivedAt == "" {
				prev.ArchivedAt = metaNow()
			}
		} else {
			prev.ArchivedAt = ""
		}
	}
	return b.refreshSession(ctx, tid, prev)
}

// Delete removes a thread and its Fabrik metadata overlay.
func (b *Backend) Delete(ctx context.Context, threadID string) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":      "thread.delete",
		"commandId": uuid.NewString(),
		"threadId":  tid,
	}); err != nil {
		return err
	}
	if b.cfg.Meta != nil {
		if err := b.cfg.Meta.Delete(tid); err != nil {
			return err
		}
	}
	return nil
}

// CloseSession deletes a thread (the session-level "close" operation) and
// returns the last known session snapshot. (Backend.Close closes the engine.)
func (b *Backend) CloseSession(ctx context.Context, threadID string) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	prev, _ := b.GetSession(ctx, tid)
	if err := b.Delete(ctx, tid); err != nil {
		return nil, err
	}
	return prev, nil
}

// SetThinking persists the Fabrik thinking-level overlay for a thread.
func (b *Backend) SetThinking(
	ctx context.Context,
	threadID, thinkingLevel string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	level := strings.TrimSpace(thinkingLevel)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	if level == "" {
		level = DefaultThinkingLevel
	}
	if _, err := b.updateMeta(tid, func(m *ThreadMeta) { m.ThinkingLevel = level }); err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	if prev != nil {
		prev.ThinkingLevel = level
	}
	return b.refreshSession(ctx, tid, prev)
}

// SetAgent updates a thread's Fabrik agent and t3 interaction mode.
func (b *Backend) SetAgent(
	ctx context.Context,
	threadID, agent string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	name := strings.TrimSpace(agent)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	if name == "" {
		name = DefaultAgent
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":            "thread.interaction-mode.set",
		"commandId":       uuid.NewString(),
		"threadId":        tid,
		"interactionMode": MapInteractionMode(name),
	}); err != nil {
		return nil, err
	}
	if _, err := b.updateMeta(tid, func(m *ThreadMeta) { m.Agent = name }); err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	if prev != nil {
		prev.Agent = MapAgentFromInteractionMode(MapInteractionMode(name), name)
	}
	return b.refreshSession(ctx, tid, prev)
}

// SetAccessMode updates a thread's Fabrik access mode and t3 runtime mode.
func (b *Backend) SetAccessMode(
	ctx context.Context,
	threadID, accessMode string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	mode := strings.TrimSpace(accessMode)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	if mode == "" {
		mode = DefaultAccessMode
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":        "thread.runtime-mode.set",
		"commandId":   uuid.NewString(),
		"threadId":    tid,
		"runtimeMode": MapRuntimeMode(mode),
	}); err != nil {
		return nil, err
	}
	if _, err := b.updateMeta(tid, func(m *ThreadMeta) { m.AccessMode = mode }); err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	if prev != nil {
		prev.AccessMode = MapAccessMode(MapRuntimeMode(mode))
	}
	return b.refreshSession(ctx, tid, prev)
}

// SetModel changes a thread's provider/model, using provider.switch when the
// provider changes and thread.model-selection.set otherwise.
func (b *Backend) SetModel(
	ctx context.Context,
	threadID, provider, model string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	prev, err := b.GetSession(ctx, tid)
	if err != nil {
		return nil, err
	}
	prov := strings.TrimSpace(provider)
	if prov == "" {
		prov = prev.Provider
	}
	mod := strings.TrimSpace(model)
	if mod == "" {
		mod = prev.Model
	}
	selection, p, err := b.resolveModelSelection(ctx, prov, mod)
	if err != nil {
		return nil, err
	}
	currentProvider := NormalizeToT3Provider(prev.Provider)
	targetProvider := selection.InstanceID
	if targetProvider == "" {
		targetProvider = NormalizeToT3Provider(p.Driver)
	}
	typ := "thread.model-selection.set"
	if !strings.EqualFold(currentProvider, targetProvider) {
		typ = "provider.switch"
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":           typ,
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"modelSelection": selection,
	}); err != nil {
		return nil, err
	}
	prev.Provider = NormalizeToFabrikProvider(targetProvider)
	prev.Model = selection.Model
	return b.refreshSession(ctx, tid, prev)
}

// SetScope persists the Canvas scope overlay for a thread.
func (b *Backend) SetScope(
	ctx context.Context,
	threadID, scopeJSON string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	scope, err := normalizeJSONDocument(scopeJSON, DefaultRepoJSON)
	if err != nil {
		return nil, fmt.Errorf("t3engine: invalid scope json: %w", err)
	}
	if _, err := b.updateMeta(tid, func(m *ThreadMeta) { m.ScopeJSON = scope }); err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	if prev != nil {
		prev.ScopeJSON = scope
	}
	return b.refreshSession(ctx, tid, prev)
}

// SetSessionTools persists tools_config_json and re-syncs the thread's
// t3_thread_issue_links rows.
func (b *Backend) SetSessionTools(
	ctx context.Context,
	threadID, repoPath, toolsConfigJSON string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	if b.cfg.Meta == nil {
		return nil, errors.New("t3engine: meta store is not configured")
	}
	tools, err := normalizeJSONDocument(toolsConfigJSON, DefaultRepoJSON)
	if err != nil {
		return nil, fmt.Errorf("t3engine: invalid tools config json: %w", err)
	}
	if err := b.cfg.Meta.UpdateToolsConfig(tid, repoPath, tools); err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	if prev != nil {
		prev.ToolsConfigJSON = tools
	}
	return b.refreshSession(ctx, tid, prev)
}

// GetFlow returns the thread's persisted flow JSON ("{}" when unset).
func (b *Backend) GetFlow(ctx context.Context, threadID string) (string, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return "", errors.New("t3engine: thread id is required")
	}
	meta, err := b.getMeta(tid)
	if err != nil {
		return "", err
	}
	if meta == nil || strings.TrimSpace(meta.FlowJSON) == "" {
		return DefaultRepoJSON, nil
	}
	return strings.TrimSpace(meta.FlowJSON), nil
}

// SetFlow persists the thread's flow JSON and returns it.
func (b *Backend) SetFlow(ctx context.Context, threadID, flowJSON string) (string, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return "", errors.New("t3engine: thread id is required")
	}
	flow, err := normalizeJSONDocument(flowJSON, DefaultRepoJSON)
	if err != nil {
		return "", fmt.Errorf("t3engine: invalid flow json: %w", err)
	}
	if _, err := b.updateMeta(tid, func(m *ThreadMeta) { m.FlowJSON = flow }); err != nil {
		return "", err
	}
	return flow, nil
}

// SetPinned pins or unpins a thread via thread.pin / thread.unpin.
func (b *Backend) SetPinned(
	ctx context.Context,
	threadID string,
	pinned bool,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	prev, _ := b.GetSession(ctx, tid)
	typ := "thread.unpin"
	if pinned {
		typ = "thread.pin"
	}
	if err := b.dispatch(ctx, map[string]any{
		"type":      typ,
		"commandId": uuid.NewString(),
		"threadId":  tid,
	}); err != nil {
		return nil, err
	}
	return b.refreshSession(ctx, tid, prev)
}

// MarkVisited records a thread visit via thread.visit with an RFC3339 UTC
// timestamp and opened=true.
func (b *Backend) MarkVisited(ctx context.Context, threadID string) error {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return errors.New("t3engine: thread id is required")
	}
	return b.dispatch(ctx, map[string]any{
		"type":      "thread.visit",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"visitedAt": time.Now().UTC().Format(time.RFC3339),
		"opened":    true,
	})
}

// MoveSessionToProject moves a thread to the project rooted at repoPath (or
// t3's scratch project when repoPath is empty).
func (b *Backend) MoveSessionToProject(
	ctx context.Context,
	threadID, repoPath string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	repo := strings.TrimSpace(repoPath)
	projectID, err := b.EnsureProject(ctx, repo)
	if err != nil {
		return nil, err
	}
	prev, _ := b.GetSession(ctx, tid)
	var out struct {
		ProjectID string `json:"projectId"`
		CWD       string `json:"cwd"`
	}
	if err := b.rpcCall(ctx, MethodThreadsMoveWorkspace, map[string]any{
		"threadId": tid,
		"target":   map[string]any{"type": "project", "projectId": projectID},
	}, &out); err != nil {
		return nil, err
	}
	resolvedProject := strings.TrimSpace(out.ProjectID)
	if resolvedProject == "" {
		resolvedProject = projectID
	}
	if b.cfg.Meta != nil {
		if _, err := b.updateMeta(tid, func(m *ThreadMeta) {
			m.T3ProjectID = resolvedProject
			m.RepoPath = repo
		}); err != nil {
			return nil, err
		}
	}
	if prev != nil && strings.TrimSpace(out.CWD) != "" {
		prev.WorktreePath = ""
	}
	return b.refreshSession(ctx, tid, prev)
}
