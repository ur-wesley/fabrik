package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// TriggerPreviewTarget is one wake target for PreviewCommentTriggers.
type TriggerPreviewTarget struct {
	Kind             string `json:"kind"`
	ID               string `json:"id"`
	Slug             string `json:"slug"`
	Reason           string `json:"reason"`
	Available        bool   `json:"available"`
	ActiveJobID      string `json:"active_job_id,omitempty"`
	SupportsLiveSteer bool  `json:"supports_live_steer"`
}

// TriggerPreview is the dry-run resolver result.
type TriggerPreview struct {
	IssueID string                 `json:"issue_id"`
	Targets []TriggerPreviewTarget `json:"targets"`
	Reasons []string               `json:"reasons"`
}

// DispatchCommentOptions controls DispatchIssueComment delivery.
type DispatchCommentOptions struct {
	AuthorType   string
	AuthorID     string
	SourceRunID  string
	SkipTargets  []string
	DeliveryMode string
}

func ensureIssueBoard(ctx context.Context, repoPath string) (string, error) {
	repoPath = strings.TrimSpace(repoPath)
	db, err := canvasstore.DB(ctx)
	if err != nil {
		return "", err
	}
	canvasstore.CloseDB(db)
	// Find a project with this repo path; create on demand.
	projs, err := canvasstore.ListProjects(ctx)
	if err != nil {
		return "", err
	}
	var projID string
	for _, p := range projs {
		if p.RepoPath != nil && strings.TrimSpace(*p.RepoPath) == repoPath {
			projID = p.ID
			break
		}
	}
	if projID == "" {
		p, cerr := canvasstore.CreateProject(ctx, repoPath, repoPath)
		if cerr != nil {
			return "", cerr
		}
		projID = p.ID
	}
	boards, err := canvasstore.ListBoards(ctx, projID)
	if err != nil {
		return "", err
	}
	if len(boards) > 0 {
		return boards[0].ID, nil
	}
	b, err := canvasstore.CreateBoard(ctx, projID, "Issues")
	if err != nil {
		return "", err
	}
	return b.ID, nil
}

func openIssueStoreFor(repoPath string, ctx context.Context) (*issuestore.Store, error) {
	return issuestore.Open(ctx, repoPath)
}

func resolveAgentForIssue(ctx context.Context, assigneeType, assigneeID string) (canvasstore.AgentProfile, bool) {
	assigneeID = strings.TrimSpace(assigneeID)
	if assigneeID == "" || strings.ToLower(strings.TrimSpace(assigneeType)) == "human" {
		return canvasstore.AgentProfile{}, false
	}
	if a, err := canvasstore.GetAgent(ctx, assigneeID); err == nil {
		return a, true
	}
	if a, err := canvasstore.GetAgentBySlug(ctx, assigneeID); err == nil {
		return a, true
	}
	return canvasstore.AgentProfile{}, false
}

func agentProfileID(a canvasstore.AgentProfile) string {
	if strings.TrimSpace(a.ID) != "" {
		return a.ID
	}
	return a.Slug
}

