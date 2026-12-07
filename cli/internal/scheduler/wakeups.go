package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// WakeupEvent is one fired wakeup.
type WakeupEvent struct {
	Wakeup canvasstore.IssueWakeup `json:"wakeup"`
	Job    canvasstore.QueueJob    `json:"job,omitempty"`
}

// wakeupTimeLayout matches canvasstore RFC3339 UTC.
const wakeupTimeLayout = "2006-01-02T15:04:05.000Z07:00"

func wakeupNow() time.Time { return time.Now().UTC() }

func wakeupNowKey() string { return wakeupNow().Format(wakeupTimeLayout) }

// CreateWakeup validates trigger config and inserts a rule.
func CreateWakeup(ctx context.Context, in canvasstore.IssueWakeupInput) (canvasstore.IssueWakeup, error) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	cfg := strings.TrimSpace(in.TriggerConfigJSON)
	if cfg == "" {
		cfg = "{}"
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(cfg), &raw); err != nil {
		return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: trigger_config must be JSON: %w", err)
	}
	switch kind {
	case "at":
		at := strings.TrimSpace(stringVal(raw, "at"))
		after := strings.TrimSpace(stringVal(raw, "after"))
		if at == "" && after == "" {
			return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: at wakeup needs at or after")
		}
		fireAt := at
		if fireAt == "" {
			d, err := time.ParseDuration(after)
			if err != nil || d <= 0 {
				return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: invalid after duration %q", after)
			}
			fireAt = wakeupNow().Add(d).Format(wakeupTimeLayout)
		} else if _, err := time.Parse(time.RFC3339, at); err != nil {
			return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: invalid at time %q", at)
		}
		in.NextFireAt = fireAt
	case "every":
		every := strings.TrimSpace(stringVal(raw, "every"))
		if every == "" {
			every = strings.TrimSpace(stringVal(raw, "interval"))
		}
		d, err := time.ParseDuration(every)
		if err != nil || d < time.Minute {
			return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: every wakeup needs interval >= 1m")
		}
		in.NextFireAt = wakeupNow().Add(d).Format(wakeupTimeLayout)
	case "cron":
		expr := strings.TrimSpace(stringVal(raw, "cron"))
		tz := strings.TrimSpace(stringVal(raw, "tz"))
		if tz == "" {
			tz = strings.TrimSpace(stringVal(raw, "timezone"))
		}
		if expr == "" {
			return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: cron wakeup needs cron expr")
		}
		if _, err := flowtrigger.ParseCron(expr); err != nil {
			return canvasstore.IssueWakeup{}, err
		}
		if tz != "" {
			if _, err := time.LoadLocation(tz); err != nil {
				return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: invalid tz %q", tz)
			}
		}
		in.NextFireAt = wakeupNow().Add(time.Minute).Format(wakeupTimeLayout)
	case "event":
		ev := strings.TrimSpace(stringVal(raw, "event"))
		switch ev {
		case "comment.created", "status.changed", "run.ended":
		default:
			return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: event must be comment.created, status.changed, or run.ended")
		}
	case "until_status", "until_children_done", "until_blockers_cleared":
		// Evaluated on close/status transitions; no next_fire_at needed.
	default:
		return canvasstore.IssueWakeup{}, fmt.Errorf("fabrik: unknown wakeup kind %q", in.Kind)
	}
	in.TriggerConfigJSON = cfg
	return canvasstore.CreateIssueWakeup(ctx, in)
}

func stringVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// RecordWakeupCheckin logs a silent check-in.
func RecordWakeupCheckin(ctx context.Context, wakeupID, note string) (canvasstore.IssueWakeupRun, error) {
	if strings.TrimSpace(wakeupID) == "" {
		return canvasstore.IssueWakeupRun{}, fmt.Errorf("fabrik: wakeup id is required")
	}
	return canvasstore.RecordWakeupCheckin(ctx, wakeupID, note)
}

// ProcessDueWakeups fires due time-based wakeups, enforcing circuit breakers.
func ProcessDueWakeups(ctx context.Context) ([]WakeupEvent, error) {
	due, err := canvasstore.ListDueWakeups(ctx, wakeupNowKey())
	if err != nil {
		return nil, err
	}
	var out []WakeupEvent
	for _, w := range due {
		ev, keep, cerr := fireTimeWakeup(ctx, w)
		if cerr != nil {
			continue
		}
		if keep {
			out = append(out, ev)
		}
	}
	if out == nil {
		out = []WakeupEvent{}
	}
	return out, nil
}

