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
type TriggerPreviewTarget struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	Kind              string `json:"kind"`
	ID                string `json:"id"`
	Slug              string `json:"slug"`
	Reason            string `json:"reason"`
	Available         bool   `json:"available"`
	ActiveJobID       string `json:"active_job_id,omitempty"`
	SupportsLiveSteer bool   `json:"supports_live_steer"`
}

// TriggerPreview is the dry-run resolver result.
type TriggerPreview struct {
	IssueID string                 `json:"issue_id"`
	Targets []TriggerPreviewTarget `json:"targets"`
	Reasons []string               `json:"reasons"`
}

// DispatchCommentOptions controls DispatchIssueComment delivery.
type DispatchCommentOptions struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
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

// buildPreviewTarget enriches one preview target with availability and live-steer state.
func buildPreviewTarget(ctx context.Context, repoPath, issueID, kind, id, slug, reason string) TriggerPreviewTarget {
	avail := true
	if kind == "agent" {
		if a, aerr := canvasstore.GetAgent(ctx, id); aerr == nil {
			avail = strings.TrimSpace(a.ArchivedAt) == ""
		}
	}
	activeJob := ""
	if jobs, jerr := canvasstore.ListQueueJobsByIssue(ctx, strings.TrimSpace(repoPath), issueID); jerr == nil {
		activeJob = activeJobFor(jobs, kind, id)
	}
	return TriggerPreviewTarget{Kind: kind, ID: id, Slug: slug, Reason: reason,
		Available: avail, ActiveJobID: activeJob, SupportsLiveSteer: kind == "agent" && activeJob != ""}
}

// activeJobFor finds the queued/running job owned by the given target.
func activeJobFor(jobs []canvasstore.QueueJob, kind, id string) string {
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusRunning && j.Status != canvasstore.QueueStatusQueued {
			continue
		}
		switch kind {
		case "agent":
			if strings.TrimSpace(j.AgentProfileID) == id {
				return j.ID
			}
		case "squad":
			if strings.TrimSpace(j.SquadID) == id {
				return j.ID
			}
		}
	}
	return ""
}

// previewAssigneeTarget offers the issue assignee as a preview target.
func previewAssigneeTarget(ctx context.Context, iss issuestore.Issue,
	addTarget func(kind, id, slug, reason string),
) {
	if iss.Assignee == nil || strings.TrimSpace(*iss.Assignee) == "" {
		return
	}
	at := strings.ToLower(strings.TrimSpace(iss.AssigneeType))
	switch at {
	case "agent":
		if a, ok := resolveAgentForIssue(ctx, "agent", *iss.Assignee); ok {
			addTarget("agent", a.ID, a.Slug, "assignee")
			return
		}
		addTarget("agent", strings.TrimSpace(*iss.Assignee), strings.TrimSpace(*iss.Assignee), "assignee")
	case "squad":
		if sq, serr := canvasstore.GetSquad(ctx, strings.TrimSpace(*iss.Assignee)); serr == nil {
			addTarget("squad", sq.ID, sq.Slug, "assignee")
			return
		}
		if sq, serr := canvasstore.GetSquadBySlug(ctx, strings.TrimSpace(*iss.Assignee)); serr == nil {
			addTarget("squad", sq.ID, sq.Slug, "assignee")
		}
	}
}

// previewMentionTargets offers every resolvable mention as a preview target.
func previewMentionTargets(ctx context.Context, mentions []Mention,
	addTarget func(kind, id, slug, reason string),
) {
	for _, m := range mentions {
		switch m.Kind {
		case "agent":
			if a, aerr := canvasstore.GetAgentBySlug(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			} else if a, aerr := canvasstore.GetAgent(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			}
		case "squad":
			if sq, serr := canvasstore.GetSquadBySlug(ctx, m.Slug); serr == nil {
				addTarget("squad", sq.ID, sq.Slug, "mention")
			}
		case "":
			if a, aerr := canvasstore.GetAgentBySlug(ctx, m.Slug); aerr == nil {
				addTarget("agent", a.ID, a.Slug, "mention")
			} else if sq, serr := canvasstore.GetSquadBySlug(ctx, m.Slug); serr == nil {
				addTarget("squad", sq.ID, sq.Slug, "mention")
			}
		}
	}
}

// PreviewCommentTriggers resolves the wake targets a comment body would trigger.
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
	//nolint:errcheck // store handle close on a best-effort path.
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
		out = append(out, buildPreviewTarget(ctx, repoPath, issueID, kind, id, slug, reason))
		reasons = append(reasons, reason)
	}
	// Assignee and mention targets.
	previewAssigneeTarget(ctx, iss, addTarget)
	previewMentionTargets(ctx, mentions, addTarget)
	if out == nil {
		out = []TriggerPreviewTarget{}
	}
	return TriggerPreview{IssueID: issueID, Targets: out, Reasons: reasons}, nil
}

