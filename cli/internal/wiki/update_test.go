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
		want UpdateTier
		in   PageUpdateInput
	}{
		{name: "fresh", in: with(func(i *PageUpdateInput) { i.Fresh = true; i.Changes = far }), want: TierWrite},
		{name: "no prev body", in: with(func(i *PageUpdateInput) { i.HasPrevBody = false }), want: TierWrite},
		{name: "ai build over deterministic", in: with(func(i *PageUpdateInput) { i.PrevIsAI = false }), want: TierWrite},
		{name: "no changes", in: base, want: TierReuse},
		{name: "no changes hand edited", in: with(func(i *PageUpdateInput) { i.HandEdited = true }), want: TierReuse},
		{name: "far small", in: with(func(i *PageUpdateInput) { i.Changes = far }), want: TierReanchor},
		{name: "far big", in: with(func(i *PageUpdateInput) { i.Changes = farBig }), want: TierEdit},
		{name: "two files totalling over cap", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{
				{Path: "a.go", Hunks: []Hunk{{50, 1, 50, 1}}, ChangedLines: 16},
				{Path: "b.go", Hunks: []Hunk{{5, 1, 5, 1}}, ChangedLines: 16},
			}
		}), want: TierEdit},
		{name: "overlap", in: with(func(i *PageUpdateInput) { i.Changes = over }), want: TierEdit},
		{name: "insertion inside range", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Hunks: []Hunk{{14, 0, 15, 2}}, ChangedLines: 2}}
		}), want: TierEdit},
		{name: "added", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "n.go", Added: true, ChangedLines: 1}}
		}), want: TierEdit},
		{name: "deleted", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Deleted: true}}
		}), want: TierEdit},
		{name: "substantial", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Substantial: true, Hunks: []Hunk{{50, 1, 50, 1}}, ChangedLines: 2}}
		}), want: TierEdit},
		{name: "binary", in: with(func(i *PageUpdateInput) {
			i.Changes = []FileChange{{Path: "a.go", Binary: true}}
		}), want: TierEdit},
		{name: "snapshots missing", in: with(func(i *PageUpdateInput) {
			i.SnapshotsMissing = true
			i.Changes = far
		}), want: TierEdit},
		{name: "hand edited overlap", in: with(func(i *PageUpdateInput) {
			i.HandEdited = true
			i.Changes = over
		}), want: TierEdit},
		{name: "hand edited deterministic page is never write", in: with(func(i *PageUpdateInput) {
			i.HandEdited = true
			i.PrevIsAI = false
			i.Changes = far
		}), want: TierReanchor},
		{name: "deterministic build over ai page", in: with(func(i *PageUpdateInput) {
			i.AIBuild = false
			i.Changes = over
		}), want: TierReanchor},
		{name: "deterministic build no changes", in: with(func(i *PageUpdateInput) { i.AIBuild = false }), want: TierReuse},
		{name: "deterministic build over deterministic page", in: with(func(i *PageUpdateInput) {
			i.AIBuild = false
			i.PrevIsAI = false
			i.Changes = far
		}), want: TierReanchor},
	}
	for _, r := range rows {
		if got := ClassifyPageUpdate(r.in); got != r.want {
			t.Errorf("%s: got %s want %s", r.name, got, r.want)
		}
	}
}