func fireTimeWakeup(ctx context.Context, w canvasstore.IssueWakeup) (WakeupEvent, bool, error) {
	// Breaker: >12 fires in past 60m.
	since := wakeupNow().Add(-time.Hour).Format(wakeupTimeLayout)
	if n, err := canvasstore.CountRecentWakeupRuns(ctx, w.ID, since); err == nil && n > 12 {
		_ = canvasstore.PauseWakeup(ctx, w.ID, "rate")
		return WakeupEvent{}, false, nil
	}
	// Breaker: max_fires reached.
	if w.MaxFires > 0 && w.FireCount >= w.MaxFires {
		_ = handleWakeupExpiry(ctx, w)
		return WakeupEvent{}, false, nil
	}
	// Breaker: expires_at.
	if strings.TrimSpace(w.ExpiresAt) != "" && strings.TrimSpace(w.ExpiresAt) <= wakeupNowKey() {
		_ = handleWakeupExpiry(ctx, w)
		return WakeupEvent{}, false, nil
	}
	// Breaker: 3 consecutive agent-to-agent cycles with no human input.
	if paused, _ := checkAgentCycleBreaker(ctx, w); paused {
		_ = canvasstore.PauseWakeup(ctx, w.ID, "agent-cycle")
		return WakeupEvent{}, false, nil
	}
	job, err := enqueueWakeupJob(ctx, w, "time")
	if err != nil {
		return WakeupEvent{}, false, err
	}
	_, _ = canvasstore.RecordWakeupRun(ctx, w.ID, job.ID, "triggered", "")
	// Advance next_fire_at for repeating kinds.
	advanceWakeupNext(ctx, w)
	return WakeupEvent{Wakeup: w, Job: job}, true, nil
}

func handleWakeupExpiry(ctx context.Context, w canvasstore.IssueWakeup) error {
	if strings.ToLower(strings.TrimSpace(w.OnTimeout)) == "end" {
		return canvasstore.PauseWakeup(ctx, w.ID, "expired")
	}
	// on_timeout=wake: fire once then pause.
	if job, err := enqueueWakeupJob(ctx, w, "timeout"); err == nil {
		_, _ = canvasstore.RecordWakeupRun(ctx, w.ID, job.ID, "timeout_wake", "")
	}
	return canvasstore.PauseWakeup(ctx, w.ID, "expired")
}

func checkAgentCycleBreaker(ctx context.Context, w canvasstore.IssueWakeup) (bool, error) {
	runs, err := canvasstore.ListWakeupRuns(ctx, w.ID)
	if err != nil || len(runs) < 3 {
		return false, err
	}
	// Last 3 runs all agent-triggered with no human note: check outcomes.
	tail := runs[len(runs)-3:]
	for _, r := range tail {
		if strings.TrimSpace(r.Outcome) == "silent_checkin" {
			return false, nil
		}
		if strings.Contains(strings.ToLower(r.Note), "human") {
			return false, nil
		}
	}
	// Only pause repeating wakeups.
	if w.Kind == "every" || w.Kind == "cron" {
		return true, nil
	}
	return false, nil
}

func advanceWakeupNext(ctx context.Context, w canvasstore.IssueWakeup) {
	kind := strings.ToLower(strings.TrimSpace(w.Kind))
	var raw map[string]any
	_ = json.Unmarshal([]byte(w.TriggerConfigJSON), &raw)
	next := ""
	switch kind {
	case "every":
		if d, err := time.ParseDuration(stringVal(raw, "every")); err == nil && d >= time.Minute {
			next = wakeupNow().Add(d).Format(wakeupTimeLayout)
		} else if d, err := time.ParseDuration(stringVal(raw, "interval")); err == nil && d >= time.Minute {
			next = wakeupNow().Add(d).Format(wakeupTimeLayout)
		}
	case "cron":
		next = wakeupNow().Add(time.Minute).Format(wakeupTimeLayout)
	case "at":
		// One-shot: disable after firing.
		_ = canvasstore.PauseWakeup(ctx, w.ID, "fired")
		return
	default:
		return
	}
	if next != "" {
		_ = canvasstore.TouchWakeupNextFire(ctx, w.ID, next, "active")
	}
}