// runTarget is a resolved run owner for a dispatch.
type runTarget struct { //nolint:govet // fieldalignment: reader order beats layout churn.
	agentID   string
	agentSlug string
	squadID   string
	provider  string
	model     string
	isLeader  bool
	brief     string
}

// squadRunTarget resolves a squad id-or-slug to its leader-owned run target.
func squadRunTarget(ctx context.Context, ref string, issueCtx IssueContext, leaderBrief bool) (runTarget, error) {
	sq, serr := canvasstore.GetSquad(ctx, ref)
	if serr != nil {
		bySlug, serr2 := canvasstore.GetSquadBySlug(ctx, ref)
		if serr2 != nil {
			return runTarget{}, serr
		}
		sq = bySlug
	}
	//nolint:errcheck // best-effort read; an empty list is the fallback.
	members, _ := canvasstore.ListSquadMembers(ctx, sq.ID)
	target := runTarget{squadID: sq.ID, isLeader: true,
		brief: BuildLeaderBriefing(sq, members, map[string][]canvasstore.Skill{}, issueCtx, leaderBrief)}
	if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
		target.provider, target.model = lead.Provider, lead.Model
		target.agentID, target.agentSlug = lead.ID, lead.Slug
	}
	return target, nil
}

// agentRunTarget builds a run target from a resolved agent and its brief.
func agentRunTarget(a canvasstore.AgentProfile, brief string) runTarget {
	return runTarget{agentID: a.ID, agentSlug: a.Slug, provider: a.Provider, model: a.Model, brief: brief}
}

// assureProjectLeadAssigns hands an unassigned issue to the project lead when the
// lead opted into auto-triage, reporting whether the caller should redispatch.
func assureProjectLeadAssigns(ctx context.Context, st *issuestore.Store, repoPath string, iss issuestore.Issue) bool {
	lead, lerr := ResolveProjectLead(repoPath)
	if lerr != nil || !lead.AutoTriageUnassigned || strings.TrimSpace(lead.ID) == "" {
		return false
	}
	at := strings.ToLower(strings.TrimSpace(lead.Type))
	if at == "" {
		at = "agent"
	}
	_, aerr := st.Assign(ctx, iss.ID, at, lead.ID, "project-lead")
	return aerr == nil
}

// DispatchIssueAssigned enqueues a run for a non-backlog assigned issue.
func DispatchIssueAssigned(ctx context.Context, repoPath, issueID string) (canvasstore.QueueJob, error) {
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	//nolint:errcheck // store handle close on a best-effort path.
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
		if assureProjectLeadAssigns(ctx, st, repoPath, iss) {
			return DispatchIssueAssigned(ctx, repoPath, iss.ID)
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
	target, terr := assignedRunTarget(ctx, repoPath, assignee, assigneeType, iss)
	if terr != nil {
		return canvasstore.QueueJob{}, terr
	}
	title := fmt.Sprintf("Issue %s", iss.ID)
	if strings.TrimSpace(iss.Title) != "" {
		title = strings.TrimSpace(iss.Title)
	}
	job, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: title, RepoPath: strings.TrimSpace(repoPath), Kind: canvasstore.QueueKindBuild,
		Status: canvasstore.QueueStatusQueued, IssueID: iss.ID, Agent: "agent:" + target.agentSlug,
		AgentProfileID: agentProfileID(canvasstore.AgentProfile{ID: target.agentID, Slug: target.agentSlug}),
		SquadID:        target.squadID, IsLeaderRun: target.isLeader, TriggerKind: "assign", TriggerRefID: iss.ID,
		SessionID: "issue-" + iss.ID, Provider: target.provider, Model: target.model,
	})
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	sum := sha256.Sum256([]byte(target.brief))
	//nolint:errcheck // receipt capture is best-effort.
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: target.agentID, SquadID: target.squadID, BriefSHA256: hex.EncodeToString(sum[:]),
		Skills: []string{}, MaterializedPaths: []string{},
	})
	return job, nil
}

// assignedRunTarget resolves the assignee of an issue to its run target.
func assignedRunTarget(ctx context.Context, repoPath, assignee, assigneeType string,
	iss issuestore.Issue,
) (runTarget, error) {
	if assigneeType == "squad" {
		issueCtx := IssueContext{IssueID: iss.ID, RepoPath: repoPath, Title: iss.Title, Status: iss.Status}
		return squadRunTarget(ctx, assignee, issueCtx, true)
	}
	a, ok := resolveAgentForIssue(ctx, "agent", assignee)
	if !ok {
		return runTarget{}, fmt.Errorf("fabrik: unknown agent %q", assignee)
	}
	return agentRunTarget(a, "Issue "+iss.ID+": "+iss.Title+"\n"+iss.Body), nil
}

