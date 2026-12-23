package t3engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// ChangedFile is one file changed by a turn diff.
type ChangedFile struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "A" | "M" | "D"
	Adds   int    `json:"adds"`
	Dels   int    `json:"dels"`
}

// TurnChanges is one turn's checkpoint diff summary.
type TurnChanges struct {
	Available bool          `json:"available"`
	Files     []ChangedFile `json:"files"`
	Diff      string        `json:"diff"`
	Truncated bool          `json:"truncated"`
	RepoRoot  string        `json:"repo_root"`
}

// TurnChanges returns the diff summary of one completed turn.
func (b *Backend) TurnChanges(
	ctx context.Context,
	threadID, turnID string,
) (*TurnChanges, error) {
	tid := strings.TrimSpace(threadID)
	turn := strings.TrimSpace(turnID)
	if tid == "" || turn == "" {
		return nil, errors.New("t3engine: thread id and turn id are required")
	}
	var from, to int
	if n, err := strconv.Atoi(turn); err == nil {
		to = n
		from = n - 1
	} else {
		proj, perr := b.getExtendedProjection(ctx, tid)
		if perr != nil {
			return nil, perr
		}
		found := false
		for i := range proj.Runs {
			run := proj.Runs[i]
			if run.ID == turn || run.UserMessageID == turn {
				to = run.Ordinal
				if to <= 0 {
					to = i + 1
				}
				from = to - 1
				found = true
				break
			}
		}
		if !found {
			for i := range proj.Runs {
				if proj.Runs[i].RootNodeID == turn {
					to = proj.Runs[i].Ordinal
					if to <= 0 {
						to = i + 1
					}
					from = to - 1
					found = true
					break
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("t3engine: turn %q not found in thread %q", turn, tid)
		}
	}
	if to < 0 {
		to = 0
	}
	if from < 0 {
		from = 0
	}
	if from > to {
		from = to
	}
	var result TurnDiffResult
	if err := b.rpcCall(ctx, MethodOrchestrationGetTurnDiff, map[string]any{
		"threadId":         tid,
		"fromTurnCount":    from,
		"toTurnCount":      to,
		"ignoreWhitespace": false,
	}, &result); err != nil {
		return nil, err
	}
	diff := result.Diff
	repoRoot := ""
	if len(result.Repositories) > 0 {
		repoRoot = strings.TrimSpace(result.Repositories[0].RepositoryPath)
		if strings.TrimSpace(diff) == "" {
			parts := make([]string, 0, len(result.Repositories))
			for _, r := range result.Repositories {
				if strings.TrimSpace(r.Diff) != "" {
					parts = append(parts, r.Diff)
				}
			}
			diff = strings.Join(parts, "\n")
		}
	}
	files := parseDiffFiles(diff)
	if files == nil {
		files = []ChangedFile{}
	}
	return &TurnChanges{
		Available: strings.TrimSpace(diff) != "" || len(result.Repositories) > 0,
		Files:     files,
		Diff:      diff,
		RepoRoot:  repoRoot,
	}, nil
}

func parseDiffFiles(diff string) []ChangedFile {
	if strings.TrimSpace(diff) == "" {
		return []ChangedFile{}
	}
	files := make([]ChangedFile, 0)
	byPath := map[string]int{}
	current := -1
	for _, rawLine := range strings.Split(diff, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if strings.HasPrefix(line, "diff --git ") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "diff --git "))
			path := rest
			if idx := strings.LastIndex(rest, " b/"); idx >= 0 {
				path = rest[idx+3:]
			} else {
				fields := strings.Fields(rest)
				if len(fields) >= 2 {
					path = strings.TrimPrefix(fields[1], "b/")
				}
			}
			if idx, ok := byPath[path]; ok {
				current = idx
			} else {
				byPath[path] = len(files)
				files = append(files, ChangedFile{Path: path, Status: "M"})
				current = len(files) - 1
			}
			continue
		}
		if current < 0 {
			continue
		}
		switch {
		case strings.HasPrefix(line, "new file mode "):
			files[current].Status = "A"
		case strings.HasPrefix(line, "deleted file mode "):
			files[current].Status = "D"
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
		case strings.HasPrefix(line, "+"):
			files[current].Adds++
		case strings.HasPrefix(line, "-"):
			files[current].Dels++
		}
	}
	return files
}

