package homeapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestIssuesCreatePublishesSnapshot(t *testing.T) {
	isolateHomeEnv(t)
	t.Cleanup(export.CancelPendingForTest)

	repo := t.TempDir()
	st, err := issuestore.Open(context.Background(), repo)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	script := `return fabrik.issues.create({repo:'` + filepath.ToSlash(repo) + `', title:'Published issue'})`
	res := Exec(context.Background(), Default(), script, ExecOptions{})
	if !res.OK {
		t.Fatalf("issues.create failed: %s", res.Error)
	}

	snapshot := filepath.Join(repo, ".fabrik", "export", "issues.jsonl")
	deadline := time.Now().Add(3 * time.Second)
	for {
		if raw, readErr := os.ReadFile(snapshot); readErr == nil && len(raw) > 0 {
			if !strings.Contains(string(raw), "Published issue") {
				t.Fatalf("snapshot missing issue: %s", raw)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("snapshot %s was not published", snapshot)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