// PreviewCommentTriggers is a pure dry-run resolver powering the trigger preview bar.
func PreviewCommentTriggers(ctx context.Context, repoPath, issueID, body string, isNote bool) (TriggerPreview, error) {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return TriggerPreview{}, fmt.Errorf("fabrik: issue id is required")
	}
	if isNote {
		return TriggerPreview{IssueID: issueID, Targets: []TriggerPreviewTarget{}}, nil
	}
	mentions := ParseMentions(body)
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return TriggerPreview{}, err
	}
	defer st.Close()
	iss, err := st.Get(ctx, issueID)
	if err != nil {
		return TriggerPreview{}, err
	}
	var out []TriggerPreviewTarget
	var reasons []string
	seen := map[string]bool{}
	addTarget := func(kind, id, slug, reason string) {
		key := kind + ":" + id
		if seen[key] {
			return
		}
		seen[key] = true
		avail := true
		if kind == "agent" {
			if a, aerr := canvasstore.GetAgent(ctx, id); aerr == nil {
				avail = strings.TrimSpace(a.ArchivedAt) == ""
			}
		}
		supports := kind == "agent"
		var activeJob string
		if jobs, jerr := canvasstore.ListQueueJobsByIssue(ctx, strings.TrimSpace(repoPath), issueID); jerr == nil {
			for _, j := range jobs {
				if j.Status != canvasstore.QueueStatusRunning && j.Status != canvasstore.QueueStatusQueued {
					continue
				}
				if kind == "agent" && strings.TrimSpace(j.AgentProfileID) == id {
					activeJob = j.ID
					break
				}
				if kind == "squad" && strings.TrimSpace(j.SquadID) == id {
					activeJob = j.ID
					break
				}
			}
		}
		out = append(out, TriggerPreviewTarget{Kind: kind, ID: id, Slug: slug, Reason: reason, Available: avail, ActiveJobID: activeJob, SupportsLiveSteer: supports && activeJob != ""})
		reasons = append(reasons, reason)
	}
	// Assignee target.
	if iss.Assignee != nil && strings.TrimSpace(*iss.Assignee) != "" && strings.ToLower(strings.TrimSpace(iss.AssigneeType)) != "human" && strings.TrimSpace(iss.AssigneeType) != "" {
		at := strings.ToLower(strings.TrimSpace(iss.AssigneeType))
		if at == "agent" {
			if a, ok := resolveAgentForIssue(ctx, "agent", *iss.Assignee); ok {
				addTarget("agent", a.ID, a.Slug, "assignee")
			} else {
				addTarget("agent", strings.TrimSpace(*iss.Assignee), strings.TrimSpace(*iss.Assignee), "assignee")
			}
		} else if at == "squad" {
			if sq, serr := canvasstore.GetSquad(ctx, strings.TrimSpace(*iss.Assignee)); serr == nil {
				addTarget("squad", sq.ID, sq.Slug, "assignee")
			} else if sq, serr := canvasstore.GetSquadBySlug(ctx, strings.TrimSpace(*iss.Assignee)); serr == nil {
				addTarget("squad", sq.ID, sq.Slug, "assignee")
			}
		}
	}
	// Mention targets.
	for _, m := range mentions {
		switch m.Kind {
		case "agent":
			if a, aerr := canvasstore.GetAgentBySlug(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			} else if a, aerr := canvasstore.GetAgent(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			}
		case "squad":
			if s, serr := canvasstore.GetSquadBySlug(ctx, m.Slug); serr == nil {
				addTarget("squad", s.ID, s.Slug, "mention")
			}
		case "":
			if a, aerr := canvasstore.GetAgentBySlug(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			} else if s, serr := canvasstore.GetSquadBySlug(ctx, m.Slug); serr == nil {
				addTarget("squad", s.ID, s.Slug, "mention")
			}
		}
	}
	if out == nil {
		out = []TriggerPreviewTarget{}
	}
	return TriggerPreview{IssueID: issueID, Targets: out, Reasons: reasons}, nil
}

