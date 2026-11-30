package wiki

import (
	"reflect"
	"testing"
)

func TestOutlineFromManifestDropsMissingFilesKeepsPage(t *testing.T) {
	m := Manifest{Pages: []PageRecord{
		{Slug: "index", Title: "Overview", Kind: "index", Path: "index.md", Order: 0, SourceFiles: []string{"README.md"}},
		{Slug: "core", ParentSlug: "", Title: "Core", Kind: "section", Path: "core.md", Order: 1, Summary: "s",
			SourceFiles: []string{"old/a.go", "keep/b.go"}, FocusQuestions: []string{"q?"}},
		{Slug: "core/moved", ParentSlug: "core", Title: "Moved", Kind: "subsystem", Path: "core/moved.md", Order: 2,
			SourceFiles: []string{"old/c.go"}},
	}}
	exists := func(rel string) bool { return rel != "old/a.go" && rel != "old/c.go" }
	specs, missing := OutlineFromManifest(m, exists)
	if len(specs) != 3 {
		t.Fatalf("specs=%d", len(specs))
	}
	if !reflect.DeepEqual(specs[1].SourceFiles, []string{"keep/b.go"}) || specs[1].FocusQuestions[0] != "q?" {
		t.Fatalf("core=%+v", specs[1])
	}
	if specs[2].Slug != "core/moved" || specs[2].RelPath != "core/moved.md" ||
		specs[2].ParentSlug != "core" || len(specs[2].SourceFiles) != 0 {
		t.Fatalf("moved=%+v", specs[2])
	}
	if !reflect.DeepEqual(missing, []string{"core/moved"}) {
		t.Fatalf("missing=%v", missing)
	}
}

func TestUncoveredSubsystems(t *testing.T) {
	facts := &RepoFacts{Subsystems: []Subsystem{
		{ID: "a", Files: []string{"a/1.go", "a/2.go", "a/3.go"}},
		{ID: "b", Files: []string{"b/1.go", "b/2.go"}},
		{ID: "c", Files: []string{"c/1.go", "c/2.go", "c/3.go"}},
	}}
	specs := []PageSpec{{Slug: "x", SourceFiles: []string{"c/2.go"}}}
	got := UncoveredSubsystems(facts, specs, 3)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("got=%+v", got)
	}
	if UncoveredSubsystems(nil, specs, 3) != nil {
		t.Fatal("nil facts")
	}
}

func TestMergeExtensionKeepsExistingSlugs(t *testing.T) {
	specs := []PageSpec{
		{Slug: "index", Order: 0},
		{Slug: "core", Order: 1},
		{Slug: "core/a", ParentSlug: "core", Order: 2},
		{Slug: "other", Order: 3},
		{Slug: "development", Order: 4},
	}
	added := []PageSpec{
		{Slug: "core", Title: "dup"},
		{Slug: "core/b", ParentSlug: "core"},
		{Slug: "fresh"},
	}
	got := MergeExtension(specs, added)
	var slugs []string
	for i, s := range got {
		slugs = append(slugs, s.Slug)
		if s.Order != i {
			t.Fatalf("order %d at %d", s.Order, i)
		}
	}
	want := []string{"index", "core", "core/a", "core/b", "other", "fresh", "development"}
	if !reflect.DeepEqual(slugs, want) {
		t.Fatalf("got %v want %v", slugs, want)
	}
	for _, s := range got {
		if s.Slug == "core" && s.Title == "dup" {
			t.Fatal("existing page replaced")
		}
	}
}
