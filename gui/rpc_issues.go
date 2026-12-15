package main

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
)

// IssueService exposes Fabrik issue management over Wails RPC.
type IssueService struct {
	client *issues.Client
	emit   events.Emitter
	ctx    context.Context
}

func (s *IssueService) bgCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *IssueService) emitIssue(repo, name string, payload map[string]any) {
	if s == nil || s.emit == nil {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload["repo_path"]; !ok {
		payload["repo_path"] = repo
	}
	s.emit.Emit(name, payload)
}

func (s *IssueService) List(repo string) ([]Issue, error) {
	return s.client.List(repo)
}

func (s *IssueService) Ready(repo string) ([]string, error) {
	return s.client.Ready(repo)
}

func (s *IssueService) Show(repo, id string) (*IssueDetail, error) {
	return s.client.Show(repo, id)
}

func (s *IssueService) Create(repo, title, body, acceptance, kind string, priority int) (*Issue, error) {
	iss, err := s.client.Create(repo, issues.CreateInput{
		Title:      title,
		Body:       body,
		Acceptance: acceptance,
		Kind:       kind,
		Priority:   priority,
	})
	if err == nil && iss != nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:      "issue.created",
			RepoPath:  repo,
			IssueID:   iss.ID,
			IssueKind: iss.Kind,
			Priority:  iss.Priority,
		})
	}
	return iss, err
}

func (s *IssueService) CreateTicket(repo string, in issues.CreateInput) (*Issue, error) {
	iss, err := s.client.Create(repo, in)
	if err == nil && iss != nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:      "issue.created",
			RepoPath:  repo,
			IssueID:   iss.ID,
			IssueKind: iss.Kind,
			Priority:  iss.Priority,
		})
	}
	return iss, err
}

func (s *IssueService) Transition(repo, id, status, note, by string, force bool) (*Issue, error) {
	iss, err := s.client.Transition(repo, id, status, note, by, force)
	if err == nil && iss != nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.status_changed",
			RepoPath: repo,
			IssueID:  id,
		})
		s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id, "status": status})
		// Phase 4A: column handoffs on clean status changes.
		if res, herr := canvasapi.EvaluateColumnHandoff(s.bgCtx(), repo, id, status, true); herr == nil && res.Applied {
			s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id, "handoff": res.Rule})
		}
	}
	return iss, err
}

func (s *IssueService) Update(repo, id string, in issues.UpdateInput) (*Issue, error) {
	return s.client.Update(repo, id, in)
}

func (s *IssueService) Claim(repo, id, by string, force bool) error {
	err := s.client.Claim(repo, id, by, force)
	if err == nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.claimed",
			RepoPath: repo,
			IssueID:  id,
		})
	}
	return err
}

func (s *IssueService) Unclaim(repo, id, by string, force bool) error {
	return s.client.Unclaim(repo, id, by, force)
}

func (s *IssueService) Close(repo, id, reason, by string, force bool) error {
	err := s.client.Close(repo, id, reason, by, force)
	if err == nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.closed",
			RepoPath: repo,
			IssueID:  id,
		})
		// Phase 4A: disable wakeups + evaluate system barriers.
		_ = canvasapi.DisableWakeupsForIssue(s.bgCtx(), repo, id)
		_ = canvasapi.EvaluateChildStageBarrier(s.bgCtx(), repo, id)
		_ = canvasapi.EvaluateBlockerCleared(s.bgCtx(), repo, id)
	}
	return err
}

func (s *IssueService) AddDependency(repo, blocked, blocker, kind string) error {
	err := s.client.AddDependency(repo, blocked, blocker, kind)
	if err == nil {
		s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": blocked, "blocker_id": blocker})
	}
	return err
}

func (s *IssueService) AddComment(repo, id, body string) error {
	err := s.client.AddComment(repo, id, body)
	if err == nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.commented",
			RepoPath: repo,
			IssueID:  id,
		})
		s.emitIssue(repo, "issue-comment-added", map[string]any{"issue_id": id})
		s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id})
	}
	return err
}

// Assign sets assignee + assignee_type and emits assignment events.
func (s *IssueService) Assign(repo, id, assigneeType, assignee, by string) (*Issue, error) {
	iss, err := s.client.Assign(repo, id, assigneeType, assignee, by)
	if err != nil {
		return nil, err
	}
	canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
		Name:     "issue.assigned",
		RepoPath: repo,
		IssueID:  id,
	})
	s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id, "assignee": assignee, "assignee_type": assigneeType})
	return iss, nil
}

// PostComment posts a threaded comment with @mention metadata.
func (s *IssueService) PostComment(repo, id, body string, isNote bool, authorType, authorID, authorName string) (*Comment, error) {
	c, err := s.client.PostComment(repo, id, body, isNote, authorType, authorID, authorName)
	if err != nil {
		return nil, err
	}
	canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
		Name:     "issue.commented",
		RepoPath: repo,
		IssueID:  id,
	})
	s.emitIssue(repo, "issue-comment-added", map[string]any{"issue_id": id, "comment_id": c.ID})
	s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id})
	return c, nil
}