// SessionDiffStats computes per-session diff stats from full thread diffs.
func (b *Backend) SessionDiffStats(
	ctx context.Context,
	boardID, repoPath string,
) ([]canvasapi.SessionDiffStat, error) {
	sessions, err := b.ListSessions(ctx, boardID, repoPath)
	if err != nil {
		return nil, err
	}
	out := make([]canvasapi.SessionDiffStat, 0, len(sessions))
	for _, sess := range sessions {
		stat := canvasapi.SessionDiffStat{SessionID: sess.ID}
		proj, perr := b.getExtendedProjection(ctx, sess.ID)
		if perr != nil {
			out = append(out, stat)
			continue
		}
		to := 0
		for _, run := range proj.Runs {
			if run.Ordinal > to {
				to = run.Ordinal
			}
		}
		if to == 0 {
			to = len(proj.Runs)
		}
		if to == 0 {
			out = append(out, stat)
			continue
		}
		var diff FullThreadDiffResult
		if derr := b.rpcCall(ctx, MethodOrchestrationGetFullThreadDiff, map[string]any{
			"threadId":         sess.ID,
			"toTurnCount":      to,
			"ignoreWhitespace": false,
		}, &diff); derr != nil {
			out = append(out, stat)
			continue
		}
		text := diff.Diff
		if strings.TrimSpace(text) == "" {
			parts := make([]string, 0, len(diff.Repositories))
			for _, r := range diff.Repositories {
				if strings.TrimSpace(r.Diff) != "" {
					parts = append(parts, r.Diff)
				}
			}
			text = strings.Join(parts, "\n")
		}
		files := parseDiffFiles(text)
		adds, dels := 0, 0
		for _, f := range files {
			adds += f.Adds
			dels += f.Dels
		}
		stat.FilesChanged = len(files)
		stat.Additions = adds
		stat.Deletions = dels
		stat.Dirty = strings.TrimSpace(text) != "" || len(files) > 0
		out = append(out, stat)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SessionID < out[j].SessionID })
	return out, nil
}

