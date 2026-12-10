package scheduler

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Guardrail limits for direct handoffs.
const (
	SquadHandoffRoundLimit = 3
	SquadHandoffDailyLimit = 20
)

// ErrSquadNoActionSilent is returned when a run logged no_action and must stay silent.
var ErrSquadNoActionSilent = errors.New("squad_no_action_silent: run logged no_action, comment rejected")

// Mention is one structured [@Name](mention://<kind>/<slug>) token.
type Mention struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Slug string `json:"slug"`
	Raw  string `json:"raw"`
}

var mentionRe = regexp.MustCompile(`\[@([^\]]+)\]\(mention://(agent|squad|human)/([^)/\s]+)\)`)
var bareAtRe = regexp.MustCompile(`(?:^|[\s,;:])@([A-Za-z0-9][A-Za-z0-9_-]*)`)

// ParseMentions extracts structured mention tokens plus bare @slug fallbacks.
func ParseMentions(body string) []Mention {
	var out []Mention
	consumed := map[string]bool{}
	for _, m := range mentionRe.FindAllStringSubmatch(body, -1) {
		if len(m) != 4 {
			continue
		}
		out = append(out, Mention{Name: m[1], Kind: strings.ToLower(m[2]), Slug: strings.ToLower(m[3]), Raw: m[0]})
		consumed[strings.ToLower(m[3])] = true
		consumed[strings.ToLower(m[1])] = true
	}
	for _, m := range bareAtRe.FindAllStringSubmatch(body, -1) {
		if len(m) != 2 {
			continue
		}
		slug := strings.ToLower(strings.TrimSpace(m[1]))
		if slug == "" || consumed[slug] {
			continue
		}
		out = append(out, Mention{Name: m[1], Kind: "", Slug: slug, Raw: "@" + m[1]})
	}
	return out
}

// SquadCommentRouteInput drives EvaluateSquadCommentRouting.
type SquadCommentRouteInput struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	SquadID          string
	RepoPath         string
	IssueID          string
	CommentBody      string
	IsNote           bool
	SourceRunID      string
	SourceRunAgentID string
	AuthorMemberID   string
}

// SquadRouteTarget is one resolved wake target.
type SquadRouteTarget struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Slug string `json:"slug"`
}

// SquadRouteDecision is the deterministic routing outcome.
type SquadRouteDecision struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	Suppress       bool               `json:"suppress"`
	SuppressReason string             `json:"suppress_reason,omitempty"`
	WakeLead       bool               `json:"wake_lead"`
	WakeLeadID     string             `json:"wake_lead_id,omitempty"`
	Targets        []SquadRouteTarget `json:"targets"`
	Escalated      bool               `json:"escalated"`
	EscalateReason string             `json:"escalate_reason,omitempty"`
	Reason         string             `json:"reason,omitempty"`
}

func isNoteBody(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(strings.ToLower(line)), "/note") {
			return true
		}
	}
	return false
}

// EvaluateSquadCommentRouting applies the deterministic squad router.
// resolveSquadRouteTargets resolves parsed mentions to live agents and squads,
// reporting whether a human was mentioned (which must suppress agent routing).
func resolveSquadRouteTargets(ctx context.Context, mentions []Mention) (
	agentTargets, squadTargets []SquadRouteTarget, humanMentioned bool,
) {
	for _, mn := range mentions {
		switch mn.Kind {
		case "agent":
			if a, ok := liveAgentForMention(ctx, mn.Slug); ok {
				agentTargets = append(agentTargets, SquadRouteTarget{Kind: "agent", ID: a.ID, Slug: a.Slug})
			}
		case "squad":
			if sq, ok := liveSquadForMention(ctx, mn.Slug); ok {
				squadTargets = append(squadTargets, SquadRouteTarget{Kind: "squad", ID: sq.ID, Slug: sq.Slug})
			}
		case "human":
			humanMentioned = true
		case "":
			// Bare @slug fallback: resolve against agents then squads.
			if a, ok := liveAgentForMention(ctx, mn.Slug); ok {
				agentTargets = append(agentTargets, SquadRouteTarget{Kind: "agent", ID: a.ID, Slug: a.Slug})
				continue
			}
			if sq, ok := liveSquadForMention(ctx, mn.Slug); ok {
				squadTargets = append(squadTargets, SquadRouteTarget{Kind: "squad", ID: sq.ID, Slug: sq.Slug})
			}
		}
	}
	return agentTargets, squadTargets, humanMentioned
}

