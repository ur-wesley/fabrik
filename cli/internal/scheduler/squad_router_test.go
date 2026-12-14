package scheduler

import (
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func setupSquad(t *testing.T, handoff string) (canvasstore.Squad, canvasstore.AgentProfile,
	canvasstore.AgentProfile, canvasstore.AgentProfile) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := t.Context()
	lead, err := canvasstore.CreateAgent(ctx, canvasstore.AgentInput{Slug: "t-lead-" + handoff + "-" +
		strings.ReplaceAll(t.Name(), "/", "-"), Name: "Lead", Role: "lead", Provider: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	w1, err := canvasstore.CreateAgent(ctx, canvasstore.AgentInput{Slug: "t-w1-" + strings.ReplaceAll(t.Name(),
		"/", "-"), Name: "Builder", Role: "teammate", Provider: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	w2, err := canvasstore.CreateAgent(ctx, canvasstore.AgentInput{Slug: "t-w2-" + strings.ReplaceAll(t.Name(),
		"/", "-"), Name: "Reviewer", Role: "teammate", Provider: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	sq, err := canvasstore.CreateSquad(ctx, canvasstore.SquadInput{Slug: "t-sq-" +
		strings.ReplaceAll(strings.ToLower(t.Name()), "/",
			"-"), Name: "T", LeaderID: lead.ID, HandoffMode: handoff, Instructions: "custom routing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err4 := canvasstore.AddSquadMember(ctx, sq.ID, "agent", w1.ID, "builder"); err4 != nil {
		t.Fatal(err4)
	}
	if _, err3 := canvasstore.AddSquadMember(ctx, sq.ID, "agent", w2.ID, "reviewer"); err3 != nil {
		t.Fatal(err3)
	}
	sq, err = canvasstore.GetSquad(ctx, sq.ID)
	if err != nil {
		t.Fatal(err)
	}
	return sq, lead, w1, w2
}

func TestParseMentionsStructuredAndBare(t *testing.T) {
	got := ParseMentions("hi [@Builder](mention://agent/builder) and @reviewer")
	if len(got) != 2 {
		t.Fatalf("mentions: %+v", got)
	}
	if got[0].Kind != "agent" || got[0].Slug != "builder" {
		t.Fatalf("first: %+v", got[0])
	}
	sq := ParseMentions("ping [@S](mention://squad/delivery-squad)")
	if len(sq) != 1 || sq[0].Kind != "squad" {
		t.Fatalf("squad: %+v", sq)
	}
	h := ParseMentions("wait [@Human](mention://human/me)")
	if len(h) != 1 || h[0].Kind != "human" {
		t.Fatalf("human: %+v", h)
	}
}

func TestNoteSuppresses(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "leader")
	_ = lead
	ctx := t.Context()
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID,
		CommentBody: "/note hello @builder", IsNote: true, AuthorMemberID: w1.ID})
	if err != nil || !d.Suppress {
		t.Fatalf("note: %+v %v", d, err)
	}
	d, err = EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, CommentBody: "/note do not wake"})
	if err != nil || !d.Suppress || d.SuppressReason != "note" {
		t.Fatalf("note body: %+v %v", d, err)
	}
}

func TestLeadSelfTriggerSuppressed(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "leader")
	ctx := t.Context()
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID,
		CommentBody: "working on it", SourceRunAgentID: lead.ID, AuthorMemberID: lead.ID})
	if err != nil || !d.Suppress {
		t.Fatalf("self: %+v %v", d, err)
	}
	_ = w1
}

func TestExplicitRoutesOnlyToNamed(t *testing.T) {
	sq, _, w1, _ := setupSquad(t, "leader")
	ctx := t.Context()
	body := "[@" + w1.Name + "](mention://agent/" + w1.Slug + ") please take this"
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, CommentBody: body,
		AuthorMemberID: sq.LeaderID})
	if err != nil {
		t.Fatal(err)
	}
	if d.Suppress || d.WakeLead || len(d.Targets) != 1 || d.Targets[0].ID != w1.ID {
		t.Fatalf("explicit: %+v", d)
	}
}