func resolveCheckpointForRewind(
	proj extendedProjection,
	target string,
) (checkpointID, scopeID string, err error) {
	findCP := func(match func(threadCheckpoint) bool) *threadCheckpoint {
		var fallback *threadCheckpoint
		for i := range proj.Checkpoints {
			cp := &proj.Checkpoints[i]
			if !match(*cp) {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(cp.Status), "ready") {
				return cp
			}
			if fallback == nil {
				fallback = cp
			}
		}
		return fallback
	}
	finish := func(cp *threadCheckpoint, itemScope string) (string, string, error) {
		if cp == nil {
			return "", "", fmt.Errorf("t3engine: checkpoint %q not found in thread %q", target, proj.Thread.ID)
		}
		cid := strings.TrimSpace(cp.ID)
		sid := mapFirstNonEmpty(cp.ScopeID, itemScope)
		if sid == "" {
			for _, item := range proj.TurnItems {
				if item.Type == "checkpoint" && item.CheckpointID == cid && strings.TrimSpace(item.ScopeID) != "" {
					sid = strings.TrimSpace(item.ScopeID)
					break
				}
			}
		}
		if sid == "" && len(proj.CheckpointScopes) == 1 {
			sid = strings.TrimSpace(proj.CheckpointScopes[0].ID)
		}
		if sid == "" {
			return "", "", fmt.Errorf("t3engine: checkpoint %q has no scope id", cid)
		}
		return cid, sid, nil
	}
	if cp := findCP(func(cp threadCheckpoint) bool { return cp.ID == target }); cp != nil {
		return finish(cp, "")
	}
	for _, item := range proj.TurnItems {
		if item.CheckpointID == target && item.Type == "checkpoint" {
			if cp := findCP(func(cp threadCheckpoint) bool { return cp.ID == item.CheckpointID }); cp != nil {
				return finish(cp, item.ScopeID)
			}
			if item.ScopeID != "" {
				return target, item.ScopeID, nil
			}
		}
		if item.ID == target || item.MessageID == target {
			if item.Type == "checkpoint" && item.CheckpointID != "" {
				if cp := findCP(func(cp threadCheckpoint) bool { return cp.ID == item.CheckpointID }); cp != nil {
					return finish(cp, item.ScopeID)
				}
				if item.ScopeID != "" {
					return item.CheckpointID, item.ScopeID, nil
				}
			}
			if item.RunID != "" {
				if cp := findCP(func(cp threadCheckpoint) bool { return cp.RunID == item.RunID }); cp != nil {
					return finish(cp, item.ScopeID)
				}
			}
		}
	}
	for _, run := range proj.Runs {
		if run.ID == target || run.UserMessageID == target {
			if cp := findCP(func(cp threadCheckpoint) bool { return cp.RunID == run.ID }); cp != nil {
				return finish(cp, "")
			}
		}
	}
	if cp := findCP(func(cp threadCheckpoint) bool { return cp.RunID == target || cp.NodeID == target }); cp != nil {
		return finish(cp, "")
	}
	for _, scope := range proj.CheckpointScopes {
		if scope.ID == target {
			for i := range proj.Checkpoints {
				cp := &proj.Checkpoints[i]
				if cp.ScopeID == target {
					return finish(cp, "")
				}
			}
		}
	}
	if len(proj.Checkpoints) == 1 {
		return finish(&proj.Checkpoints[0], "")
	}
	return "", "", fmt.Errorf("t3engine: checkpoint %q not found in thread %q", target, proj.Thread.ID)
}

// Rewind rolls the thread back to a checkpoint identified by checkpoint id,
// run id or user message id.
func (b *Backend) Rewind(
	ctx context.Context,
	threadID, checkpointOrMsgID string,
	restoreFiles bool,
) error {
	tid := strings.TrimSpace(threadID)
	target := strings.TrimSpace(checkpointOrMsgID)
	if tid == "" || target == "" {
		return errors.New("t3engine: thread id and checkpoint id are required")
	}
	proj, err := b.getExtendedProjection(ctx, tid)
	if err != nil {
		return err
	}
	checkpointID, scopeID, err := resolveCheckpointForRewind(proj, target)
	if err != nil {
		return err
	}
	return b.dispatch(ctx, map[string]any{
		"type":         "checkpoint.rollback",
		"commandId":    uuid.NewString(),
		"threadId":     tid,
		"scopeId":      scopeID,
		"checkpointId": checkpointID,
		"restoreFiles": restoreFiles,
	})
}

func runEffectiveOrdinal(idx int, run extendedRun) int {
	if run.Ordinal > 0 {
		return run.Ordinal
	}
	return idx + 1
}

