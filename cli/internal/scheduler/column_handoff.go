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
type ColumnHandoffResult struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	Applied bool                 `json:"applied"`
	Rule    string               `json:"rule,omitempty"`
	Job     canvasstore.QueueJob `json:"job,omitempty"`
	Note    string               `json:"note,omitempty"`
}

// EvaluateColumnHandoff applies the workflow handoff rule for newStatus.
// cancelPreviousActive cancels prior queued/running issue jobs when true.
// handoffOwner is the run owner a workflow handoff rule resolves to.
type handoffOwner struct {
	handlerType string
	agentID     string
	agentSlug   string
	squadID     string
	provider    string
	model       string
	isLeader    bool
}

// resolveHandoffOwner maps a handoff rule (or the project lead it defers to) onto
// the agent or squad that should run the next step.
func resolveHandoffOwner(ctx context.Context, repoPath string, rule colRule) (handoffOwner, error) {
	switch strings.ToLower(strings.TrimSpace(rule.HandlerType)) {
	case "project_lead":
		return resolveProjectLeadOwner(ctx, repoPath)
	case "agent":
		a, ok := resolveAgentForIssue(ctx, "agent", strings.TrimSpace(rule.HandlerID))
		if !ok {
			return handoffOwner{}, fmt.Errorf("fabrik: unknown agent %q", rule.HandlerID)
		}
		return agentOwner(a), nil
	case "squad":
		return squadOwner(ctx, strings.TrimSpace(rule.HandlerID))
	default:
		return handoffOwner{}, fmt.Errorf("fabrik: unknown handler type %q", rule.HandlerType)
	}
}

// resolveProjectLeadOwner resolves the project lead, which may itself be a squad.
func resolveProjectLeadOwner(ctx context.Context, repoPath string) (handoffOwner, error) {
	lead, lerr := ResolveProjectLead(repoPath)
	if lerr != nil || strings.TrimSpace(lead.ID) == "" {
		return handoffOwner{}, fmt.Errorf("fabrik: project_lead not configured")
	}
	if strings.ToLower(strings.TrimSpace(lead.Type)) == "squad" {
		return squadOwner(ctx, strings.TrimSpace(lead.ID))
	}
	a, ok := resolveAgentForIssue(ctx, "agent", strings.TrimSpace(lead.ID))
	if !ok {
		return handoffOwner{}, fmt.Errorf("fabrik: unknown project lead %q", lead.ID)
	}
	return agentOwner(a), nil
}

// squadOwner resolves a squad id-or-slug and adopts its leader agent for the run.
func squadOwner(ctx context.Context, id string) (handoffOwner, error) {
	sq, serr := canvasstore.GetSquad(ctx, id)
	if serr != nil {
		bySlug, serr2 := canvasstore.GetSquadBySlug(ctx, id)
		if serr2 != nil {
			return handoffOwner{}, serr
		}
		sq = bySlug
	}
	owner := handoffOwner{handlerType: "squad", squadID: sq.ID, isLeader: true}
	if leadAgent, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
		owner.provider, owner.model = leadAgent.Provider, leadAgent.Model
		owner.agentID, owner.agentSlug = leadAgent.ID, leadAgent.Slug
	}
	return owner, nil
}

func agentOwner(a canvasstore.AgentProfile) handoffOwner {
	return handoffOwner{
		handlerType: "agent",
		agentID:     a.ID,
		agentSlug:   a.Slug,
		provider:    a.Provider,
		model:       a.Model,
	}
}

// cancelSupersededJobs stops the queued/running jobs a new handoff replaces.
func cancelSupersededJobs(ctx context.Context, repoPath, issueID string) {
	jobs, jerr := canvasstore.ListQueueJobsByIssue(ctx, repoPath, issueID)
	if jerr != nil {
		return
	}
	for _, j := range jobs {
		if j.Status == canvasstore.QueueStatusQueued || j.Status == canvasstore.QueueStatusRunning {
			//nolint:errcheck // best-effort cancel; the caller continues either way.
			_, _, _ = canvasstore.CancelQueueJobIfActive(ctx, j.ID, "column handoff superseded")
		}
	}
}

func EvaluateColumnHandoff(ctx context.Context, repoPath, issueID, newStatus string,
	cancelPreviousActive bool) (ColumnHandoffResult, error) {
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
	owner, err := resolveHandoffOwner(ctx, repoPath, rule)
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	agentSlug := owner.agentSlug
	if agentSlug == "" {
		agentSlug = "builder"
	}
	// Assign the issue to the handoff owner.
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	defer closeQuiet(st)
	ownerType, ownerID := owner.handlerType, owner.agentID
	if owner.squadID != "" {
		ownerType, ownerID = "squad", owner.squadID
	}
	if _, aerr := st.Assign(ctx, issueID, ownerType, ownerID, "column-handoff"); aerr != nil {
		return ColumnHandoffResult{}, aerr
	}
	if cancelPreviousActive {
		cancelSupersededJobs(ctx, repoPath, issueID)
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
		AgentProfileID: owner.agentID, SquadID: owner.squadID, IsLeaderRun: owner.isLeader,
		TriggerKind: "column_handoff", TriggerRefID: newStatus, WorkflowStep: newStatus,
		SessionID: "issue-" + issueID, Provider: owner.provider, Model: owner.model,
	})
	if err != nil {
		return ColumnHandoffResult{}, err
	}
	sum := sha256.Sum256([]byte(brief))
	//nolint:errcheck // receipt capture is best-effort.
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: owner.agentID, SquadID: owner.squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	return ColumnHandoffResult{Applied: true, Rule: newStatus, Job: job}, nil
}

func loadColumnHandoffRule(repoPath, newStatus string) (colRule, bool, error) {
	cfg, err := store.LoadProjectConfig(strings.TrimSpace(repoPath))
	if err != nil {
		// No readable project config means no handoff rule applies.
		return colRule{}, false, nil //nolint:nilerr // a missing config is "no rule", not a failure.
	}
	want := strings.ToLower(strings.TrimSpace(newStatus))
	for _, h := range cfg.Workflow.Handoffs {
		if strings.ToLower(strings.TrimSpace(h.Status)) == want {
			return h, true, nil
		}
	}
	return colRule{}, false, nil
}
