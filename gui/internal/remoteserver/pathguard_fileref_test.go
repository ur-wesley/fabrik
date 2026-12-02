package remoteserver

import (
	"encoding/json"
	"testing"
)

// A file reference may carry ":line" or ":line:col"; the guard checks the path part only.
func TestPathGuardFileRefLineSuffix(t *testing.T) {
	g, err := NewPathGuard([]string{t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	table := PathArgs{"FilesService.ReadRepoFile": {{Index: 1, Relative: true, FileRef: true}}}
	ok := func(ref string) []json.RawMessage {
		raw, _ := json.Marshal(ref)
		return []json.RawMessage{json.RawMessage(`"/repo"`), raw}
	}

	for _, ref := range []string{"src/main.go", "src/main.go:3", "src/main.go:3:4"} {
		if err := g.CheckArgs("FilesService.ReadRepoFile", ok(ref), table); err != nil {
			t.Errorf("CheckArgs(%q) = %v, want nil", ref, err)
		}
	}
	for _, ref := range []string{"../secret.go:3", "/etc/passwd:3", "a/../../b:1"} {
		if err := g.CheckArgs("FilesService.ReadRepoFile", ok(ref), table); err == nil {
			t.Errorf("CheckArgs(%q) accepted, want error", ref)
		}
	}
}
