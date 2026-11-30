package wiki

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestParseHunks(t *testing.T) {
	diff := "--- a/x\n+++ b/x\n@@ -10,3 +10,5 @@ func f()\n a\n@@ -40 +42,0 @@\n-b\n"
	got := ParseHunks(diff)
	want := []Hunk{{10, 3, 10, 5}, {40, 1, 42, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestRemapLine(t *testing.T) {
	h := []Hunk{{10, 3, 10, 5}}
	cases := []struct {
		in, out int
		ok      bool
	}{{5, 5, true}, {20, 22, true}, {11, 0, false}, {10, 0, false}, {13, 15, true}}
	for _, c := range cases {
		got, ok := RemapLine(h, c.in)
		if ok != c.ok || (ok && got != c.out) {
			t.Errorf("RemapLine(%d)=%d,%v want %d,%v", c.in, got, ok, c.out, c.ok)
		}
	}
	ins := []Hunk{{5, 0, 5, 2}}
	if got, ok := RemapLine(ins, 5); !ok || got != 5 {
		t.Errorf("line before insertion: %d %v", got, ok)
	}
	if got, ok := RemapLine(ins, 6); !ok || got != 8 {
		t.Errorf("line after insertion: %d %v", got, ok)
	}
}

func writeTmp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDiffFileModifiedAddedDeleted(t *testing.T) {
	dir := t.TempDir()
	oldP := writeTmp(t, dir, "old.txt", "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\n")
	newP := writeTmp(t, dir, "new.txt", "a\nb\nc\nd\nX\nf\ng\nh\ni\nj\n")
	ch, err := DiffFile(context.Background(), exec.OSRunner{}, oldP, newP, "pkg/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if ch.Path != "pkg/f.txt" || ch.ChangedLines != 2 || ch.Added || ch.Deleted {
		t.Fatalf("modified: %+v", ch)
	}
	if !strings.Contains(ch.Diff, "--- a/pkg/f.txt") || !strings.Contains(ch.Diff, "+++ b/pkg/f.txt") ||
		strings.Contains(ch.Diff, dir) {
		t.Fatalf("headers not rewritten: %q", ch.Diff)
	}
	if want := []Hunk{{5, 1, 5, 1}}; !reflect.DeepEqual(ch.Hunks, want) {
		t.Fatalf("hunks %v want %v", ch.Hunks, want)
	}

	add, err := DiffFile(context.Background(), exec.OSRunner{}, "", newP, "n.txt")
	if err != nil || !add.Added || add.ChangedLines != 10 {
		t.Fatalf("added: %+v %v", add, err)
	}
	del, err := DiffFile(context.Background(), exec.OSRunner{}, oldP, filepath.Join(dir, "gone.txt"), "o.txt")
	if err != nil || !del.Deleted || del.ChangedLines != 10 {
		t.Fatalf("deleted: %+v %v", del, err)
	}

	same, err := DiffFile(context.Background(), exec.OSRunner{}, oldP, oldP, "s.txt")
	if err != nil || same.ChangedLines != 0 || same.Diff != "" || len(same.Hunks) != 0 {
		t.Fatalf("same: %+v %v", same, err)
	}
}

func TestDiffFileBinaryAndSubstantial(t *testing.T) {
	dir := t.TempDir()
	oldB := writeTmp(t, dir, "o.bin", "a\x00b\x00c")
	newB := writeTmp(t, dir, "n.bin", "a\x00b\x00d\x00")
	ch, err := DiffFile(context.Background(), exec.OSRunner{}, oldB, newB, "x.bin")
	if err != nil || !ch.Binary || ch.Diff != "" {
		t.Fatalf("binary: %+v %v", ch, err)
	}

	var o, n strings.Builder
	for i := 0; i < 1000; i++ {
		o.WriteString("old line number " + strings.Repeat("o", 20) + "\n")
		n.WriteString("new line number " + strings.Repeat("n", 20) + "\n")
	}
	oldP := writeTmp(t, dir, "o.txt", o.String())
	newP := writeTmp(t, dir, "n.txt", n.String())
	big, err := DiffFile(context.Background(), exec.OSRunner{}, oldP, newP, "lock.json")
	if err != nil || !big.Substantial || len(big.Diff) > 24*1024+64 {
		t.Fatalf("substantial: sub=%v len=%d err=%v", big.Substantial, len(big.Diff), err)
	}
	if !strings.Contains(big.Diff, "(diff truncated)") {
		t.Fatalf("missing truncation marker")
	}
}