// suppressedBySquadRouting reports whether the squad router drops this target.
func suppressedBySquadRouting(ctx context.Context, repoPath, issueID string, comment issuestore.Comment,
	opts DispatchCommentOptions, t TriggerPreviewTarget,
) bool {
	if t.Kind != "squad" {
		return false
	}
	dec, derr := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{
		SquadID: t.ID, RepoPath: strings.TrimSpace(repoPath), IssueID: strings.TrimSpace(issueID),
		CommentBody: comment.Body, IsNote: comment.IsNote,
		SourceRunID: strings.TrimSpace(opts.SourceRunID), AuthorMemberID: strings.TrimSpace(opts.AuthorID),
	})
	return derr == nil && dec.Suppress
}

// steerActiveRun delivers a comment into the target's live run.
func steerActiveRun(ctx context.Context, st *issuestore.Store, t TriggerPreviewTarget, comment issuestore.Comment) {
	//nolint:errcheck // supplement write is best-effort.
	_, _ = canvasstore.CreateSupplement(ctx, t.ActiveJobID, "", comment.ID, comment.Body)
	//nolint:errcheck // steer status is advisory.
	_ = st.UpdateCommentSteerStatus(ctx, comment.ID, "delivering")
	//nolint:errcheck // steering is best-effort.
	_ = SteerActiveJob(ctx, t.ActiveJobID, comment.Body)
	//nolint:errcheck // steer status is advisory.
	_ = st.UpdateCommentSteerStatus(ctx, comment.ID, "read")
}

// dispatchCommentTarget enqueues (or coalesces) the run for one comment target.
func dispatchCommentTarget(ctx context.Context, st *issuestore.Store, boardID, repoPath, issueID string,
	comment issuestore.Comment, t TriggerPreviewTarget, delivery string,
) (canvasstore.QueueJob, bool, error) {
	target, terr := commentRunTarget(ctx, repoPath, issueID, comment, t)
	if terr != nil {
		return canvasstore.QueueJob{}, false, terr
	}
	commentID := comment.ID
	enqueueFn := func() (canvasstore.QueueJob, error) {
		return enqueueCommentJob(ctx, st, boardID, repoPath, issueID, commentID, target)
	}
	if delivery == "stop_and_restart" && t.ActiveJobID != "" {
		//nolint:errcheck // best-effort cancel; the caller continues either way.
		_, _, _ = canvasstore.CancelQueueJobIfActive(ctx, t.ActiveJobID, "stop_and_restart")
	}
	return canvasstore.CoalesceOrEnqueueIssueJob(ctx, strings.TrimSpace(repoPath),
		strings.TrimSpace(issueID), target.agentID, commentID, enqueueFn)
}

// enqueueCommentJob creates the mention run and records its brief receipt.
func enqueueCommentJob(ctx context.Context, st *issuestore.Store, boardID, repoPath, issueID, commentID string,
	target runTarget,
) (canvasstore.QueueJob, error) {
	job, err := canvasstore.CreateQueueJob(ctx, boardID, canvasstore.QueueJobInput{
		Title: "Issue " + issueID + " comment", RepoPath: strings.TrimSpace(repoPath),
		Kind: canvasstore.QueueKindBuild, Status: canvasstore.QueueStatusQueued,
		IssueID: strings.TrimSpace(issueID), Agent: "agent:" + target.agentSlug,
		AgentProfileID: target.agentID, SquadID: target.squadID, IsLeaderRun: target.isLeader,
		TriggerKind: "mention", TriggerRefID: commentID,
		SessionID: "issue-" + issueID, Provider: target.provider, Model: target.model,
	})
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	sum := sha256.Sum256([]byte(target.brief))
	//nolint:errcheck // receipt capture is best-effort.
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: job.ID, AgentID: target.agentID, SquadID: target.squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	//nolint:errcheck // steer status is advisory.
	_ = st.UpdateCommentSteerStatus(ctx, commentID, "queued")
	return job, nil
}

