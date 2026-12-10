package canvasstore

import (
	"testing"
)

func TestAgentCRUDArchiveRestoreDuplicate(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	a, err := CreateAgent(ctx, AgentInput{Slug: "builder-x", Name: "Builder X", Role: "teammate", Provider: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Slug != "builder-x" || a.MaxConcurrentRuns != 1 {
		t.Fatalf("unexpected agent: %+v", a)
	}
	got, err := GetAgentBySlug(ctx, "builder-x")
	if err != nil || got.ID != a.ID {
		t.Fatalf("GetAgentBySlug: %+v %v", got, err)
	}
	upd, err := UpdateAgent(ctx, a.ID, AgentInput{Model: "m1"})
	if err != nil || upd.Model != "m1" || upd.Slug != "builder-x" {
		t.Fatalf("UpdateAgent: %+v %v", upd, err)
	}
	if _, err4 := UpdateAgent(ctx, a.ID, AgentInput{ConversationStarters: []string{"a", "b", "c", "d"}}); err4 == nil {
		t.Fatal("expected starter cap error")
	}
	dup, err := DuplicateAgent(ctx, a.ID, "builder-y")
	if err != nil || dup.Slug != "builder-y" || dup.Model != "m1" {
		t.Fatalf("DuplicateAgent: %+v %v", dup, err)
	}
	arch, err := ArchiveAgent(ctx, dup.ID)
	if err != nil || arch.ArchivedAt == "" {
		t.Fatalf("ArchiveAgent: %+v %v", arch, err)
	}
	list, err := ListAgents(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.ID == dup.ID {
			t.Fatal("archived agent listed without includeArchived")
		}
	}
	all, err := ListAgents(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range all {
		if x.ID == dup.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("archived agent missing with includeArchived")
	}
	rest, err := RestoreAgent(ctx, dup.ID)
	if err != nil || rest.ArchivedAt != "" {
		t.Fatalf("RestoreAgent: %+v %v", rest, err)
	}
}

func TestArchiveAgentBlockedBySquadLeadership(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	if err := EnsureDefaultAgentsAndSquads(ctx); err != nil {
		t.Fatal(err)
	}
	lead, err := GetAgentBySlug(ctx, "lead")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ArchiveAgent(ctx, lead.ID); err == nil {
		t.Fatal("expected archive to fail for active squad leader")
	}
}

func TestEnsureDefaultAgentsAndSquadsIdempotent(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	if err := EnsureDefaultAgentsAndSquads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDefaultAgentsAndSquads(ctx); err != nil {
		t.Fatal(err)
	}
	agents, err := ListAgents(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) < 9 {
		t.Fatalf("expected >=9 seeded agents, got %d", len(agents))
	}
	// User edits must not be overwritten.
	b, err := GetAgentBySlug(ctx, "builder")
	if err != nil {
		t.Fatal(err)
	}
	if _, err3 := UpdateAgent(ctx, b.ID, AgentInput{Model: "custom-model"}); err3 != nil {
		t.Fatal(err)
	}
	if err2 := EnsureDefaultAgentsAndSquads(ctx); err2 != nil {
		t.Fatal(err2)
	}
	again, err := GetAgentBySlug(ctx, "builder")
	if err != nil || again.Model != "custom-model" {
		t.Fatalf("user edit overwritten: %+v %v", again, err)
	}
	// Delivery squad seeded.
	db, err := ensureDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDB(db)
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_squads WHERE slug = 'delivery-squad'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("delivery squad missing: %d", n)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_squad_members WHERE squad_id = (SELECT id FROM canvas_squads WHERE
				slug = 'delivery-squad')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Fatalf("expected 5 delivery squad members, got %d", n)
	}
}

func TestNormalizeCanvasAgentHandles(t *testing.T) {
	if got, err := NormalizeCanvasAgent("agent:builder"); err != nil || got != "agent:builder" {
		t.Fatalf("agent handle: %q %v", got, err)
	}
	if got, err := NormalizeCanvasAgent("squad:delivery-squad"); err != nil || got != "squad:delivery-squad" {
		t.Fatalf("squad handle: %q %v", got, err)
	}
	if _, err := NormalizeCanvasAgent("agent:"); err == nil {
		t.Fatal("expected error for empty agent slug")
	}
	if _, err := NormalizeCanvasAgent("squad:bad slug!"); err == nil {
		t.Fatal("expected error for bad squad slug")
	}
	if _, err := NormalizeCanvasAgent("nope"); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if got, err := NormalizeCanvasAgent(""); err != nil || got != DefaultCanvasAgent {
		t.Fatalf("empty default: %q %v", got, err)
	}
}

func TestNormalizeBuildAgentHandles(t *testing.T) {
	if got, err := NormalizeBuildAgent("agent:builder"); err != nil || got != "agent:builder" {
		t.Fatalf("agent handle: %q %v", got, err)
	}
	if got, err := NormalizeBuildAgent("squad:delivery-squad"); err != nil || got != "squad:delivery-squad" {
		t.Fatalf("squad handle: %q %v", got, err)
	}
	if got, err := NormalizeBuildAgent(""); err != nil || got != "" {
		t.Fatalf("empty: %q %v", got, err)
	}
	if _, err := NormalizeBuildAgent("nope"); err == nil {
		t.Fatal("expected error for unknown build agent")
	}
	if got, err := NormalizeBuildAgent("orchestrator"); err != nil || got != "orchestrator" {
		t.Fatalf("builtin: %q %v", got, err)
	}
}

func TestRunContextReceiptRoundTrip(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	saved, err := SaveRunContextReceipt(ctx, RunContextReceipt{
		JobID: "job-1", AgentID: "a1", BriefSHA256: "abc",
		Skills: []string{"s1"}, MaterializedPaths: []string{"p1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.JobID != "job-1" {
		t.Fatalf("unexpected: %+v", saved)
	}
	got, err := GetRunContextReceipt(ctx, "job-1")
	if err != nil || got.BriefSHA256 != "abc" || len(got.Skills) != 1 {
		t.Fatalf("receipt: %+v %v", got, err)
	}
	if _, err := GetRunContextReceipt(ctx, "missing"); err == nil {
		t.Fatal("expected missing receipt error")
	}
}