// RewindPreview dry-runs a rewind to targetID (checkpoint id, run id, user
// message id, or turn item id): it resolves the target ordinal, counts turns
// dropped from that point onward, and fetches the diff between fromTurnCount
// and the latest turn.
func (b *Backend) RewindPreview(
	ctx context.Context,
	threadID, targetID string,
) (*RewindPreviewResult, error) {
	tid := strings.TrimSpace(threadID)
	target := strings.TrimSpace(targetID)
	if tid == "" || target == "" {
		return nil, errors.New("t3engine: thread id and target id are required")
	}
	proj, err := b.getExtendedProjection(ctx, tid)
	if err != nil {
		return nil, err
	}

	latestTurn := 0
	findRunOrdinal := func(runID string) int {
		if strings.TrimSpace(runID) == "" {
			return 0
		}
		for i, run := range proj.Runs {
			if run.ID == runID {
				return runEffectiveOrdinal(i, run)
			}
		}
		return 0
	}
	for i, run := range proj.Runs {
		if ord := runEffectiveOrdinal(i, run); ord > latestTurn {
			latestTurn = ord
		}
	}
	if latestTurn == 0 {
		for _, cp := range proj.Checkpoints {
			if cp.AppRunOrdinal != nil && *cp.AppRunOrdinal > latestTurn {
				latestTurn = *cp.AppRunOrdinal
			} else if cp.OrdinalWithinScope > latestTurn {
				latestTurn = cp.OrdinalWithinScope
			}
		}
	}

	targetOrdinal := 0
	for i, run := range proj.Runs {
		if run.ID == target || run.UserMessageID == target || run.RootNodeID == target || run.CheckpointID == target {
			targetOrdinal = runEffectiveOrdinal(i, run)
			break
		}
	}
	if targetOrdinal == 0 {
		for _, item := range proj.TurnItems {
			if item.ID == target || item.MessageID == target || item.CheckpointID == target {
				if ord := findRunOrdinal(item.RunID); ord > 0 {
					targetOrdinal = ord
					break
				}
			}
		}
	}
	if targetOrdinal == 0 {
		for _, cp := range proj.Checkpoints {
			if cp.ID == target || cp.RunID == target || cp.NodeID == target {
				if ord := findRunOrdinal(cp.RunID); ord > 0 {
					targetOrdinal = ord
				} else if cp.AppRunOrdinal != nil && *cp.AppRunOrdinal > 0 {
					targetOrdinal = *cp.AppRunOrdinal
				} else if cp.OrdinalWithinScope > 0 {
					targetOrdinal = cp.OrdinalWithinScope
				}
				break
			}
		}
	}

	cpID, _, cpErr := resolveCheckpointForRewind(proj, target)
	hasCheckpoint := cpErr == nil && strings.TrimSpace(cpID) != ""
	if targetOrdinal == 0 && hasCheckpoint {
		for _, cp := range proj.Checkpoints {
			if cp.ID == cpID {
				if ord := findRunOrdinal(cp.RunID); ord > 0 {
					targetOrdinal = ord
				} else if cp.AppRunOrdinal != nil && *cp.AppRunOrdinal > 0 {
					targetOrdinal = *cp.AppRunOrdinal
				} else if cp.OrdinalWithinScope > 0 {
					targetOrdinal = cp.OrdinalWithinScope
				}
				break
			}
		}
	}
	if targetOrdinal == 0 {
		return nil, fmt.Errorf("t3engine: rewind target %q not found in thread %q", target, tid)
	}

	droppedTurns := 0
	for i, run := range proj.Runs {
		if runEffectiveOrdinal(i, run) >= targetOrdinal {
			droppedTurns++
		}
	}
	if droppedTurns == 0 && latestTurn >= targetOrdinal {
		droppedTurns = latestTurn - targetOrdinal + 1
	}
	if droppedTurns == 0 {
		droppedTurns = 1
	}

	fromTurnCount := targetOrdinal - 1
	if fromTurnCount < 0 {
		fromTurnCount = 0
	}
	toTurnCount := latestTurn
	if toTurnCount < fromTurnCount {
		toTurnCount = fromTurnCount
	}

	files := []ChangedFile{}
	repoRoot := ""
	if toTurnCount > fromTurnCount {
		var result TurnDiffResult
		diffErr := b.rpcCall(ctx, MethodOrchestrationGetTurnDiff, map[string]any{
			"threadId":         tid,
			"fromTurnCount":    fromTurnCount,
			"toTurnCount":      toTurnCount,
			"ignoreWhitespace": false,
		}, &result)
		if diffErr != nil {
			if hasCheckpoint {
				return nil, diffErr
			}
		} else {
			diff := result.Diff
			if len(result.Repositories) > 0 {
				repoRoot = strings.TrimSpace(result.Repositories[0].RepositoryPath)
				if strings.TrimSpace(diff) == "" {
					parts := make([]string, 0, len(result.Repositories))
					for _, r := range result.Repositories {
						if strings.TrimSpace(r.Diff) != "" {
							parts = append(parts, r.Diff)
						}
					}
					diff = strings.Join(parts, "\n")
				}
			}
			if parsed := parseDiffFiles(diff); parsed != nil {
				files = parsed
			}
		}
	}
	if repoRoot == "" {
		for _, scope := range proj.CheckpointScopes {
			if p := mapFirstNonEmpty(scope.RepositoryPath, scope.Cwd); p != "" {
				repoRoot = p
				break
			}
		}
	}
	if repoRoot == "" {
		if meta, merr := b.getMeta(tid); merr == nil && meta != nil && strings.TrimSpace(meta.RepoPath) != "" {
			repoRoot = strings.TrimSpace(meta.RepoPath)
		}
	}
	if repoRoot == "" && strings.TrimSpace(proj.Thread.WorktreePath) != "" {
		repoRoot = strings.TrimSpace(proj.Thread.WorktreePath)
	}
	return &RewindPreviewResult{
		HasCheckpoint: hasCheckpoint,
		DroppedTurns:  droppedTurns,
		Files:         files,
		RepoRoot:      repoRoot,
	}, nil
}