// DispatchIssueComment routes a comment to agent/squad runs with coalescing.
func DispatchIssueComment(
	ctx context.Context, repoPath, issueID string, comment issuestore.Comment, opts DispatchCommentOptions,
) ([]canvasstore.QueueJob, error) {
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
	//nolint:errcheck // store handle close on a best-effort path.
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
		if suppressedBySquadRouting(ctx, repoPath, issueID, comment, opts, t) {
			continue
		}
		// Live steer when an active job exists and delivery asks for it.
		if (delivery == "steer_active" || delivery == "steer") && t.ActiveJobID != "" && t.SupportsLiveSteer {
			steerActiveRun(ctx, st, t, comment)
			continue
		}
		if delivery == "no_trigger" || delivery == "won_t_start" || delivery == "wont_start" {
			continue
		}
		j, coalesced, cerr := dispatchCommentTarget(ctx, st, boardID, repoPath, issueID, comment, t, delivery)
		if cerr != nil {
			continue
		}
		if coalesced {
			//nolint:errcheck // steer status is advisory.
			_ = st.UpdateCommentSteerStatus(ctx, comment.ID, "coalesced")
		}
		out = append(out, j)
	}
	if out == nil {
		out = []canvasstore.QueueJob{}
	}
	return out, nil
}

// commentRunTarget resolves one preview target to the owner that runs a comment.
func commentRunTarget(ctx context.Context, repoPath, issueID string, comment issuestore.Comment,
	t TriggerPreviewTarget,
) (runTarget, error) {
	if t.Kind == "squad" {
		issueCtx := IssueContext{IssueID: issueID, RepoPath: repoPath}
		return squadRunTarget(ctx, t.ID, issueCtx, false)
	}
	a, ok := resolveAgentForIssue(ctx, "agent", t.ID)
	if !ok {
		a2, e2 := canvasstore.GetAgentBySlug(ctx, t.Slug)
		if e2 != nil {
			return runTarget{}, fmt.Errorf("fabrik: unknown target %q", t.ID)
		}
		a = a2
	}
	return agentRunTarget(a, "Issue "+issueID+" comment: "+comment.Body), nil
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
		//nolint:errcheck // best-effort bookkeeping update.
		_, _ = canvasstore.UpdateQueueJob(ctx, nj.ID, canvasstore.QueueJobUpdate{WorktreePath: job.WorktreePath,
			HasWorktreePath: true})
		nj.WorktreePath = job.WorktreePath
	}
	//nolint:errcheck // best-effort bookkeeping update.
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

// quickActionSquadTarget resolves a squad id-or-slug to its leader-owned target.
func quickActionSquadTarget(ctx context.Context, ref string) (runTarget, bool) {
	sq, serr := canvasstore.GetSquad(ctx, ref)
	if serr != nil {
		bySlug, serr2 := canvasstore.GetSquadBySlug(ctx, ref)
		if serr2 != nil {
			return runTarget{}, false
		}
		sq = bySlug
	}
	target := runTarget{squadID: sq.ID}
	if lead, lerr := canvasstore.GetAgent(ctx, sq.LeaderID); lerr == nil {
		target.agentID, target.agentSlug = lead.ID, lead.Slug
		target.provider, target.model = lead.Provider, lead.Model
	}
	return target, true
}

// RunQuickAction executes a saved prompt against an issue's assignee.
func RunQuickAction(ctx context.Context, actionID, repoPath, issueID string, dryRun bool) (canvasstore.QueueJob,
	error) {
	act, err := canvasstore.GetQuickAction(ctx, strings.TrimSpace(actionID))
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	if dryRun {
		return canvasstore.QueueJob{Title: act.Prompt, Kind: canvasstore.QueueKindBuild,
			Status: canvasstore.QueueStatusQueued}, nil
	}
	st, err := openIssueStoreFor(repoPath, ctx)
	if err != nil {
		return canvasstore.QueueJob{}, err
	}
	//nolint:errcheck // store handle close on a best-effort path.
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
	switch {
	case tt == "agent" && strings.TrimSpace(act.TargetID) != "":
		if a, ok := resolveAgentForIssue(ctx, "agent", act.TargetID); ok {
			agentPID, agentSlug, provider, model = a.ID, a.Slug, a.Provider, a.Model
		}
	case tt == "squad" && strings.TrimSpace(act.TargetID) != "":
		if target, ok := quickActionSquadTarget(ctx, act.TargetID); ok {
			squadID = target.squadID
			agentPID, agentSlug = target.agentID, target.agentSlug
			provider, model = target.provider, target.model
		}
	case iss.Assignee != nil && strings.TrimSpace(*iss.Assignee) != "":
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
	//nolint:errcheck // receipt capture is best-effort.
	_, _ = canvasstore.SaveRunContextReceipt(ctx, canvasstore.RunContextReceipt{
		JobID: j.ID, AgentID: agentPID, SquadID: squadID, BriefSHA256: hex.EncodeToString(sum[:]),
	})
	return j, nil
}
