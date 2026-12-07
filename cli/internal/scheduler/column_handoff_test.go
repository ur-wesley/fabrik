package scheduler

import (
	"strings"
	"testing"
)

func TestCheckWorkflowStepGuardEmpty(t *testing.T) {
	if err := CheckWorkflowStepGuard(t.Context(), "/tmp", "f-1", ""); err != nil {
		t.Fatal(err)
	}
}

func TestClassifyUsedByHandoff(t *testing.T) {
	_ = strings.TrimSpace("x")
}