// Fork copies a thread up to the given run/message into a new thread.
func (b *Backend) Fork(
	ctx context.Context,
	threadID, messageID string,
) (*canvasapi.ACPSession, error) {
	tid := strings.TrimSpace(threadID)
	msg := strings.TrimSpace(messageID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	proj, perr := b.getExtendedProjection(ctx, tid)
	if perr != nil {
		return nil, perr
	}
	sourcePoint := map[string]any{"type": "latest_stable"}
	if msg != "" {
		found := false
		for i := range proj.Runs {
			run := proj.Runs[i]
			if run.ID == msg || run.UserMessageID == msg {
				sourcePoint = map[string]any{"type": "run", "runId": run.ID}
				found = true
				break
			}
		}
		if !found {
			for i := range proj.Checkpoints {
				if proj.Checkpoints[i].ID == msg {
					sourcePoint = map[string]any{"type": "checkpoint", "checkpointId": msg}
					break
				}
			}
		}
	}
	targetID := uuid.NewString()
	title := strings.TrimSpace(proj.Thread.Title)
	if title == "" {
		title = "New chat"
	}
	forkTitle := "Fork: " + title
	if err := b.dispatch(ctx, map[string]any{
		"type":           "thread.fork",
		"commandId":      uuid.NewString(),
		"createdBy":      "user",
		"creationSource": "web",
		"sourceThreadId": tid,
		"targetThreadId": targetID,
		"sourcePoint":    sourcePoint,
		"title":          forkTitle,
	}); err != nil {
		return nil, err
	}
	if parentMeta, err := b.getMeta(tid); err == nil && parentMeta != nil && b.cfg.Meta != nil {
		copyMeta := *parentMeta
		copyMeta.T3ThreadID = targetID
		copyMeta.UpdatedAt = metaNow()
		if uerr := b.cfg.Meta.Upsert(copyMeta); uerr == nil {
			_ = b.cfg.Meta.UpdateToolsConfig(targetID, copyMeta.RepoPath, copyMeta.ToolsConfigJSON)
		}
	}
	if sess, err := b.GetSession(ctx, targetID); err == nil && sess != nil {
		return sess, nil
	}
	call := proj.Thread
	call.ID = targetID
	call.Title = forkTitle
	meta, _ := b.getMeta(targetID)
	mapped := MapThreadToSession(call, meta)
	return &mapped, nil
}
