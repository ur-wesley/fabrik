package scheduler

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// IssueContext carries the volatile turn context appended to a Lead briefing.
type IssueContext struct {
	IssueID  string
	RepoPath string
	Title    string
	Status   string
}

// MemberBrief pairs a squad member with its rendered brief.
type MemberBrief struct {
	Member SquadMemberView `json:"member"`
	Brief  string          `json:"brief"`
}

// SquadMemberView is a JSON-friendly member row for previews.
type SquadMemberView struct {
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Role       string `json:"role"`
	Mention    string `json:"mention"`
}

// SquadBriefPreview is the full preview for CLI/UI.
type SquadBriefPreview struct { //nolint:govet // fieldalignment: documented shape; layout churn not worth it.
	Squad        canvasstore.Squad `json:"squad"`
	LeaderBrief  string            `json:"leader_brief"`
	MemberBriefs []MemberBrief     `json:"member_briefs"`
	OwnsStatus   bool              `json:"owns_status"`
	Issue        IssueContext      `json:"issue"`
}

func agentDisplayName(a canvasstore.AgentProfile) string {
	if strings.TrimSpace(a.Name) != "" {
		return strings.TrimSpace(a.Name)
	}
	return a.Slug
}

func agentMention(a canvasstore.AgentProfile) string {
	return fmt.Sprintf("[@%s](mention://agent/%s)", agentDisplayName(a), a.Slug)
}

func memberView(m canvasstore.SquadMember, skills []canvasstore.Skill,
	agent *canvasstore.AgentProfile) SquadMemberView {
	v := SquadMemberView{MemberType: m.MemberType, MemberID: m.MemberID, Role: m.Role}
	if m.MemberType == canvasstore.SquadMemberHuman {
		name := strings.TrimSpace(m.Role)
		if name == "" {
			name = strings.TrimSpace(m.MemberID)
		}
		if name == "" {
			name = "Human"
		}
		v.Name = name
		v.Slug = strings.TrimSpace(m.MemberID)
		if v.Slug == "" {
			v.Slug = "me"
		}
		v.Mention = fmt.Sprintf("[@%s](mention://human/%s)", name, v.Slug)
		return v
	}
	if agent != nil {
		v.Name = agentDisplayName(*agent)
		v.Slug = agent.Slug
		v.Mention = agentMention(*agent)
		_ = skills
		return v
	}
	v.Name = strings.TrimSpace(m.MemberID)
	v.Slug = strings.TrimSpace(m.MemberID)
	v.Mention = fmt.Sprintf("[@%s](mention://agent/%s)", v.Name, v.Slug)
	return v
}

