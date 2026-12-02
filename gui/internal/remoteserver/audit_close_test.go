package remoteserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditCloseIdempotentAndLogAfterCloseIsSafe(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.Log("before", nil)
	if err := a.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	a.Log("after", map[string]any{"k": 1})

	raw, err := os.ReadFile(filepath.Join(dir, auditFileName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, `"event":"before"`) || strings.Contains(got, `"event":"after"`) {
		t.Fatalf("audit log after close = %q", got)
	}
}