func TestLeaderModeFallbackWakesLead(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "leader")
	ctx := t.Context()
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID,
		CommentBody: "done with my part", SourceRunAgentID: w1.ID, AuthorMemberID: w1.ID})
	if err != nil || !d.WakeLead || d.WakeLeadID != lead.ID {
		t.Fatalf("leader fallback: %+v %v", d, err)
	}
	if d.Escalated {
		t.Fatalf("leader fallback must not escalate: %+v", d)
	}
}

func TestDirectPeerRoutesDirectly(t *testing.T) {
	sq, _, w1, w2 := setupSquad(t, "direct")
	ctx := t.Context()
	body := "[@" + w2.Name + "](mention://agent/" + w2.Slug + ") your turn"
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, RepoPath: "/r",
		IssueID: "iss-direct-1", CommentBody: body, SourceRunAgentID: w1.ID, AuthorMemberID: w1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if d.WakeLead || d.Escalated || len(d.Targets) != 1 || d.Targets[0].ID != w2.ID {
		t.Fatalf("direct: %+v", d)
	}
}

func TestDirectHumanWaitsForHuman(t *testing.T) {
	sq, _, w1, _ := setupSquad(t, "direct")
	ctx := t.Context()
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID,
		CommentBody: "need [@Human](mention://human/me) input", AuthorMemberID: w1.ID})
	if err != nil || !d.Suppress || d.SuppressReason != "human_wait" {
		t.Fatalf("human: %+v %v", d, err)
	}
}

func TestDirectRound3Escalates(t *testing.T) {
	sq, lead, w1, w2 := setupSquad(t, "direct")
	ctx := t.Context()
	for i := 0; i < 3; i++ {
		_, err := canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{SquadID: sq.ID,
			IssueID: "iss-r3", RepoPath: "/r", Verdict: "handoff", FromMemberID: w1.ID, ToMemberID: w2.ID, Round: i + 1})
		if err != nil {
			t.Fatal(err)
		}
	}
	body := "[@" + w2.Name + "](mention://agent/" + w2.Slug + ") again"
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, RepoPath: "/r",
		IssueID: "iss-r3", CommentBody: body, AuthorMemberID: w1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !d.WakeLead || !d.Escalated || d.WakeLeadID != lead.ID {
		t.Fatalf("round3: %+v", d)
	}
	//nolint:errcheck // best-effort read; an empty list is the fallback.
	acts, _ := canvasstore.ListSquadActivity(ctx, sq.ID)
	found := false
	for _, a := range acts {
		if a.Verdict == "escalated" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected escalated activity")
	}
}

func TestDirectDailyCapEscalates(t *testing.T) {
	sq, lead, _, _ := setupSquad(t, "direct")
	ctx := t.Context()
	//nolint:errcheck // test fixture setup.
	a, _ := canvasstore.CreateAgent(ctx, canvasstore.AgentInput{Slug: "cap-a", Name: "A", Provider: "opencode"})
	//nolint:errcheck // test fixture setup.
	b, _ := canvasstore.CreateAgent(ctx, canvasstore.AgentInput{Slug: "cap-b", Name: "B", Provider: "opencode"})
	for i := 0; i < 20; i++ {
		_, err := canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{SquadID: sq.ID,
			IssueID: "iss-cap", RepoPath: "/r", Verdict: "handoff", FromMemberID: a.ID, ToMemberID: b.ID})
		if err != nil {
			t.Fatal(err)
		}
	}
	body := "[@" + b.Name + "](mention://agent/" + b.Slug + ") go"
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, RepoPath: "/r",
		IssueID: "iss-cap", CommentBody: body, AuthorMemberID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Escalated || !d.WakeLead || d.WakeLeadID != lead.ID {
		t.Fatalf("cap: %+v", d)
	}
}