// liveAgentForMention resolves a non-archived agent by slug, then by id.
func liveAgentForMention(ctx context.Context, ref string) (canvasstore.AgentProfile, bool) {
	a, aerr := canvasstore.GetAgentBySlug(ctx, ref)
	if aerr != nil {
		byID, gerr := canvasstore.GetAgent(ctx, ref)
		if gerr != nil {
			return canvasstore.AgentProfile{}, false
		}
		a = byID
	}
	if strings.TrimSpace(a.ArchivedAt) != "" {
		return canvasstore.AgentProfile{}, false
	}
	return a, true
}

// liveSquadForMention resolves a non-archived squad by slug.
func liveSquadForMention(ctx context.Context, ref string) (canvasstore.Squad, bool) {
	sq, serr := canvasstore.GetSquadBySlug(ctx, ref)
	if serr != nil || strings.TrimSpace(sq.ArchivedAt) != "" {
		return canvasstore.Squad{}, false
	}
	return sq, true
}

// directPeerDecision applies the direct-handoff guardrails. handled is false when
// the caller's author is unknown, so the plain direct route stands.
func directPeerDecision(ctx context.Context, sq canvasstore.Squad, in SquadCommentRouteInput,
	peer SquadRouteTarget, targets []SquadRouteTarget,
) (SquadRouteDecision, bool, error) {
	from := strings.TrimSpace(in.AuthorMemberID)
	if from == "" {
		from = strings.TrimSpace(in.SourceRunAgentID)
	}
	if from == "" {
		return SquadRouteDecision{Targets: targets, Reason: "direct_peer"}, true, nil
	}
	rounds, rerr := canvasstore.CountPairRounds(ctx, in.RepoPath, in.IssueID, from, peer.ID)
	if rerr != nil {
		return SquadRouteDecision{}, false, rerr
	}
	if rounds >= SquadHandoffRoundLimit {
		return escalateRouting(ctx, sq, in, from, peer.ID, rounds,
			fmt.Sprintf("pair round limit reached (%d rounds)", rounds), "round_limit"), true, nil
	}
	daily, derr := canvasstore.CountRecentDirectHandoffs(ctx, in.RepoPath, in.IssueID, time.Now().Add(-24*time.Hour))
	if derr != nil {
		return SquadRouteDecision{}, false, derr
	}
	if daily >= SquadHandoffDailyLimit {
		return escalateRouting(ctx, sq, in, from, peer.ID, rounds,
			fmt.Sprintf("daily handoff cap reached (%d/24h)", daily), "daily_cap"), true, nil
	}
	//nolint:errcheck // activity logging is best-effort.
	_, _ = canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{
		SquadID: sq.ID, IssueID: in.IssueID, RepoPath: in.RepoPath,
		Verdict: canvasstore.SquadActivityHandoff, Reason: "direct peer handoff",
		FromMemberID: from, ToMemberID: peer.ID, Round: rounds + 1,
	})
	return SquadRouteDecision{Targets: targets, Reason: "direct_peer"}, true, nil
}

// escalateRouting records an escalated activity row and returns the lead wake.
func escalateRouting(ctx context.Context, sq canvasstore.Squad, in SquadCommentRouteInput,
	from, to string, round int, reason, code string,
) SquadRouteDecision {
	//nolint:errcheck // activity logging is best-effort.
	_, _ = canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{
		SquadID: sq.ID, IssueID: in.IssueID, RepoPath: in.RepoPath,
		Verdict: canvasstore.SquadActivityEscalated, Reason: reason,
		FromMemberID: from, ToMemberID: to, Round: round,
	})
	return SquadRouteDecision{WakeLead: true, WakeLeadID: sq.LeaderID, Escalated: true,
		EscalateReason: reason, Reason: code}
}