func skillNames(skills []canvasstore.Skill) []string {
	names := make([]string, 0, len(skills))
	for _, s := range skills {
		n := strings.TrimSpace(s.Name)
		if n == "" {
			n = s.Slug
		}
		if n != "" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// BuildLeaderBriefing renders the 3-block system-managed Lead brief.
func BuildLeaderBriefing(squad canvasstore.Squad, members []canvasstore.SquadMember,
	skillsByAgent map[string][]canvasstore.Skill, issueCtx IssueContext, ownsStatus bool) string {
	var b strings.Builder
	b.WriteString("# Squad Operating Protocol (system-managed, non-editable)\n")
	b.WriteString("You are the Squad Lead. Read the issue and comments; do not implement directly " +
		"unless the squad has no matching member.\n")
	b.WriteString("Delegate via exact mention token `[@Name](mention://agent/<slug>)` or staged " +
		"sub-issues — never both for the same unit of work.\n")
	b.WriteString("Record every evaluation via `fabrik squad activity <issue-id> " +
		"action|no_action|failed --reason \"...\"` or MCP `squad_activity`.\n")
	b.WriteString("On `no_action`, stay silent: the server rejects posting a comment after `no_action` " +
		"within the same run.\n")
	b.WriteString("Stop immediately after dispatch; leave the parent issue `active`. Only move to " +
		"`in_review` once the overall goal is met (never `done`).\n")
	b.WriteString("Canvas Blackboard: when a Canvas board is linked, inspect context via `canvas_state` " +
		"and persist concrete findings, decisions, or subtasks via `canvas_patch`; do not create " +
		"ephemeral per-step nodes.\n")
	if ownsStatus {
		b.WriteString("You own this issue's status: you may move it to `in_review` when the goal is met.\n")
	} else {
		b.WriteString("Status-ownership scope: you were woken as a guest `@squad` mention on an issue " +
			"assigned to someone else — explicitly forbid changing issue status. Do not transition, " +
			"close, or reassign status; leave status changes to the owner.\n")
	}
	if strings.TrimSpace(issueCtx.IssueID) != "" {
		fmt.Fprintf(&b, "Turn context: issue %s", strings.TrimSpace(issueCtx.IssueID))
		if strings.TrimSpace(issueCtx.Title) != "" {
			fmt.Fprintf(&b, " %q", strings.TrimSpace(issueCtx.Title))
		}
		if strings.TrimSpace(issueCtx.Status) != "" {
			fmt.Fprintf(&b, " (status %s)", strings.TrimSpace(issueCtx.Status))
		}
		if strings.TrimSpace(issueCtx.RepoPath) != "" {
			fmt.Fprintf(&b, " in %s", strings.TrimSpace(issueCtx.RepoPath))
		}
		b.WriteString(".\n")
	}
	b.WriteString("\n## Squad Roster\n")
	// Leader self-row first.
	leadName := squad.LeaderID
	leadSlug := ""
	if lead, err := lookupAgentForBrief(squad.LeaderID); err == nil {
		leadName = agentDisplayName(lead)
		leadSlug = lead.Slug
		fmt.Fprintf(&b, "- Lead: [@%s](mention://agent/%s) (self)\n", leadName, leadSlug)
	} else {
		fmt.Fprintf(&b, "- Lead: %s (self)\n", leadName)
	}
	for _, m := range members {
		if m.MemberType == canvasstore.SquadMemberAgent && m.MemberID == squad.LeaderID {
			continue
		}
		var ag *canvasstore.AgentProfile
		if m.MemberType == canvasstore.SquadMemberAgent {
			if a, err := lookupAgentForBrief(m.MemberID); err == nil {
				c := a
				ag = &c
			}
		}
		v := memberView(m, skillsByAgent[m.MemberID], ag)
		role := strings.TrimSpace(v.Role)
		if role == "" {
			role = "member"
		}
		skills := skillNames(skillsByAgent[m.MemberID])
		skillStr := "no skills"
		if len(skills) > 0 {
			skillStr = "skills: " + strings.Join(skills, ", ")
		}
		fmt.Fprintf(&b, "- %s | role: %s | %s | %s\n", v.Mention, role, skillStr, v.Name)
	}
	b.WriteString("\n## Squad Instructions\n")
	if strings.TrimSpace(squad.Instructions) != "" {
		b.WriteString(strings.TrimSpace(squad.Instructions) + "\n")
	} else {
		b.WriteString("(no custom squad instructions)\n")
	}
	return b.String()
}

// lookupAgentForBrief is overridden in tests via agentBriefLookup.
var agentBriefLookup func(id string) (canvasstore.AgentProfile, error) //nolint:gochecknoglobals // test seam.

// lookupAgentForBrief resolves an agent without importing ctx state in pure builders.
func lookupAgentForBrief(id string) (canvasstore.AgentProfile, error) {
	if agentBriefLookup != nil {
		return agentBriefLookup(id)
	}
	// Pure builder fallback: unknown agents render by id.
	return canvasstore.AgentProfile{}, fmt.Errorf("fabrik: agent %s unresolved in pure brief", id)
}

// BuildMemberBriefing renders a specialist brief with handoff mode instructions.
func BuildMemberBriefing(squad canvasstore.Squad, selfMember canvasstore.SquadMember,
	members []canvasstore.SquadMember, skillsByAgent map[string][]canvasstore.Skill) string {
	var b strings.Builder
	selfName := strings.TrimSpace(selfMember.MemberID)
	if selfMember.MemberType == canvasstore.SquadMemberAgent {
		if a, err := lookupAgentForBrief(selfMember.MemberID); err == nil {
			selfName = agentDisplayName(a)
		}
	} else if strings.TrimSpace(selfMember.Role) != "" {
		selfName = strings.TrimSpace(selfMember.Role)
	}
	role := strings.TrimSpace(selfMember.Role)
	if role == "" {
		role = "member"
	}
	fmt.Fprintf(&b, "# Member Briefing: %s\n", selfName)
	fmt.Fprintf(&b, "Role: %s (squad %s, handoff mode %s).\n", role, squad.Slug, squad.HandoffMode)
	b.WriteString("\n## Peer Roster\n")
	for _, m := range members {
		if m.MemberType == selfMember.MemberType && m.MemberID == selfMember.MemberID {
			continue
		}
		var ag *canvasstore.AgentProfile
		if m.MemberType == canvasstore.SquadMemberAgent {
			if a, err := lookupAgentForBrief(m.MemberID); err == nil {
				c := a
				ag = &c
			}
		}
		v := memberView(m, skillsByAgent[m.MemberID], ag)
		r := strings.TrimSpace(v.Role)
		if r == "" {
			r = "member"
		}
		fmt.Fprintf(&b, "- %s | role: %s\n", v.Mention, r)
	}
	b.WriteString("\n## Squad Instructions\n")
	if strings.TrimSpace(squad.Instructions) != "" {
		b.WriteString(strings.TrimSpace(squad.Instructions) + "\n")
	} else {
		b.WriteString("(no custom squad instructions)\n")
	}
	b.WriteString("Canvas Blackboard: when a Canvas board is linked, inspect context via `canvas_state` " +
		"and persist concrete findings, decisions, or subtasks via `canvas_patch`; do not create " +
		"ephemeral per-step nodes.\n")
	b.WriteString("\n## Handoff Instructions\n")
	if strings.ToLower(strings.TrimSpace(squad.HandoffMode)) == canvasstore.SquadHandoffDirect {
		b.WriteString("Members hand off directly: mention the next owner with " +
			"`[@Peer](mention://agent/<slug>)` and stop. Mention a human to wait for the human. " +
			"If the pair already exchanged 3 rounds, the issue hit 20 handoffs in 24h, the run " +
			"failed, or no valid next owner is named, the server auto-escalates back to the " +
			"Squad Lead.\n")
	} else {
		b.WriteString("Leader assigns: after your work, reply without an explicit `@agent`/`@squad` " +
			"mention and the Squad Lead picks the next step. Mention a peer only to flag them; " +
			"routing still goes through the Lead.\n")
	}
	return b.String()
}

// PreviewSquadBriefs loads a squad + members + skills and renders briefs.
func PreviewSquadBriefs(ctx context.Context, squadID string) (SquadBriefPreview, error) {
	squadID = strings.TrimSpace(squadID)
	if squadID == "" {
		return SquadBriefPreview{}, fmt.Errorf("fabrik: squad id is required")
	}
	sq, err := canvasstore.GetSquad(ctx, squadID)
	if err != nil {
		if bySlug, serr := canvasstore.GetSquadBySlug(ctx, squadID); serr == nil {
			sq = bySlug
		} else {
			return SquadBriefPreview{}, err
		}
	}
	members, err := canvasstore.ListSquadMembers(ctx, sq.ID)
	if err != nil {
		return SquadBriefPreview{}, err
	}
	skillsByAgent := map[string][]canvasstore.Skill{}
	for _, m := range members {
		if m.MemberType != canvasstore.SquadMemberAgent {
			continue
		}
		bindings, berr := canvasstore.ListAgentSkills(ctx, m.MemberID)
		if berr != nil {
			continue
		}
		for _, bd := range bindings {
			if !bd.Enabled {
				continue
			}
			sk, serr := canvasstore.GetSkill(ctx, bd.SkillID)
			if serr != nil {
				continue
			}
			skillsByAgent[m.MemberID] = append(skillsByAgent[m.MemberID], sk)
		}
	}
	prevLookup := agentBriefLookup
	agentBriefLookup = func(id string) (canvasstore.AgentProfile, error) {
		if a, err := canvasstore.GetAgent(ctx, id); err == nil {
			return a, nil
		}
		return canvasstore.GetAgentBySlug(ctx, id)
	}
	defer func() { agentBriefLookup = prevLookup }()
	leaderBrief := BuildLeaderBriefing(sq, members, skillsByAgent, IssueContext{}, true)
	briefs := make([]MemberBrief, 0, len(members))
	for _, m := range members {
		var ag *canvasstore.AgentProfile
		if m.MemberType == canvasstore.SquadMemberAgent {
			if a, aerr := agentBriefLookup(m.MemberID); aerr == nil {
				c := a
				ag = &c
			}
		}
		v := memberView(m, skillsByAgent[m.MemberID], ag)
		briefs = append(briefs, MemberBrief{Member: v, Brief: BuildMemberBriefing(sq, m, members, skillsByAgent)})
	}
	return SquadBriefPreview{Squad: sq, LeaderBrief: leaderBrief, MemberBriefs: briefs, OwnsStatus: true}, nil
}