// DispatchIssueAssigned enqueues a run for a non-backlog assigned issue.
func DispatchIssueAssigned(ctx context.Context, repoPath, issueID string) (canvasstore.QueueJob, error) {
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	defer st.Close()
	iss, err := st.Get(ctx, strings.TrimSpace(issueID))
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if strings.EqualFold(strings.TrimSpace(iss.Status), "backlog") {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: backlog issues never auto-start")
	}
	if iss.Assignee == nil || strings.TrimSpace(*iss.Assignee) == "" {
		// ProjectLead auto-triage for unassigned non-backlog issues.
		if lead, lerr := ResolveProjectLead(repoPath); lerr == nil && lead.AutoTriageUnassigned && strings.TrimSpace(lead.ID) != "" {
			at := strings.ToLower(strings.TrimSpace(lead.Type))
			if at == "" {
				at = "agent"
			}
			if _, aerr := st.Assign(ctx, iss.ID, at, lead.ID, "project-lead"); aerr == nil {
				return DispatchIssueAssigned(ctx, repoPath, iss.ID)
			}
		}
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: issue has no assignee")
	}
	assigneeType := strings.ToLower(strings.TrimSpace(iss.AssigneeType))
	if assigneeType == "" || assigneeType == "human" {
		return canvasstore.QueueJob{}, fmt.Errorf("fabrik: human assignee never auto-starts")
	}
	boardID, err := ensureIssueBoard(ctx, repoPath)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	assignee := strings.TrimSpace(*iss.Assignee)
	var agentID, squadID, agentSlug string
	var provider, model string
	isLeader := false
	brief := ""
	if assigneeType == "squad" {
		sq, serr := canvasstore.GetSquad(ctx, assignee)
		if serr != nil {
			var serr2 error
			sq, serr2 = canvasstore.GetSquadBySlug(ctx, assignee)
			if serr2 != nil {
				return canvasstore.QueueJob{}, serr
			}
		}
		squadID = sq.ID
		members, _ := canvasstore.ListSquadMembers(ctx, sq.ID)
		skillsByAgent := map[string][]canvasstore.Skill{}
		brief = BuildLeaderBriefing(sq, members, skillsByAgent, IssueContext{IssueID: iss.ID, RepoPath: repoPath, Title: iss.Title, Status: iss.Status}, true)
		isLeader = true
		if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
			provider, model = lead.Provider, lead.Model
			agentID = lead.ID
			agentSlug = lead.Slug
		}
	} else {
		a, ok := resolveAgentForIssue(ctx, "agent", assignee)
		if !ok {
			return canvasstore.QueueJob{}, fmt.Errorf("fabrik: unknown agent %q", assignee)
		}
		agentID = a.ID
		agentSlug = a.Slug
		provider, model = a.Provider, a.Model
		brief = "Issue " + iss.ID + ": " + iss.Title + "\n" + iss.Body
	}
	title := fmt.Sprintf("Issue %s", iss.ID)
	if strings.TrimSpace(iss.Title) != "" {
		title = strings.TrimSpace(iss.Title)
	}
	job, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: title, RepoPath: strings.TrimSpace(repoPath), Kind: canvasstore.QueueKindBuild,
		Status: canvasstore.QueueStatusQueued, IssueID: iss.ID, Agent: "agent:" + agentSlug,
		AgentProfileID: agentProfileID(canvasstore.AgentProfile{ID: agentID, Slug: agentSlug}),
		SquadID: squadID, IsLeaderRun: isLeader, TriggerKind: "assign", TriggerRefID: iss.ID,
		SessionID: "issue-" + iss.ID, Provider: provider, Model: model,
	})
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	sum := sha256.Sum256([]byte(brief))
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: agentID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
		Skills: []string{}, MaterializedPaths: []string{},
	})
	return job, nil
}