func enqueueWakeupJob(ctx context.Context, w canvasstore.IssueWakeup, trigger string) (canvasstore.QueueJob, error) {
	repoPath := strings.TrimSpace(w.RepoPath)
	issueID := strings.TrimSpace(w.IssueID)
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	defer closeQuiet(st)
	iss, err := st.Get(ctx, issueID)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if strings.EqualFold(strings.TrimSpace(iss.Status), "backlog") {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: backlog issues never auto-start")
	}
	agentID, squadID, agentSlug, provider, model := strings.TrimSpace(w.AgentID), strings.TrimSpace(w.SquadID), "", "", ""
	isLeader := false
	if squadID != "" {
		if sq, serr := canvasstore.GetSquad(ctx, squadID); serr == nil {
			isLeader = true
			if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				provider, model, agentID, agentSlug = lead.Provider, lead.Model, lead.ID, lead.Slug
			}
		} else if sq, serr := canvasstore.GetSquadBySlug(ctx, squadID); serr == nil {
			squadID = sq.ID
			isLeader = true
			if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				provider, model, agentID, agentSlug = lead.Provider, lead.Model, lead.ID, lead.Slug
			}
		}
	} else if agentID != "" {
		if a, ok := resolveAgentForIssue(ctx, "agent", agentID); ok {
			agentID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
	} else if iss.Assignee != nil && strings.TrimSpace(*iss.Assignee) != "" {
		if a, ok := resolveAgentForIssue(ctx, iss.AssigneeType, *iss.Assignee); ok {
			agentID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
		if strings.ToLower(strings.TrimSpace(iss.AssigneeType)) == "squad" {
			squadID = agentID
			isLeader = true
		}
	}
	if agentSlug == "" {
		agentSlug = "builder"
	}
	boardID, err := ensureIssueBoard(ctx, repoPath)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	brief := "Issue " + issueID + " wakeup (" + trigger + "): " + strings.TrimSpace(w.Instruction)
	job, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "Issue " + issueID + " wakeup", RepoPath: repoPath,
		Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued,
		IssueID: issueID, Agent: "agent:" + agentSlug,
		AgentProfileID: agentID, SquadID: squadID, IsLeaderRun: isLeader,
		TriggerKind: "wakeup", TriggerRefID: w.ID,
		SessionID: "issue-" + issueID, Provider: provider, Model: model,
	})
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	sum := sha256.Sum256([]byte(brief))
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: agentID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	return job, nil
}

// EvaluateChildStageBarrier wakes the parent assignee when a stage completes.
func EvaluateChildStageBarrier(ctx context.Context, repoPath, closedIssueID string) error {
	repoPath = strings.TrimSpace(repoPath)
	closedIssueID = strings.TrimSpace(closedIssueID)
	if repoPath == "" || closedIssueID == "" {
		return nil
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return nil
	}
	defer closeQuiet(st)
	closed, err := st.Show(ctx, closedIssueID)
	if err != nil {
		return nil
	}
	parentID := ""
	if closed.ParentID != nil {
		parentID = strings.TrimSpace(*closed.ParentID)
	}
	if parentID == "" {
		return nil
	}
	parent, err := st.Show(ctx, parentID)
	if err != nil {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(parent.Status), "backlog") {
		return nil
	}
	// Re-show closed to get fresh stage in case Show normalizes.
	stage := closed.Stage
	children := parent.Children
	if len(children) == 0 {
		// Fall back: list by parent.
		listed, lerr := st.ListFiltered(ctx, issuestoreListFilter(parentID))
		if lerr != nil || len(listed) == 0 {
			return nil
		}
		for _, c := range listed {
			children = append(children, issueRefOf(c))
		}
	}
	allStageDone := true
	hasNextBacklog := false
	allDone := true
	for _, c := range children {
		done := strings.EqualFold(strings.TrimSpace(c.Status), "done") || strings.EqualFold(strings.TrimSpace(c.Status), "cancelled")
		if !done {
			allDone = false
		}
		// Need full child to compare stage; fetch.
		full, ferr := st.Show(ctx, c.ID)
		if ferr != nil {
			allStageDone = false
			continue
		}
		if full.Stage == stage && !done {
			allStageDone = false
		}
		if full.Stage == stage+1 && strings.EqualFold(strings.TrimSpace(full.Status), "backlog") {
			hasNextBacklog = true
		}
	}
	ownerType, ownerID := "", ""
	if parent.Assignee != nil {
		ownerType, ownerID = strings.ToLower(strings.TrimSpace(parent.AssigneeType)), strings.TrimSpace(*parent.Assignee)
	}
	if ownerType == "" {
		// Fall back to squad lead via project lead.
		if lead, lerr := ResolveProjectLead(repoPath); lerr == nil && strings.TrimSpace(lead.ID) != "" {
			ownerType, ownerID = strings.ToLower(strings.TrimSpace(lead.Type)), strings.TrimSpace(lead.ID)
			if ownerType == "" {
				ownerType = "agent"
			}
		}
	}
	if ownerType == "" || ownerType == "human" {
		return nil
	}
	shouldWake := (allStageDone && hasNextBacklog) || allDone
	if !shouldWake {
		return nil
	}
	note := fmt.Sprintf("Stage %d complete; next stage ready for promotion", stage)
	if allDone {
		note = "All sub-issues closed; synthesize and move parent to in_review"
	}
	_, _ = st.Note(ctx, parentID, "System wakeup: "+note)
	// Enqueue a wakeup job via synthetic rule (no persistence needed for system barrier).
	w := canvasstore.IssueWakeup{ID: "system-stage", RepoPath: repoPath, IssueID: parentID, Kind: "event", Instruction: note}
	if ownerType == "squad" {
		w.SquadID = ownerID
	} else {
		w.AgentID = ownerID
	}
	_, _ = enqueueWakeupJob(ctx, w, "stage_barrier")
	return nil
}