func TestDirectNoOwnerEscalates(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "direct")
	ctx := t.Context()
	d, err := EvaluateSquadCommentRouting(ctx, SquadCommentRouteInput{SquadID: sq.ID, RepoPath: "/r",
		IssueID: "iss-noowner", CommentBody: "all done, no mention", AuthorMemberID: w1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Escalated || !d.WakeLead || d.WakeLeadID != lead.ID {
		t.Fatalf("no owner: %+v", d)
	}
}

func TestEscalateRunFailure(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "direct")
	ctx := t.Context()
	wake, err := EscalateSquadRunFailure(ctx, sq.ID, "/r", "iss-f", w1.ID, "run-9", "boom")
	if err != nil || wake.LeadAgentID != lead.ID {
		t.Fatalf("wake: %+v %v", wake, err)
	}
	//nolint:errcheck // best-effort read; an empty list is the fallback.
	acts, _ := canvasstore.ListSquadActivity(ctx, sq.ID)
	if len(acts) == 0 || acts[len(acts)-1].Verdict != "escalated" {
		t.Fatalf("acts: %+v", acts)
	}
}

func TestNoActionSilentGuard(t *testing.T) {
	sq, _, _, _ := setupSquad(t, "leader") //nolint:dogsled // this test only needs the squad.
	ctx := t.Context()
	_, err := canvasstore.RecordSquadActivity(ctx, canvasstore.SquadActivityInput{SquadID: sq.ID,
		Verdict: "no_action", RunID: "run-silent-1", Reason: "nothing"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateCommentAllowedForRun(ctx, "run-silent-1"); err == nil || !strings.Contains(err.Error(),
		"squad_no_action_silent") {
		t.Fatalf("expected silent err, got %v", err)
	}
	if err := ValidateCommentAllowedForRun(ctx, "run-other"); err != nil {
		t.Fatalf("other run allowed: %v", err)
	}
}

func TestBriefingGolden(t *testing.T) {
	sq, lead, w1, _ := setupSquad(t, "leader")
	ctx := t.Context()
	members, err := canvasstore.ListSquadMembers(ctx, sq.ID)
	if err != nil {
		t.Fatal(err)
	}
	agentBriefLookup = func(id string) (canvasstore.AgentProfile, error) {
		if id == lead.ID {
			return lead, nil
		}
		if id == w1.ID {
			return w1, nil
		}
		if a, err2 := canvasstore.GetAgent(ctx, id); err2 == nil {
			return a, nil
		}
		return canvasstore.GetAgentBySlug(ctx, id)
	}
	defer func() { agentBriefLookup = nil }()
	skillsByAgent := map[string][]canvasstore.Skill{w1.ID: {{Name: "TDD", Slug: "tdd"}}}
	owns := BuildLeaderBriefing(sq, members, skillsByAgent, IssueContext{IssueID: "f-1", Title: "T",
		Status: "active"}, true)
	for _, want := range []string{"Squad Operating Protocol", "mention://agent/", "fabrik squad activity",
		"squad_activity", "no_action", "Stop immediately", "in_review", "never `done`",
		"Canvas Blackboard", "canvas_state", "canvas_patch", "ephemeral per-step",
		"Squad Roster", "Squad Instructions", "custom routing", "TDD"} {
		if !strings.Contains(owns, want) {
			t.Fatalf("leader brief missing %q", want)
		}
	}
	guest := BuildLeaderBriefing(sq, members, skillsByAgent, IssueContext{IssueID: "f-1"}, false)
	if !strings.Contains(guest, "forbid changing issue status") && !strings.Contains(guest, "explicitly forbid") {
		t.Fatalf("guest brief must forbid status changes: %s", guest)
	}
	var self canvasstore.SquadMember
	for _, m := range members {
		if m.MemberID == w1.ID {
			self = m
		}
	}
	mb := BuildMemberBriefing(sq, self, members, skillsByAgent)
	for _, want := range []string{"Member Briefing", "Peer Roster", "mention://agent/",
		"Canvas Blackboard", "canvas_state", "canvas_patch", "ephemeral per-step",
		"Squad Instructions", "custom routing", "Handoff Instructions"} {
		if !strings.Contains(mb, want) {
			t.Fatalf("member brief missing %q", want)
		}
	}
	// Delivery of preview works end to end.
	prev, err := PreviewSquadBriefs(ctx, sq.ID)
	if err != nil || prev.LeaderBrief == "" || len(prev.MemberBriefs) == 0 {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	_ = time.Now
}
