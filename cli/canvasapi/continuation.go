package canvasapi

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// MaxAutoContinueTurns caps consecutive automatic continuation turns without a
// human user message (E9). Reset to 0 on every human send.
const MaxAutoContinueTurns = 3

// BuildRunSummary is the compact per-run digest a continuation turn carries.
type BuildRunSummary struct {
	RunID      string `json:"run_id"`
	Status     string `json:"status"`
	Title      string `json:"title,omitempty"`
	ErrorText  string `json:"error_text,omitempty"`
	DiffStat   string `json:"diff_stat,omitempty"`
	JobsTotal  int    `json:"jobs_total,omitempty"`
	JobsDone   int    `json:"jobs_done,omitempty"`
	JobsFailed int    `json:"jobs_failed,omitempty"`
}

// ChatContinuationService wakes origin chat threads when scheduler runs or
// delegated tasks finish (E3, E9, E10, E11). It persists an idempotent system
// summary, enforces the auto-continue gate + 3-turn circuit breaker, enqueues
// a source='continuation' item with a deterministic dedupe key, and triggers a
// drain when the thread is idle.
type ChatContinuationService struct {
	emit         EmitFunc
	triggerDrain func(boardID, sessionID string)
}

// NewChatContinuationService builds a continuation service. Either callback
// may be nil (unit tests pass a recording emit and no-op drain).
func NewChatContinuationService(emit EmitFunc, triggerDrain func(boardID, sessionID string)) *ChatContinuationService {
	return &ChatContinuationService{emit: emit, triggerDrain: triggerDrain}
}

// OnRunFinished records a build_run_summary for a scheduler run and, when the
// session gate allows, enqueues one continuation turn. Idempotent on runID.
func (s *ChatContinuationService) OnRunFinished(
	ctx context.Context,
	boardID, originSessionID, runID string,
	summary BuildRunSummary,
) error {
	originSessionID = strings.TrimSpace(originSessionID)
	runID = strings.TrimSpace(runID)
	if originSessionID == "" || runID == "" {
		return fmt.Errorf("fabrik: origin session id and run id are required")
	}
	body := formatRunSummaryBody(runID, summary)
	return s.maybeContinue(ctx, boardID, originSessionID, "cont:run:"+runID, body)
}

// OnDelegatedTaskFinished records a delegate_result for a finished delegated
// task and, when the session gate allows, enqueues one continuation turn.
// Idempotent on taskID.
func (s *ChatContinuationService) OnDelegatedTaskFinished(
	ctx context.Context,
	boardID, parentSessionID, taskID string,
) error {
	parentSessionID = strings.TrimSpace(parentSessionID)
	taskID = strings.TrimSpace(taskID)
	if parentSessionID == "" || taskID == "" {
		return fmt.Errorf("fabrik: parent session id and task id are required")
	}
	summary := ""
	if task, err := canvasstore.GetDelegatedTask(ctx, taskID); err == nil {
		summary = formatDelegateSummaryBody(task)
	} else {
		summary = "Delegated task " + taskID + " finished."
	}
	return s.maybeContinue(ctx, boardID, parentSessionID, "cont:task:"+taskID, summary)
}

func formatRunSummaryBody(runID string, summary BuildRunSummary) string {
	status := strings.TrimSpace(summary.Status)
	if status == "" {
		status = "finished"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Build run %s %s.", runID, status)
	if t := strings.TrimSpace(summary.Title); t != "" {
		fmt.Fprintf(&b, " %s", t)
	}
	if summary.JobsTotal > 0 {
		fmt.Fprintf(&b, " (%d/%d done", summary.JobsDone, summary.JobsTotal)
		if summary.JobsFailed > 0 {
			fmt.Fprintf(&b, ", %d failed", summary.JobsFailed)
		}
		b.WriteString(")")
	}
	if e := strings.TrimSpace(summary.ErrorText); e != "" {
		fmt.Fprintf(&b, " First error: %s", truncateFirstLine(e, 240))
	}
	if d := strings.TrimSpace(summary.DiffStat); d != "" {
		fmt.Fprintf(&b, "\nDiff: %s", truncateFirstLine(d, 400))
	}
	return b.String()
}

func formatDelegateSummaryBody(task canvasstore.DelegatedTask) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Delegated task %s (%s) %s.", task.ID, strings.TrimSpace(task.Agent), strings.TrimSpace(task.Status))
	if s := strings.TrimSpace(task.Summary); s != "" {
		fmt.Fprintf(&b, " %s", truncateFirstLine(s, 400))
	}
	if e := strings.TrimSpace(task.ErrorText); e != "" {
		fmt.Fprintf(&b, " Error: %s", truncateFirstLine(e, 240))
	}
	return b.String()
}

