package canvasstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillCRUDAndCaps(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	s, err := CreateSkill(ctx, SkillInput{Slug: "my-skill", Name: "My Skill", Content: "# skill", SourceKind: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err4 := UpsertSkillFile(ctx, s.ID, "helper.md", "hello"); err4 != nil {
		t.Fatal(err4)
	}
	if _, err4 := UpsertSkillFile(ctx, s.ID, "../evil.md", "x"); err4 == nil {
		t.Fatal("expected path traversal error")
	}
	big := strings.Repeat("x", SkillMaxFileBytes+1)
	if _, err4 := UpsertSkillFile(ctx, s.ID, "big.md", big); err4 == nil {
		t.Fatal("expected 1MiB cap error")
	}
	files, err := ListSkillFiles(ctx, s.ID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %+v %v", files, err)
	}
	if files[0].SHA256 == "" {
		t.Fatal("expected sha")
	}
	// Agent binding toggles.
	a, err := CreateAgent(ctx, AgentInput{Slug: "sk-agent", Provider: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	if err4 := SetAgentSkillEnabled(ctx, a.ID, s.ID, true); err4 != nil {
		t.Fatal(err4)
	}
	bindings, err := ListAgentSkills(ctx, a.ID)
	if err != nil || len(bindings) != 1 || !bindings[0].Enabled {
		t.Fatalf("bindings: %+v %v", bindings, err)
	}
	if err4 := SetAgentSkillEnabled(ctx, a.ID, s.ID, false); err4 != nil {
		t.Fatal(err4)
	}
	bindings, err = ListAgentSkills(ctx, a.ID)
	if err != nil || len(bindings) != 1 || bindings[0].Enabled {
		t.Fatalf("disable: %+v %v", bindings, err)
	}
	agents, err := ListSkillAgents(ctx, s.ID)
	if err != nil || len(agents) != 1 {
		t.Fatalf("skill agents: %+v %v", agents, err)
	}
	if err3 := DeleteSkillFile(ctx, s.ID, "helper.md"); err3 != nil {
		t.Fatal(err3)
	}
	files, err = ListSkillFiles(ctx, s.ID)
	if err != nil || len(files) != 0 {
		t.Fatalf("after delete: %+v %v", files, err)
	}
	upd, err := UpdateSkill(ctx, s.ID, SkillInput{Description: "d2"})
	if err != nil || upd.Description != "d2" || upd.Slug != "my-skill" {
		t.Fatalf("update: %+v %v", upd, err)
	}
}

func TestImportLocalSkillDir(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.md"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ImportLocalSkillDir(ctx, dir, "local-one")
	if err != nil {
		t.Fatal(err)
	}
	if s.SourceKind != "local" {
		t.Fatalf("kind: %q", s.SourceKind)
	}
	files, err := ListSkillFiles(ctx, s.ID)
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %+v %v", files, err)
	}
	// Re-import same slug updates rather than duplicating.
	if err2 := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# local v2"), 0o644); err2 != nil {
		t.Fatal(err2)
	}
	s2, err := ImportLocalSkillDir(ctx, dir, "local-one")
	if err != nil {
		t.Fatal(err)
	}
	if s2.ID != s.ID || !strings.Contains(s2.Content, "v2") {
		t.Fatalf("reimport: %+v", s2)
	}
}

func TestSkillSlugValidation(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetSharedPoolForTest()
	t.Cleanup(ResetSharedPoolForTest)
	ctx := t.Context()

	if _, err := CreateSkill(ctx, SkillInput{Slug: "bad slug!"}); err == nil {
		t.Fatal("expected slug error")
	}
	if _, err := CreateSkill(ctx, SkillInput{Slug: "ok", SourceKind: "bogus"}); err == nil {
		t.Fatal("expected source error")
	}
	if _, err := ImportLocalSkillDir(ctx, t.TempDir(), "missing-skill-md"); err == nil {
		t.Fatal("expected SKILL.md error")
	}
}

func TestScanLocalRuntimeSkillsNoHome(t *testing.T) {
	got := ScanLocalRuntimeSkills()
	// Must not panic; result may be empty on CI.
	_ = got
}
