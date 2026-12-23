package t3engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type threadFamilySnapshot struct {
	Kind             string        `json:"kind"`
	SnapshotSequence int           `json:"snapshotSequence"`
	Threads          []ThreadShell `json:"threads"`
	ArchivedThreads  []ThreadShell `json:"archivedThreads"`
}

func (b *Backend) getThreadFamily(ctx context.Context, threadID string) (threadFamilySnapshot, error) {
	var out threadFamilySnapshot
	err := b.rpcCall(ctx, MethodOrchestrationGetThreadFamily,
		map[string]any{"threadId": threadID}, &out)
	return out, err
}

func delegateStatusFromThread(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "complete", "done":
		return "done"
	case "failed", "failure", "error":
		return "failed"
	case "cancelled", "canceled", "interrupted":
		return "cancelled"
	case "idle", "":
		return "pending"
	default:
		return "running"
	}
}

func mapThreadToDelegate(
	parentID string,
	thread ThreadShell,
	meta *ThreadMeta,
) canvasapi.DelegatedTask {
	isolation := "shared"
	if strings.TrimSpace(thread.WorktreePath) != "" {
		isolation = "worktree"
	}
	agent := MapAgentFromInteractionMode(thread.InteractionMode, "")
	if meta != nil {
		agent = MapAgentFromInteractionMode(thread.InteractionMode, meta.Agent)
	}
	summary := ""
	if thread.LatestVisibleMessage != nil {
		summary = strings.TrimSpace(thread.LatestVisibleMessage.Text)
	}
	return canvasapi.DelegatedTask{
		ID:              strings.TrimSpace(thread.ID),
		ParentSessionID: parentID,
		ChildSessionID:  strings.TrimSpace(thread.ID),
		BoardID:         sessionBoardOf(meta),
		Agent:           agent,
		Provider:        NormalizeToFabrikProvider(strings.TrimSpace(thread.ProviderInstanceID)),
		Model:           strings.TrimSpace(thread.ModelSelection.Model),
		Isolation:       isolation,
		WorktreePath:    strings.TrimSpace(thread.WorktreePath),
		WorktreeBranch:  strings.TrimSpace(thread.Branch),
		Status:          delegateStatusFromThread(thread.Status),
		Summary:         summary,
		CreatedAt:       strings.TrimSpace(thread.CreatedAt),
		UpdatedAt:       mapFirstNonEmpty(thread.UpdatedAt, thread.CreatedAt),
	}
}

func sessionBoardOf(meta *ThreadMeta) string {
	if meta == nil {
		return ""
	}
	return strings.TrimSpace(meta.BoardID)
}

