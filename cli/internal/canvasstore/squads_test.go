package canvasstore

import (
	"testing"
	"time"
)

func mustAgent(t *testing.T, slug string) AgentProfile {
	t.Helper()
	a, err := CreateAgent(t.Context(), AgentInput{Slug: slug, Name: slug, Role: "teammate", Provider: "opencode"})
	if err != nil {
		// Reuse existing slug.
		ex, gerr := GetAgentBySlug(t.Context(), slug)
		if gerr != nil {
			t.Fatalf("CreateAgent %s: %v", slug, err)
		}
		return ex
	}
	return a
}

func TestSquadCRUDLeaderAutoMember(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	lead := mustAgent(t, "sq-lead-1")
	m, err := CreateSquad(ctx, SquadInput{Slug: "sq-alpha", Name: "Alpha", LeaderID: lead.ID, HandoffMode: "leader"})
	if err != nil {
		t.Fatal(err)
	}
	if m.LeaderID != lead.ID {
		t.Fatalf("leader not set: %+v", m)
	}
	members, err := ListSquadMembers(ctx, m.ID)
	if err != nil || len(members) != 1 {
		t.Fatalf("leader auto-member: %+v %v", members, err)
	}
	got, err := GetSquadBySlug(ctx, "sq-alpha")
	if err != nil || got.ID != m.ID {
		t.Fatalf("GetSquadBySlug: %+v %v", got, err)
	}
	list, err := ListSquads(ctx, false)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSquads: %+v %v", list, err)
	}
	upd, err := UpdateSquad(ctx, m.ID, SquadInput{Name: "Alpha 2", HandoffMode: "direct"})
	if err != nil || upd.Name != "Alpha 2" || upd.HandoffMode != "direct" {
		t.Fatalf("UpdateSquad: %+v %v", upd, err)
	}
	if _, err := UpdateSquad(ctx, m.ID, SquadInput{HandoffMode: "bogus"}); err == nil {
		t.Fatal("expected bad handoff error")
	}
}

func TestSetSquadLeaderAutoAdds(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	a := mustAgent(t, "sq-lead-a")
	b := mustAgent(t, "sq-lead-b")
	sq, err := CreateSquad(ctx, SquadInput{Slug: "sq-beta", LeaderID: a.ID})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := SetSquadLeader(ctx, sq.ID, b.ID)
	if err != nil || moved.LeaderID != b.ID {
		t.Fatalf("SetSquadLeader: %+v %v", moved, err)
	}
	members, err := ListSquadMembers(ctx, sq.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range members {
		found[m.MemberID] = true
	}
	if !found[a.ID] || !found[b.ID] {
		t.Fatalf("both leaders must be members: %+v", members)
	}
	if _, err := SetSquadLeader(ctx, sq.ID, "missing-agent"); err == nil {
		t.Fatal("expected missing leader error")
	}
}

func TestSquadMemberAddRemoveLeaderGuard(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	lead := mustAgent(t, "sq-lead-g")
	other := mustAgent(t, "sq-member-g")
	sq, err := CreateSquad(ctx, SquadInput{Slug: "sq-gamma", LeaderID: lead.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err4 := AddSquadMember(ctx, sq.ID, "agent", other.ID, "builder"); err4 != nil {
		t.Fatal(err4)
	}
	if err4 := RemoveSquadMember(ctx, sq.ID, "agent", lead.ID); err4 == nil {
		t.Fatal("expected leader removal guard")
	}
	if err4 := RemoveSquadMember(ctx, sq.ID, "agent", other.ID); err4 != nil {
		t.Fatal(err4)
	}
	if _, err4 := AddSquadMember(ctx, sq.ID, "human", "me", "requester"); err4 != nil {
		t.Fatal(err4)
	}
	members, err := ListSquadMembers(ctx, sq.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %+v", members)
	}
}

func TestArchiveSquadKeepsHistory(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	lead := mustAgent(t, "sq-lead-arch")
	sq, err := CreateSquad(ctx, SquadInput{Slug: "sq-arch", LeaderID: lead.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err4 := RecordSquadActivity(ctx, SquadActivityInput{SquadID: sq.ID, IssueID: "f-1",
		Verdict: "action", Reason: "dispatch"}); err4 != nil {
		t.Fatal(err)
	}
	arch, err := ArchiveSquad(ctx, sq.ID)
	if err != nil {
		t.Fatal(err)
	}
	if arch.ArchivedAt == "" || arch.LeaderID != lead.ID {
		t.Fatalf("archive must keep former leader: %+v", arch)
	}
	acts, err := ListSquadActivity(ctx, sq.ID)
	if err != nil || len(acts) != 1 {
		t.Fatalf("history kept: %+v %v", acts, err)
	}
	visible, err := ListSquads(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range visible {
		if s.ID == sq.ID {
			t.Fatal("archived squad visible without includeArchived")
		}
	}
	all, err := ListSquads(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range all {
		if s.ID == sq.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("archived squad missing with includeArchived")
	}
}

func TestSquadActivityCounts(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	lead := mustAgent(t, "sq-lead-cnt")
	sq, err := CreateSquad(ctx, SquadInput{Slug: "sq-cnt", LeaderID: lead.ID})
	if err != nil {
		t.Fatal(err)
	}
	a := mustAgent(t, "sq-a-cnt")
	b := mustAgent(t, "sq-b-cnt")
	if _, err4 := AddSquadMember(ctx, sq.ID, "agent", a.ID, ""); err4 != nil {
		t.Fatal(err4)
	}
	if _, err4 := AddSquadMember(ctx, sq.ID, "agent", b.ID, ""); err4 != nil {
		t.Fatal(err4)
	}
	if _, err3 := RecordSquadActivity(ctx, SquadActivityInput{SquadID: sq.ID, IssueID: "iss-1",
		RepoPath: "/r", RunID: "run-1", Verdict: "no_action", Reason: "nothing"}); err3 != nil {
		t.Fatal(err)
	}
	has, err := HasNoActionInRun(ctx, "run-1")
	if err != nil || !has {
		t.Fatalf("HasNoActionInRun: %v %v", has, err)
	}
	has, err = HasNoActionInRun(ctx, "run-other")
	if err != nil || has {
		t.Fatalf("HasNoActionInRun false: %v %v", has, err)
	}
	for i := 0; i < 2; i++ {
		if _, err2 := RecordSquadActivity(ctx, SquadActivityInput{SquadID: sq.ID, IssueID: "iss-1",
			RepoPath: "/r", Verdict: "handoff", FromMemberID: a.ID, ToMemberID: b.ID, Round: i + 1}); err2 != nil {
			t.Fatal(err)
		}
	}
	n, err := CountPairRounds(ctx, "/r", "iss-1", a.ID, b.ID)
	if err != nil || n != 2 {
		t.Fatalf("CountPairRounds: %d %v", n, err)
	}
	// Reverse direction counts too.
	n, err = CountPairRounds(ctx, "/r", "iss-1", b.ID, a.ID)
	if err != nil || n != 2 {
		t.Fatalf("CountPairRounds reverse: %d %v", n, err)
	}
	recent, err := CountRecentDirectHandoffs(ctx, "/r", "iss-1", time.Now().Add(-24*time.Hour))
	if err != nil || recent != 2 {
		t.Fatalf("CountRecentDirectHandoffs: %d %v", recent, err)
	}
	old, err := CountRecentDirectHandoffs(ctx, "/r", "iss-1", time.Now().Add(time.Hour))
	if err != nil || old != 0 {
		t.Fatalf("CountRecentDirectHandoffs future: %d %v", old, err)
	}
}