// noOwnerDecision escalates to the lead and reports the deepest pair round seen.
func noOwnerDecision(ctx context.Context, sq canvasstore.Squad, in SquadCommentRouteInput,
	members []canvasstore.SquadMember, from string,
) SquadRouteDecision {
	reason := "no valid next owner; escalating to lead"
	round := 0
	if from != "" {
		// Best-effort round for diagnostics: max pair count with any member.
		for _, m := range members {
			if m.MemberID == from {
				continue
			}
			if c, cerr := canvasstore.CountPairRounds(ctx, in.RepoPath, in.IssueID, from, m.MemberID); cerr == nil && c > round {
				round = c
			}
		}
	}
	return escalateRouting(ctx, sq, in, from, sq.LeaderID, round, reason, "no_owner")
}

// explicitTargetsDecision routes to the named mentions only, applying the direct
// handoff guardrails first when the squad is in direct mode.
func explicitTargetsDecision(ctx context.Context, sq canvasstore.Squad, in SquadCommentRouteInput,
	agentTargets, squadTargets []SquadRouteTarget, humanMentioned bool,
) (SquadRouteDecision, error) {
	mode := strings.ToLower(strings.TrimSpace(sq.HandoffMode))
	targets := append(append([]SquadRouteTarget{}, agentTargets...), squadTargets...)
	if mode == canvasstore.SquadHandoffDirect && len(agentTargets) > 0 && !humanMentioned {
		decision, handled, derr := directPeerDecision(ctx, sq, in, agentTargets[0], targets)
		if derr != nil {
			return SquadRouteDecision{}, derr
		}
		if handled {
			return decision, nil
		}
	}
	if humanMentioned {
		return SquadRouteDecision{Suppress: true, SuppressReason: "human_wait", Reason: "human_wait"}, nil
	}
	wakeLead := leadAmongTargets(targets, sq.LeaderID)
	leadID := ""
	if wakeLead {
		leadID = sq.LeaderID
	}
	return SquadRouteDecision{Targets: targets, WakeLead: wakeLead, WakeLeadID: leadID, Reason: "explicit"}, nil
}

// leadAmongTargets reports whether the squad lead is one of the named targets.
func leadAmongTargets(targets []SquadRouteTarget, leaderID string) bool {
	for _, t := range targets {
		if t.Kind == "agent" && t.ID == leaderID {
			return true
		}
	}
	return false
}