// PreviewCommentTriggers dry-runs comment routing.
func (s *IssueService) PreviewCommentTriggers(repo, id, body string, isNote bool) (*canvasapi.IssueTriggerPreview, error) {
	p, err := canvasapi.PreviewIssueCommentTriggers(s.bgCtx(), repo, id, body, isNote)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListIssueRuns lists queue jobs for an issue.
func (s *IssueService) ListIssueRuns(repo, id string) ([]CanvasQueueJob, error) {
	return sliceResult(canvasapi.ListIssueRuns(s.bgCtx(), repo, id))
}

// RetryIssueRun retries a job preserving worktree/session unless fresh.
func (s *IssueService) RetryIssueRun(jobID string, fresh bool) (*CanvasQueueJob, error) {
	return derefResult(canvasapi.RetryIssueRun(s.bgCtx(), strings.TrimSpace(jobID), fresh))
}

// SteerIssueRun delivers a mid-run supplement.
func (s *IssueService) SteerIssueRun(jobID, text string) error {
	return canvasapi.SteerIssueRun(s.bgCtx(), strings.TrimSpace(jobID), text)
}

// GetRunContextReceipt fetches a run's context receipt.
func (s *IssueService) GetRunContextReceipt(jobID string) (*canvasapi.RunContextReceipt, error) {
	r, err := canvasapi.GetRunContextReceipt(s.bgCtx(), strings.TrimSpace(jobID))
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// OpenOrCreateIssueChat returns a stable chat session anchor for an issue.
func (s *IssueService) OpenOrCreateIssueChat(repo, issueID, assignee string) (map[string]any, error) {
	sess, created, err := canvasapi.OpenIssueChat(s.bgCtx(), repo, issueID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"repo_path": repo, "issue_id": strings.TrimSpace(issueID), "assignee": strings.TrimSpace(assignee), "session_id": sess.ID, "board_id": sess.BoardID, "created": created}
	if created && s.emit != nil {
		s.emit.Emit(CanvasEventChatSessionCreated, CanvasChatSessionCreatedEvent{SessionID: sess.ID, BoardID: sess.BoardID, RepoPath: repo, Title: sess.Title, Provider: sess.Provider})
	}
	s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": strings.TrimSpace(issueID), "chat_opened": true})
	return out, nil
}

// ListWakeups lists wakeup rules for an issue.
func (s *IssueService) ListWakeups(repo, id string) ([]canvasapi.IssueWakeup, error) {
	return sliceResult(canvasapi.ListIssueWakeups(s.bgCtx(), repo, id))
}

// CreateWakeup creates a wakeup rule.
func (s *IssueService) CreateWakeup(repo, id, kind, configJSON, instruction, agentID, squadID string) (*canvasapi.IssueWakeup, error) {
	w, err := canvasapi.CreateIssueWakeup(s.bgCtx(), canvasapi.IssueWakeupInput{
		RepoPath: repo, IssueID: strings.TrimSpace(id), Kind: kind,
		TriggerConfigJSON: configJSON, Instruction: instruction,
		AgentID: agentID, SquadID: squadID,
	})
	if err != nil {
		return nil, err
	}
	s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id, "wakeup": w.ID})
	return &w, nil
}

// ToggleWakeup enables/disables a wakeup.
func (s *IssueService) ToggleWakeup(repo, wakeupID string, enabled bool) (*canvasapi.IssueWakeup, error) {
	w, err := canvasapi.ToggleIssueWakeup(s.bgCtx(), strings.TrimSpace(wakeupID), enabled)
	if err != nil {
		return nil, err
	}
	s.emitIssue(repo, "issue-updated", map[string]any{"wakeup_id": wakeupID})
	return &w, nil
}

// TriggerWakeupNow fires a wakeup immediately.
func (s *IssueService) TriggerWakeupNow(repo, wakeupID, note string) error {
	w, err := canvasapi.GetIssueWakeup(s.bgCtx(), strings.TrimSpace(wakeupID))
	if err != nil {
		return err
	}
	job, err := canvasapi.EnqueueWakeupNow(s.bgCtx(), w)
	if err != nil {
		return err
	}
	_, _ = canvasapi.RecordWakeupRun(s.bgCtx(), w.ID, job.ID, "triggered_manual", note)
	s.emitIssue(repo, "issue-wakeup-fired", map[string]any{"wakeup_id": w.ID, "issue_id": w.IssueID, "job_id": job.ID})
	return nil
}

// DeleteWakeup removes a wakeup rule.
func (s *IssueService) DeleteWakeup(repo, wakeupID string) error {
	if err := canvasapi.DeleteIssueWakeup(s.bgCtx(), strings.TrimSpace(wakeupID)); err != nil {
		return err
	}
	s.emitIssue(repo, "issue-updated", map[string]any{"wakeup_id": wakeupID, "deleted": true})
	return nil
}

// ListWakeupRuns lists firing history.
func (s *IssueService) ListWakeupRuns(repo, wakeupID string) ([]canvasapi.IssueWakeupRun, error) {
	return sliceResult(canvasapi.ListWakeupRuns(s.bgCtx(), strings.TrimSpace(wakeupID)))
}

// TriggerColumnHandoff manually applies the column handoff for an issue status.
func (s *IssueService) TriggerColumnHandoff(repo, id, status string) (map[string]any, error) {
	res, err := canvasapi.EvaluateColumnHandoff(s.bgCtx(), repo, id, status, true)
	if err != nil {
		return nil, err
	}
	s.emitIssue(repo, "issue-updated", map[string]any{"issue_id": id, "handoff": res.Rule})
	return map[string]any{"applied": res.Applied, "rule": res.Rule, "job_id": res.Job.ID}, nil
}