// ListDelegates lists the subagent threads in a parent thread's family.
func (b *Backend) ListDelegates(
	ctx context.Context,
	threadID string,
) ([]canvasapi.DelegatedTask, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	family, err := b.getThreadFamily(ctx, tid)
	if err != nil {
		return nil, err
	}
	parentMeta, _ := b.getMeta(tid)
	out := make([]canvasapi.DelegatedTask, 0)
	all := make([]ThreadShell, 0, len(family.Threads)+len(family.ArchivedThreads))
	all = append(all, family.Threads...)
	all = append(all, family.ArchivedThreads...)
	for _, t := range all {
		id := strings.TrimSpace(t.ID)
		if id == "" || id == tid {
			continue
		}
		meta, _ := b.getMeta(id)
		if parentMeta != nil && meta == nil {
			meta = parentMeta
		}
		out = append(out, mapThreadToDelegate(tid, t, meta))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// StartDelegate dispatches delegated_task.request for a parent thread run.
func (b *Backend) StartDelegate(
	ctx context.Context,
	in canvasapi.StartDelegatedTaskInput,
) (*canvasapi.DelegatedTask, error) {
	parentID := strings.TrimSpace(in.ParentSessionID)
	task := strings.TrimSpace(in.Task)
	if parentID == "" || task == "" {
		return nil, errors.New("t3engine: parent session id and task are required")
	}
	proj, err := b.getExtendedProjection(ctx, parentID)
	if err != nil {
		return nil, err
	}
	runID := strings.TrimSpace(in.ParentTurnID)
	if runID == "" {
		runID = strings.TrimSpace(proj.Thread.ActiveRunID)
	}
	if runID == "" {
		for i := len(proj.Runs) - 1; i >= 0; i-- {
			if isActiveRunStatus(proj.Runs[i].Status) {
				runID = strings.TrimSpace(proj.Runs[i].ID)
				break
			}
		}
	}
	if runID == "" {
		runID = strings.TrimSpace(proj.Thread.LatestRunID)
	}
	if runID == "" && len(proj.Runs) > 0 {
		runID = strings.TrimSpace(proj.Runs[len(proj.Runs)-1].ID)
	}
	if runID == "" {
		return nil, errors.New("t3engine: parent thread has no run to delegate from")
	}
	nodeID := ""
	for i := len(proj.Nodes) - 1; i >= 0; i-- {
		if proj.Nodes[i].RunID == runID && strings.TrimSpace(proj.Nodes[i].ID) != "" {
			nodeID = strings.TrimSpace(proj.Nodes[i].ID)
			break
		}
	}
	if nodeID == "" {
		for i := len(proj.Nodes) - 1; i >= 0; i-- {
			if strings.TrimSpace(proj.Nodes[i].ID) != "" {
				nodeID = strings.TrimSpace(proj.Nodes[i].ID)
				break
			}
		}
	}
	if nodeID == "" {
		nodeID = runID
	}
	var selection ModelSelection
	if strings.TrimSpace(in.Provider) != "" || strings.TrimSpace(in.Model) != "" {
		sel, _, rerr := b.resolveModelSelection(ctx, in.Provider, in.Model)
		if rerr != nil {
			return nil, rerr
		}
		selection = sel
	} else {
		selection = proj.Thread.ModelSelection
		if strings.TrimSpace(selection.InstanceID) == "" {
			selection.InstanceID = NormalizeToT3Provider(proj.Thread.ProviderInstanceID)
		}
		if strings.TrimSpace(selection.Model) == "" {
			prov := NormalizeToFabrikProvider(proj.Thread.ProviderInstanceID)
			sel, _, rerr := b.resolveModelSelection(ctx, prov, "")
			if rerr != nil {
				return nil, rerr
			}
			selection = sel
		}
	}
	parentMeta, _ := b.getMeta(parentID)
	access := ""
	if parentMeta != nil {
		access = parentMeta.AccessMode
	}
	runtimeMode := MapRuntimeMode(access)
	if strings.TrimSpace(proj.Thread.RuntimeMode) != "" && strings.TrimSpace(access) == "" {
		runtimeMode = proj.Thread.RuntimeMode
	}
	interaction := MapInteractionMode(in.Agent)
	if strings.TrimSpace(in.Agent) == "" && strings.TrimSpace(proj.Thread.InteractionMode) != "" {
		interaction = proj.Thread.InteractionMode
	}
	commandID := uuid.NewString()
	cmd := map[string]any{
		"type":            "delegated_task.request",
		"commandId":       commandID,
		"createdBy":       "user",
		"creationSource":  "web",
		"parentThreadId":  parentID,
		"parentRunId":     runID,
		"parentNodeId":    nodeID,
		"task":            task,
		"modelSelection":  selection,
		"runtimeMode":     runtimeMode,
		"interactionMode": interaction,
	}
	if title := strings.TrimSpace(in.Task); title != "" {
		cmd["title"] = mapTruncateRunes(title, 120)
	}
	if err := b.dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	now := metaNow()
	agent := strings.TrimSpace(in.Agent)
	if agent == "" {
		agent = DefaultAgent
	}
	boardID := sessionBoardOf(parentMeta)
	return &canvasapi.DelegatedTask{
		ID:              commandID,
		ParentSessionID: parentID,
		BoardID:         boardID,
		Agent:           agent,
		Provider:        NormalizeToFabrikProvider(selection.InstanceID),
		Model:           strings.TrimSpace(selection.Model),
		Isolation:       "shared",
		Status:          "pending",
		CreatedAt:       now,
		UpdatedAt:       now,
	}, nil
}

// CancelDelegate stops a delegated subagent task on a thread's active run.
func (b *Backend) CancelDelegate(ctx context.Context, threadID, delegateID string) error {
	tid := strings.TrimSpace(threadID)
	did := strings.TrimSpace(delegateID)
	if tid == "" || did == "" {
		return errors.New("t3engine: thread id and delegate id are required")
	}
	runID, err := b.resolveActiveRunID(ctx, tid)
	if err != nil {
		return err
	}
	if runID == "" {
		return errors.New("t3engine: thread has no run for delegate cancellation")
	}
	return b.dispatch(ctx, map[string]any{
		"type":       "subagent.stop",
		"commandId":  uuid.NewString(),
		"threadId":   tid,
		"runId":      runID,
		"subagentId": did,
	})
}

// ReadDelegateTranscript returns a delegated child thread's transcript.
func (b *Backend) ReadDelegateTranscript(
	ctx context.Context,
	delegateThreadID string,
	limit int,
) ([]canvasapi.ChatMessage, error) {
	did := strings.TrimSpace(delegateThreadID)
	if did == "" {
		return nil, errors.New("t3engine: delegate thread id is required")
	}
	proj, err := b.getThreadProjection(ctx, did)
	if err != nil {
		return nil, err
	}
	out := MapProjectionToHistory(proj, limit)
	if out == nil {
		out = []canvasapi.ChatMessage{}
	}
	return out, nil
}

// ListBoardDelegates resolves all subagent/delegated threads belonging to
// boardID / repoPath from the T3 shell snapshot (and archived/family rows)
// using thread lineage and delegatedFrom metadata.
func (b *Backend) ListBoardDelegates(
	ctx context.Context,
	boardID, repoPath string,
) ([]canvasapi.DelegatedTask, error) {
	board := strings.TrimSpace(boardID)
	repo := strings.TrimSpace(repoPath)
	if repo == "" && board != "" && b.cfg.ResolveBoardRepo != nil {
		if resolved, err := b.cfg.ResolveBoardRepo(board); err == nil {
			repo = strings.TrimSpace(resolved)
		}
	}
	snap, err := b.shellSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]ThreadShell, len(snap.Threads)+len(snap.ArchivedThreads))
	orderedIDs := make([]string, 0, len(snap.Threads)+len(snap.ArchivedThreads))
	addThread := func(t ThreadShell) {
		id := strings.TrimSpace(t.ID)
		if id == "" {
			return
		}
		if _, exists := byID[id]; !exists {
			orderedIDs = append(orderedIDs, id)
			byID[id] = t
		}
	}
	for _, t := range snap.Threads {
		addThread(t)
	}
	for _, t := range snap.ArchivedThreads {
		addThread(t)
	}
	if archivedSnap, aerr := b.archivedShellSnapshot(ctx); aerr == nil && archivedSnap != nil {
		for _, t := range archivedSnap.Threads {
			addThread(t)
		}
		for _, t := range archivedSnap.ArchivedThreads {
			addThread(t)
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

	projectIDs := map[string]bool{}
	if repo != "" {
		for _, p := range snap.Projects {
			if sameRepoPath(p.WorkspaceRoot, repo) {
				projectIDs[p.ID] = true
			}
		}
	}
	repoKey := normalizeRepoKey(repo)

	metaCache := map[string]*ThreadMeta{}
	getCachedMeta := func(id string) *ThreadMeta {
		if id == "" {
			return nil
		}
		if m, ok := metaCache[id]; ok {
			return m
		}
		m, _ := b.getMeta(id)
		metaCache[id] = m
		return m
	}

	// Best-effort check thread families for matching non-subagent parents in
	// case T3 omitted idle subagents from the shell snapshot.
	parentSnapshot := append([]string(nil), orderedIDs...)
	for _, id := range parentSnapshot {
		t := byID[id]
		if _, _, isSub := ParseThreadLineage(t); isSub {
			continue
		}
		m := getCachedMeta(id)
		matches := (repoKey == "" && board == "") ||
			projectIDs[t.ProjectID] ||
			(repoKey != "" && m != nil && normalizeRepoKey(m.RepoPath) == repoKey) ||
			(board != "" && m != nil && strings.TrimSpace(m.BoardID) == board)
		if !matches {
			continue
		}
		if family, ferr := b.getThreadFamily(ctx, id); ferr == nil {
			for _, ft := range family.Threads {
				addThread(ft)
			}
			for _, ft := range family.ArchivedThreads {
				addThread(ft)
			}
		}
	}

	out := make([]canvasapi.DelegatedTask, 0)
	for _, id := range orderedIDs {
		t := byID[id]
		parentID, _, isSubagent := ParseThreadLineage(t)
		if !isSubagent && parentID == "" {
			continue
		}
		meta := getCachedMeta(id)
		parentMeta := getCachedMeta(parentID)
		parentShell, hasParent := byID[parentID]

		sessBoard := mapFirstNonEmpty(sessionBoardOf(meta), sessionBoardOf(parentMeta))
		if board != "" && sessBoard != "" && sessBoard != board {
			continue
		}

		include := false
		switch {
		case repo != "":
			include = projectIDs[t.ProjectID] ||
				(hasParent && projectIDs[parentShell.ProjectID]) ||
				(meta != nil && normalizeRepoKey(meta.RepoPath) == repoKey) ||
				(parentMeta != nil && normalizeRepoKey(parentMeta.RepoPath) == repoKey)
		case board != "":
			include = sessBoard == board
		default:
			include = true
		}
		if !include {
			continue
		}

		effectiveMeta := meta
		if effectiveMeta == nil {
			effectiveMeta = parentMeta
		}
		d := mapThreadToDelegate(parentID, t, effectiveMeta)
		if board != "" && strings.TrimSpace(d.BoardID) == "" {
			d.BoardID = board
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetDelegate resolves one delegated child thread by ID from T3 projection or
// shell snapshots plus lineage/delegatedFrom metadata.
func (b *Backend) GetDelegate(ctx context.Context, taskID string) (*canvasapi.DelegatedTask, error) {
	id := strings.TrimSpace(taskID)
	if id == "" {
		return nil, errors.New("t3engine: delegate task id is required")
	}
	var shell ThreadShell
	if proj, err := b.getThreadProjection(ctx, id); err == nil && strings.TrimSpace(proj.Thread.ID) != "" {
		shell = proj.Thread
	} else if found := b.lookupThreadShell(ctx, id); found != nil {
		shell = *found
	} else {
		return nil, fmt.Errorf("t3engine: delegate %q not found", id)
	}

	parentID, _, isSubagent := ParseThreadLineage(shell)
	if !isSubagent && parentID == "" {
		return nil, fmt.Errorf("t3engine: thread %q is not a delegated task", id)
	}
	meta, err := b.getMeta(id)
	if err != nil {
		return nil, err
	}
	if meta == nil && parentID != "" {
		meta, _ = b.getMeta(parentID)
	}
	d := mapThreadToDelegate(parentID, shell, meta)
	return &d, nil
}
