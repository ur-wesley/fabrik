package memory

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
)

func TestMemContextLegacyShape(t *testing.T) {
	var ctx MemContext
	legacy := `{"recent":[],"decisions":[{"id":"o-1","title":"t","body":"b","kind":"decision"}],` +
		`"patterns":[],"total_count":1}`
	if err := json.Unmarshal([]byte(legacy), &ctx); err != nil {
		t.Fatalf("legacy unmarshal: %v", err)
	}
	if len(ctx.Observations) != 1 {
		t.Errorf("expected observations backfilled, got %d", len(ctx.Observations))
	}
}

func TestIsProjectNotFoundErr(t *testing.T) {
	svcErr := clirunner.NewError(
		"mem list", "fabrik", []string{"mem", "list"}, "fabrik: project not found in memory\nknown: fabrik",
	)
	if !isProjectNotFoundErr(svcErr) {
		t.Fatalf("expected ServiceError project-not-found to match")
	}
	otherErr := errors.New("fabrik: connection failed")
	if isProjectNotFoundErr(otherErr) {
		t.Fatalf("unexpected match for unrelated error")
	}
}
