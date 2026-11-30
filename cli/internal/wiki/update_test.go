package wiki

import "testing"

func TestBodyHash(t *testing.T) {
	// sha256("abc")
	if got := BodyHash("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("hash %s", got)
	}
	if BodyHash("a") == BodyHash("b") {
		t.Fatal("collision")
	}
}

func TestClassifyPageUpdate(t *testing.T) {
	prev := "# T\n\nSee `a.go:10-20`.\n"
	far := []FileChange{{Path: "a.go", Hunks: []Hunk{{50, 2, 50, 3}}, ChangedLines: 5}}
	farBig := []FileChange{{Path: "a.go", Hunks: []Hunk{{50, 2, 50, 3}}, ChangedLines: 31}}
	over := []FileChange{{Path: "a.go", Hunks: []Hunk{{15, 1, 15, 1}}, ChangedLines: 2}}
	base := PageUpdateInput{AIBuild: true, PrevIsAI: true, HasPrevBody: true, PrevBody: prev}
	with := func(f func(*PageUpdateInput)) PageUpdateInput {
		in := base
		f(&in)
		return in
	}
	rows := []struct {
		name string
		in   PageUpdateInput
		want UpdateTier
	}{
		{"fresh", with(func(i *PageUpdateInput) { i.Fresh = true; i.Changes = far }), TierWrite},
		{"no prev body", with(func(i *PageUpdateInput) { i.HasPrevBody = false }), TierWrite},
		{"ai build over deterministic", with(func(i *PageUpdateInput) { i.PrevIsAI = false }), TierWrite},
		{"no changes", base, TierReuse},
		{"no changes hand edited", with(func(i *PageUpdateInput) { i.HandEdited = true }), TierReuse},
		{"far small", with(func(i *PageUpdateInput) { i.Changes = far }), TierReanchor},
		{"far big", with(func(i *PageUpdateInput) { i.Changes = farBig }), TierEdit},
		{"two files totalling over cap", with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{
				{Path: "a.go", Hunks: []Hunk{{50, 1, 50, 1}}, ChangedLines: 16},
				{Path: "b.go", Hunks: []Hunk{{5, 1, 5, 1}}, ChangedLines: 16},
			}
		}), TierEdit},
		{"overlap", with(func(i *PageUpdateInput) { i.Changes = over }), TierEdit},
		{"insertion inside range", with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Hunks: []Hunk{{14, 0, 15, 2}}, ChangedLines: 2}}
		}), TierEdit},
		{"added", with(func(i *PageUpdateInput) { i.Changes = []FileChange{{Path: "n.go", Added: true, ChangedLines: 1}} }), TierEdit},
		{"deleted", with(func(i *PageUpdateInput) { i.Changes = []FileChange{{Path: "a.go", Deleted: true}} }), TierEdit},
		{"substantial", with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Substantial: true, Hunks: []Hunk{{50, 1, 50, 1}}, ChangedLines: 2}}
		}), TierEdit},
		{"binary", with(func(i *PageUpdateInput) { i.Changes = []FileChange{{Path: "a.go", Binary: true}} }), TierEdit},
		{"snapshots missing", with(func(i *PageUpdateInput) { i.SnapshotsMissing = true; i.Changes = far }), TierEdit},
		{"hand edited overlap", with(func(i *PageUpdateInput) { i.HandEdited = true; i.Changes = over }), TierEdit},
		{"hand edited deterministic page is never write", with(func(i *PageUpdateInput) { i.HandEdited = true; i.PrevIsAI = false; i.Changes = far }), TierReanchor},
		{"deterministic build over ai page", with(func(i *PageUpdateInput) { i.AIBuild = false; i.Changes = over }), TierReanchor},
		{"deterministic build no changes", with(func(i *PageUpdateInput) { i.AIBuild = false }), TierReuse},
		{"deterministic build over deterministic page", with(func(i *PageUpdateInput) { i.AIBuild = false; i.PrevIsAI = false; i.Changes = far }), TierReanchor},
	}
	for _, r := range rows {
		if got := ClassifyPageUpdate(r.in); got != r.want {
			t.Errorf("%s: got %s want %s", r.name, got, r.want)
		}
	}
}