func truncateFirstLine(s string, max int) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	runes := []rune(line)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return line
}

// maybeContinue persists the summary, enforces the gate, and enqueues one
// idempotent continuation turn when allowed.
func (s *ChatContinuationService) maybeContinue(
	ctx context.Context,
	boardID, sessionID, dedupeKey, summaryBody string,
) error {
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return err
	}
	if _, err = canvasstore.AppendChatMessage(ctx, sessionID, "system", summaryBody, "", ""); err != nil {
		return err
	}
	if !sess.AutoContinue || sess.QueuePaused || strings.TrimSpace(sess.ArchivedAt) != "" {
		return nil
	}
	maxTurns := effectiveMaxAutoContinue()
	if maxTurns > 0 && sess.AutoContinueCount >= maxTurns {
		notice := fmt.Sprintf(
			"Auto-continue paused after %d automatic turns without a human message. Send a message or press Continue.",
			maxTurns,
		)
		if _, nerr := canvasstore.AppendChatMessage(ctx, sessionID, "system", notice, "", ""); nerr != nil {
			log.Printf("canvasapi: persist auto-continue pause notice for %s: %v", sessionID, nerr)
		}
		s.emitEvent(CanvasEventChatContinuation, boardID, sessionID, map[string]any{
			"paused_reason": "circuit_breaker",
			"dedupe_key":    dedupeKey,
		})
		return nil
	}
	body := "Automatic follow-up: " + summaryBody + " Continue the thread with the next step."
	_, inserted, err := canvasstore.EnqueueChatMessageWithOptions(ctx, sessionID, body, "", "continuation", dedupeKey)
	if err != nil {
		return err
	}
	if !inserted {
		return nil // duplicate notification: never enqueue twice
	}
	if cerr := canvasstore.IncrementACPSessionAutoContinueCount(ctx, sessionID); cerr != nil {
		log.Printf("canvasapi: count auto-continue turn for %s: %v", sessionID, cerr)
	}
	s.emitEvent(CanvasEventChatContinuation, boardID, sessionID, map[string]any{"dedupe_key": dedupeKey})
	if !GetActiveChatTurn(sessionID).Active && s.triggerDrain != nil {
		s.triggerDrain(boardID, sessionID)
	}
	return nil
}

func (s *ChatContinuationService) emitEvent(name, boardID, sessionID string, payload map[string]any) {
	if s.emit == nil {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	s.emit(name, boardID, sessionID, payload)
}

// SetSessionAutoContinue toggles automatic continuation wakes for a session.
func SetSessionAutoContinue(boardID, sessionID string, enabled bool) (*ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return nil, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(boardID) != "" && strings.TrimSpace(sess.BoardID) != strings.TrimSpace(boardID) {
		return nil, fmt.Errorf("fabrik: session %s does not belong to board %s", sid, strings.TrimSpace(boardID))
	}
	if err = canvasstore.SetACPSessionAutoContinue(ctx, sid, enabled); err != nil {
		return nil, err
	}
	updated, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// resetAutoContinueOnHumanSend clears the consecutive auto-turn counter for a
// human user message (source "user" or empty). Continuation enqueues bypass
// this helper so automatic turns keep counting.
func resetAutoContinueOnHumanSend(sessionID, source string) {
	src := strings.ToLower(strings.TrimSpace(source))
	if src != "" && src != "user" {
		return
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	// Best-effort: a missed reset only delays the circuit breaker by one turn.
	if err := canvasstore.ResetACPSessionAutoContinueCount(background(), sid); err != nil {
		log.Printf("canvasapi: reset auto-continue counter for %s: %v", sid, err)
	}
}