func EvaluateSquadCommentRouting(ctx context.Context, in SquadCommentRouteInput) (SquadRouteDecision, error) {
	squadID := strings.TrimSpace(in.SquadID)
	if squadID == "" {
		return SquadRouteDecision{}, errors.New("fabrik: squad id is required")
	}
	sq, err := canvasstore.GetSquad(ctx, squadID)
	if err != nil {
		if bySlug, serr := canvasstore.GetSquadBySlug(ctx, squadID); serr == nil {
			sq = bySlug
		} else {
			return SquadRouteDecision{}, err
		}
	}
	// /note suppresses all triggers.
	if in.IsNote || isNoteBody(in.CommentBody) {
		return SquadRouteDecision{Suppress: true, SuppressReason: "note", Reason: "note"}, nil
	}
	// Lead self-trigger suppression.
	if strings.TrimSpace(in.SourceRunAgentID) != "" &&
		strings.TrimSpace(in.SourceRunAgentID) == strings.TrimSpace(sq.LeaderID) {
		return SquadRouteDecision{Suppress: true, SuppressReason: "lead_self_trigger", Reason: "lead_self_trigger"}, nil
	}
	members, err := canvasstore.ListSquadMembers(ctx, sq.ID)
	if err != nil {
		return SquadRouteDecision{}, err
	}
	mentions := ParseMentions(in.CommentBody)
	agentTargets, squadTargets, humanMentioned := resolveSquadRouteTargets(ctx, mentions)
	// Explicit routes go ONLY to named targets (no duplicate implicit leader fallback).
	if len(agentTargets) > 0 || len(squadTargets) > 0 {
		return explicitTargetsDecision(ctx, sq, in, agentTargets, squadTargets, humanMentioned)
	}
	if humanMentioned {
		return SquadRouteDecision{Suppress: true, SuppressReason: "human_wait", Reason: "human_wait"}, nil
	}
	// No explicit valid targets.
	mode := strings.ToLower(strings.TrimSpace(sq.HandoffMode))
	if mode == canvasstore.SquadHandoffDirect {
		from := strings.TrimSpace(in.AuthorMemberID)
		if from == "" {
			from = strings.TrimSpace(in.SourceRunAgentID)
		}
		return noOwnerDecision(ctx, sq, in, members, from), nil
	}
	// Leader mode: non-leader reply re-wakes the lead.
	return SquadRouteDecision{WakeLead: true, WakeLeadID: sq.LeaderID, Reason: "leader_fallback"}, nil
}

// SquadLeadWake is the wake decision returned for failures.
type SquadLeadWake struct {
	SquadID     string `json:"squad_id"`
	LeadAgentID string `json:"lead_agent_id"`
	RepoPath    string `json:"repo_path"`
	IssueID     string `json:"issue_id"`
	RunID       string `json:"run_id"`
	Reason      string `json:"reason"`
}

// EscalateSquadRunFailure records an escalated activity and returns a Lead wake.
func EscalateSquadRunFailure(ctx context.Context, squadID, repoPath, issueID, failedAgentID,
	runID, errSummary string) (SquadLeadWake, error) {
	squadID = strings.TrimSpace(squadID)
	if squadID == "" {
		return SquadLeadWake{}, errors.New("fabrik: squad id is required")
	}
	sq, err := canvasstore.GetSquad(ctx, squadID)
	if err != nil {
		if bySlug, serr := canvasstore.GetSquadBySlug(ctx, squadID); serr == nil {
			sq = bySlug
		} else {
			return SquadLeadWake{}, err
		}
	}
	reason := fmt.Sprintf("member run failed: %s", strings.TrimSpace(errSummary))
	if strings.TrimSpace(errSummary) == "" {
		reason = "member run failed"
	}
	//nolint:errcheck // activity logging is best-effort.
	_, _ = canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{
		SquadID: sq.ID, IssueID: strings.TrimSpace(issueID), RepoPath: strings.TrimSpace(repoPath),
		RunID: strings.TrimSpace(runID), Verdict: canvasstore.SquadActivityEscalated, Reason: reason,
		FromMemberID: strings.TrimSpace(failedAgentID), ToMemberID: sq.LeaderID,
	})
	return SquadLeadWake{
		SquadID: sq.ID, LeadAgentID: sq.LeaderID, RepoPath: strings.TrimSpace(repoPath),
		IssueID: strings.TrimSpace(issueID), RunID: strings.TrimSpace(runID), Reason: reason,
	}, nil
}

// ValidateCommentAllowedForRun rejects comments after a no_action verdict.
func ValidateCommentAllowedForRun(ctx context.Context, runID string) error {
	noAction, err := canvasstore.HasNoActionInRun(ctx, runID)
	if err != nil {
		return err
	}
	if noAction {
		return ErrSquadNoActionSilent
	}
	return nil
}

// ResolveProjectLead loads [lead] from a repo's ProjectConfig.
func ResolveProjectLead(repoRoot string) (store.LeadConfig, error) {
	cfg, err := store.LoadProjectConfig(repoRoot)
	if err != nil {
		return store.LeadConfig{}, err
	}
	return cfg.Lead, nil
}
