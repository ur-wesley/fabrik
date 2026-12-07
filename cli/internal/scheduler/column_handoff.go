package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ErrWorkflowStepMoved is returned when a stale run tries to move an issue
// away from its bound workflow step.
var ErrWorkflowStepMoved = errors.New("workflow_step_moved: run workflow step no longer matches issue status")

// colRule aliases the store handoff rule for internal lookup.
type colRule = store.ColumnHandoffRule

// CheckWorkflowStepGuard rejects stale-step transitions.
func CheckWorkflowStepGuard(ctx context.Context, repoPath, issueID, runWorkflowStep string) error {
	step := strings.TrimSpace(runWorkflowStep)
	if step == "" {
		return nil
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return err
	}
	defer closeQuiet(st)
	iss, err := st.Get(ctx, strings.TrimSpace(issueID))
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(iss.Status), step) {
		return ErrWorkflowStepMoved
	}
	return nil
}

// ColumnHandoffResult is the outcome of EvaluateColumnHandoff.
type ColumnHandoffResult struct {
	Applied bool               `json:"applied"`
	Rule    string             `json:"rule,omitempty"`
	Job     canvasstore.QueueJob `json:"job,omitempty"`
	Note    string             `json:"note,omitempty"`
}

// EvaluateColumnHandoff applies the workflow handoff rule for newStatus.
// cancelPreviousActive cancels prior queued/running issue jobs when true.
func EvaluateColumnHandoff(ctx context.Context, repoPath, issueID, newStatus string, cancelPreviousActive bool) (ColumnHandoffResult, error) {
	repoPath = strings.TrimSpace(repoPath)
	issueID = strings.TrimSpace(issueID)
	newStatus = strings.ToLower(strings.TrimSpace(newStatus))
	if repoPath == "" || issueID == "" || newStatus == "" {
		return ColumnHandoffResult{}, fmt.Errorf("fabrik: repo, issue and status are required")
	}
	rule, ok, err := loadColumnHandoffRule(repoPath, newStatus)
	if err != nil || !ok {
		return ColumnHandoffResult{Applied: false}, err
	}
	ht := strings.ToLower(strings.TrimSpace(rule.HandlerType))
	if ht == "" || ht == "none" || ht == "human" {
		return ColumnHandoffResult{Applied: true, Rule: newStatus, Note: "no agent run (handler " + ht + ")"}, nil
	}
	agentID, squadID, agentSlug, provider, model := "", "", "", "", ""
	isLeader := false
	switch ht {
	case "project_lead":
		lead, lerr := ResolveProjectLead(repoPath)
		if lerr != nil || strings.TrimSpace(lead.ID) == "" {
			return ColumnHandoffResult{Applied: false}, fmt.Errorf("fabrik: project_lead not configured")
		}
		lt := strings.ToLower(strings.TrimSpace(lead.Type))
		if lt == "" {
			lt = "agent"
		}
		if lt == "squad" {
			ht = "squad"
			sq, serr := canvasstore.GetSquad(ctx, strings.TrimSpace(lead.ID))
			if serr != nil {
				var serr2 error
				sq, serr2 = canvasstore.GetSquadBySlug(ctx, strings.TrimSpace(lead.ID))
				if serr2 != nil {
					return ColumnHandoffResult{}, serr
				}
			}
			squadID = sq.ID
			isLeader = true
			if leadAgent, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				provider, model, agentID, agentSlug = leadAgent.Provider, leadAgent.Model, leadAgent.ID, leadAgent.Slug
			}
		} else {
			ht = "agent"
			a, ok := resolveAgentForIssue(ctx, "agent", strings.TrimSpace(lead.ID))
			if !ok {
				return ColumnHandoffResult{}, fmt.Errorf("fabrik: unknown project lead %q", lead.ID)
			}
			agentID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
	case "agent":
		a, ok := resolveAgentForIssue(ctx, "agent", strings.TrimSpace(rule.HandlerID))
		if !ok {
			return ColumnHandoffResult{}, fmt.Errorf("fabrik: unknown agent %q", rule.HandlerID)
		}
		agentID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
	case "squad":
		sq, serr := canvasstore.GetSquad(ctx, strings.TrimSpace(rule.HandlerID))
		if serr != nil {
			var serr2 error
			sq, serr2 = canvasstore.GetSquadBySlug(ctx, strings.TrimSpace(rule.HandlerID))
			if serr2 != nil {
				return ColumnHandoffResult{}, serr
			}
		}
		squadID = sq.ID
		isLeader = true
		if leadAgent, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
			provider, model, agentID, agentSlug = leadAgent.Provider, leadAgent.Model, leadAgent.ID, leadAgent.Slug
		}
	default:
		return ColumnHandoffResult{Applied: false}, fmt.Errorf("fabrik: unknown handler type %q", rule.HandlerType)
	}
	if agentSlug == "" {
		agentSlug = "builder"
	}
	// Assign the issue to the handoff owner.
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	defer closeQuiet(st)
	ownerType, ownerID := ht, agentID
	if squadID != "" {
		ownerType, ownerID = "squad", squadID
	}
	if _, aerr := st.Assign(ctx, issueID, ownerType, ownerID, "column-handoff"); aerr != nil {
		return ColumnHandoffResult{}, aerr
	}
	if cancelPreviousActive {
		if jobs, jerr := canvasstore.ListQueueJobsByIssue(ctx, repoPath, issueID); jerr == nil {
			for _, j := range jobs {
				if j.Status == canvasstore.QueueStatusQueued || j.Status == canvasstore.QueueStatusRunning {
					_, _, _ = canvasstore.CancelQueueJobIfActive(ctx, j.ID, "column handoff superseded")
				}
			}
		}
	}
	boardID, err := ensureIssueBoard(ctx, repoPath)
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	prompt := strings.TrimSpace(rule.Prompt)
	brief := "[Project workflow] step=" + newStatus + " issue=" + issueID
	if prompt != "" {
		brief += "\n" + prompt
	}
	brief += "\non_done: " + strings.TrimSpace(rule.OnDoneStatus) + " on_reject: " + strings.TrimSpace(rule.OnRejectStatus)
	job, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "Workflow handoff: " + issueID + " -> " + newStatus, RepoPath: repoPath,
		Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued,
		IssueID: issueID, Agent: "agent:" + agentSlug,
		AgentProfileID: agentID, SquadID: squadID, IsLeaderRun: isLeader,
		TriggerKind: "column_handoff", TriggerRefID: newStatus, WorkflowStep: newStatus,
		SessionID: "issue-" + issueID, Provider: provider, Model: model,
	})
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	sum := sha256.Sum256([]byte(brief))
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: agentID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	return ColumnHandoffResult{Applied: true, Rule: newStatus, Job: job}, nil
}

func loadColumnHandoffRule(repoPath, newStatus string) (colRule, bool, error) {
	cfg, err := store.LoadProjectConfig(strings.TrimSpace(repoPath))
	if err != nil {
		return colRule{}, false, nil
	}
	want := strings.ToLower(strings.TrimSpace(newStatus))
	for _, h := range cfg.Workflow.Handoffs {
		if strings.ToLower(strings.TrimSpace(h.Status)) == want {
			return h, true, nil
		}
	}
	return colRule{}, false, nil
}