// DispatchIssueComment routes a comment to agent/squad runs with coalescing.
func DispatchIssueComment(ctx context.Context, repoPath, issueID string, comment issuestore.Comment, opts DispatchCommentOptions) ([]canvasstore.QueueJob, error) {
	if comment.IsNote {
		return []canvasstore.QueueJob{}, nil
	}
	if err := ValidateCommentAllowedForRun(ctx, strings.TrimSpace(opts.SourceRunID)); err != nil {
		return nil, err
	}
	preview, err := PreviewCommentTriggers(ctx, repoPath, issueID, comment.Body, comment.IsNote)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, s := range opts.SkipTargets {
		skip[strings.ToLower(strings.TrimSpace(s))] = true
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	iss, err := st.Get(ctx, strings.TrimSpace(issueID))
	if err != nil {
		return nil, err
	}
	_ = iss
	boardID, err := ensureIssueBoard(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	var out []canvasstore.QueueJob
	delivery := strings.ToLower(strings.TrimSpace(opts.DeliveryMode))
	if delivery == "" {
		delivery = "queue_after"
	}
	for _, t := range preview.Targets {
		if skip[strings.ToLower(t.ID)] || skip[strings.ToLower(t.Slug)] {
			continue
		}
		// Squad routing evaluation for squad targets.
		if t.Kind == "squad" {
			dec, derr := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{
				SquadID: t.ID, RepoPath: strings.TrimSpace(repoPath), IssueID: strings.TrimSpace(issueID),
				CommentBody: comment.Body, IsNote: comment.IsNote,
				SourceRunID: strings.TrimSpace(opts.SourceRunID), AuthorMemberID: strings.TrimSpace(opts.AuthorID),
			})
			if derr == nil && dec.Suppress {
				continue
			}
		}
		// Live steer when an active job exists and delivery asks for it.
		if (delivery == "steer_active" || delivery == "steer") && t.ActiveJobID != "" && t.SupportsLiveSteer {
			_, _ = canvasstore.CreateSupplement(ctx, t.ActiveJobID, "", comment.ID, comment.Body)
			_ = st.UpdateCommentSteerStatus(ctx, comment.ID, "delivering")
			_ = SteerActiveJob(ctx, t.ActiveJobID, comment.Body)
			_ = st.UpdateCommentSteerStatus(ctx, comment.ID, "read")
			continue
		}
		if delivery == "no_trigger" || delivery == "won_t_start" || delivery == "wont_start" {
			continue
		}
		agentPID := ""
		squadID := ""
		agentSlug := ""
		provider, model := "", ""
		isLeader := false
		var brief string
		if t.Kind == "squad" {
			sq, serr := canvasstore.GetSquad(ctx, t.ID)
			if serr != nil {
				continue
			}
			squadID = sq.ID
			members, _ := canvasstore.ListSquadMembers(ctx, sq.ID)
			brief = BuildLeaderBriefing(sq, members, map[string][]canvasstore.Skill{}, IssueContext{IssueID: issueID, RepoPath: repoPath}, false)
			isLeader = true
			if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				provider, model = lead.Provider, lead.Model
				agentPID = lead.ID
				agentSlug = lead.Slug
			}
		} else {
			a, ok := resolveAgentForIssue(ctx, "agent", t.ID)
			if !ok {
				if a2, e2 := canvasstore.GetAgentBySlug(ctx, t.Slug); e2 == nil {
					a, ok = a2, true
				}
			}
			if !ok {
				continue
			}
			agentPID = a.ID
			agentSlug = a.Slug
			provider, model = a.Provider, a.Model
			brief = "Issue " + issueID + " comment: " + comment.Body
		}
		commentID := comment.ID
		enqueueFn := func() (canvasstore.QueueJob, error) {
			j, e := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
				Title: "Issue " + issueID + " comment", RepoPath: strings.TrimSpace(repoPath),
				Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued,
				IssueID: strings.TrimSpace(issueID), Agent: "agent:" + agentSlug,
				AgentProfileID: agentPID, SquadID: squadID, IsLeaderRun: isLeader,
				TriggerKind: "mention", TriggerRefID: commentID,
				SessionID: "issue-" + issueID, Provider: provider, Model: model,
			})
			if e != nil {
				return canvasstore.QueueJob{}, e
			}
			sum := sha256.Sum256([]byte(brief))
			_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
				JobID: j.ID, AgentID: agentPID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
			})
			_ = st.UpdateCommentSteerStatus(ctx, commentID, "queued")
			return j, nil
		}
		if delivery == "stop_and_restart" && t.ActiveJobID != "" {
			_, _, _ = canvasstore.CancelQueueJobIfActive(ctx, t.ActiveJobID, "stop_and_restart")
		}
		j, coalesced, cerr := canvasstore.CoalesceOrEnqueueIssueJob(ctx, strings.TrimSpace(repoPath), strings.TrimSpace(issueID), agentPID, commentID, enqueueFn)
		if cerr != nil {
			continue
		}
		if coalesced {
			_ = st.UpdateCommentSteerStatus(ctx, commentID, "coalesced")
		}
		out = append(out, j)
	}
	if out == nil {
		out = []canvasstore.QueueJob{}
	}
	return out, nil
}