// EvaluateBlockerCleared wakes issues whose blockers are all closed.
func EvaluateBlockerCleared(ctx context.Context, repoPath, closedIssueID string) error {
	repoPath = strings.TrimSpace(repoPath)
	closedIssueID = strings.TrimSpace(closedIssueID)
	if repoPath == "" || closedIssueID == "" {
		return nil
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return nil
	}
	defer closeQuiet(st)
	issues, err := st.ListFiltered(ctx, openListFilter())
	if err != nil {
		return nil
	}
	for _, iss := range issues {
		if strings.EqualFold(strings.TrimSpace(iss.Status), "backlog") || strings.EqualFold(strings.TrimSpace(iss.Status), "done") || strings.EqualFold(strings.TrimSpace(iss.Status), "cancelled") {
			continue
		}
		full, ferr := st.Show(ctx, iss.ID)
		if ferr != nil || len(full.Blockers) == 0 {
			continue
		}
		allClosed := true
		mentionsClosed := false
		for _, b := range full.Blockers {
			if strings.TrimSpace(b.ID) == closedIssueID {
				mentionsClosed = true
			}
			if !strings.EqualFold(strings.TrimSpace(b.Status), "done") && !strings.EqualFold(strings.TrimSpace(b.Status), "cancelled") {
				allClosed = false
			}
		}
		if !mentionsClosed || !allClosed {
			continue
		}
		at := strings.ToLower(strings.TrimSpace(full.AssigneeType))
		if at != "agent" && at != "squad" {
			continue
		}
		if full.Assignee == nil || strings.TrimSpace(*full.Assignee) == "" {
			continue
		}
		_, _ = st.Note(ctx, full.ID, "System wakeup: all blockers cleared")
		w := canvasstore.IssueWakeup{ID: "system-blocker", RepoPath: repoPath, IssueID: full.ID, Kind: "event", Instruction: "All blockers cleared; resume work"}
		if at == "squad" {
			w.SquadID = strings.TrimSpace(*full.Assignee)
		} else {
			w.AgentID = strings.TrimSpace(*full.Assignee)
		}
		_, _ = enqueueWakeupJob(ctx, w, "blocker_cleared")
	}
	return nil
}

func openListFilter() issuestore.ListFilter { return issuestore.ListFilter{} }

func issuestoreListFilter(parentID string) issuestore.ListFilter {
	return issuestore.ListFilter{ParentID: parentID}
}

func issueRefOf(c issuestore.Issue) issuestore.IssueRef {
	return issuestore.IssueRef{ID: c.ID, Title: c.Title, Status: c.Status, Kind: c.Kind, Priority: c.Priority}
}

// EnqueueWakeupNow enqueues a wakeup job immediately (manual trigger).
func EnqueueWakeupNow(ctx context.Context, w canvasstore.IssueWakeup) (canvasstore.QueueJob, error) {
	return enqueueWakeupJob(ctx, w, "manual")
}