// RetryIssueRun retries a failed/cancelled run preserving worktree & provider session.
func RetryIssueRun(ctx context.Context, jobID string, fresh bool) (canvasstore.QueueJob, error) {
	jobID = strings.TrimSpace(jobID)
	job, err := canvasstore.GetQueueJob(ctx, jobID)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	boardID := strings.TrimSpace(job.BoardID)
	if boardID == "" {
		boardID, err = ensureIssueBoard(ctx, strings.TrimSpace(job.RepoPath))
		if err != nil {
			return canvasstore.QueueJob{}, err
		}
	}
	in := canvasstore.QueueJobInput{
		Title: job.Title, RepoPath: job.RepoPath, Kind: job.Kind, Status: canvasstore.QueueStatusQueued,
		IssueID: derefIssue(job), ThoughtID: derefThought(job), Agent: job.Agent,
		AgentProfileID: job.AgentProfileID, SquadID: job.SquadID, IsLeaderRun: job.IsLeaderRun,
		TriggerKind: "retry", TriggerRefID: job.ID, WorkflowStep: job.WorkflowStep,
		SessionID: job.SessionID, Provider: job.Provider, Model: job.Model,
		Attempt: job.Attempt + 1, MaxAttempts: job.MaxAttempts,
	}
	if !fresh {
		in.ProviderSessionID = job.ProviderSessionID
	}
	nj, err := canvasstore.CreateQueueJob(ctx, boardID, in)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if !fresh && strings.TrimSpace(job.WorktreePath) != "" {
		_, _ = canvasstore.UpdateQueueJob(ctx, nj.ID, canvasstore.QueueJobUpdate{WorktreePath: job.WorktreePath, HasWorktreePath: true})
		nj.WorktreePath = job.WorktreePath
	}
	_, _ = canvasstore.UpdateQueueJob(ctx, nj.ID, canvasstore.QueueJobUpdate{TriggerKind: "retry"})
	return nj, nil
}

func derefIssue(j canvasstore.QueueJob) string {
	if j.IssueID == nil {
		return ""
	}
	return *j.IssueID
}

func derefThought(j canvasstore.QueueJob) string {
	if j.ThoughtID == nil {
		return ""
	}
	return *j.ThoughtID
}

// RunQuickAction executes a saved prompt against an issue's assignee.
func RunQuickAction(ctx context.Context, actionID, repoPath, issueID string, dryRun bool) (canvasstore.QueueJob, error) {
	act, err := canvasstore.GetQuickAction(ctx, strings.TrimSpace(actionID))
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if dryRun {
		return canvasstore.QueueJob{Title: act.Prompt, Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued}, nil
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	defer st.Close()
	iss, err := st.Get(ctx, strings.TrimSpace(issueID))
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	boardID, err := ensureIssueBoard(ctx, repoPath)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	agentPID, squadID, agentSlug, provider, model := "", "", "", "", ""
	tt := strings.ToLower(strings.TrimSpace(act.TargetType))
	if tt == "agent" && strings.TrimSpace(act.TargetID) != "" {
		if a, ok := resolveAgentForIssue(ctx, "agent", act.TargetID); ok {
			agentPID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
	} else if tt == "squad" && strings.TrimSpace(act.TargetID) != "" {
		if sq, serr := canvasstore.GetSquad(ctx, act.TargetID); serr == nil {
			squadID = sq.ID
			if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				agentPID, agentSlug, provider, model = lead.ID, lead.Slug, lead.Provider, lead.Model
			}
		} else if sq, serr := canvasstore.GetSquadBySlug(ctx, act.TargetID); serr == nil {
			squadID = sq.ID
			if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
				agentPID, agentSlug, provider, model = lead.ID, lead.Slug, lead.Provider, lead.Model
			}
		}
	} else if iss.Assignee != nil && strings.TrimSpace(*iss.Assignee) != "" {
		if a, ok := resolveAgentForIssue(ctx, iss.AssigneeType, *iss.Assignee); ok {
			agentPID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
	}
	if strings.TrimSpace(agentSlug) == "" {
		agentSlug = "builder"
	}
	j, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "Quick action: " + act.Name, RepoPath: strings.TrimSpace(repoPath),
		Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued,
		IssueID: strings.TrimSpace(issueID), Agent: "agent:" + agentSlug,
		AgentProfileID: agentPID, SquadID: squadID, TriggerKind: "quick_action", TriggerRefID: act.ID,
		SessionID: "issue-" + strings.TrimSpace(issueID), Provider: provider, Model: model,
	})
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	sum := sha256.Sum256([]byte(act.Prompt))
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: j.ID, AgentID: agentPID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	return j, nil
}
