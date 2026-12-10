package canvasstore

import (
	"testing"
)

func TestQueryUsageAndErrorAnalyticsEmpty(t *testing.T) {
	ctx := t.Context()
	out, err := QueryUsageAndErrorAnalytics(ctx, UsageAnalyticsFilter{Days: 7})
	if err != nil {
		t.Fatal(err)
	}
	if out.Daily == nil || out.ByAgent == nil || out.BySquad == nil {
		t.Fatal("expected non-nil slices")
	}
	if out.Errors.MixByCode == nil || out.Errors.MixByClass == nil {
		t.Fatal("expected non-nil error mixes")
	}
}

func TestTriageSnoozeRoundTrip(t *testing.T) {
	ctx := t.Context()
	if err := SetTriageSnooze(ctx, "test-item", "2099-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	snoozed, err := IsTriageSnoozed(ctx, "test-item", "2026-01-01T00:00:00Z")
	if err != nil || !snoozed {
		t.Fatalf("expected snoozed, got %v err=%v", snoozed, err)
	}
	if err2 := ClearTriageSnooze(ctx, "test-item"); err2 != nil {
		t.Fatal(err2)
	}
	snoozed, err = IsTriageSnoozed(ctx, "test-item", "2026-01-01T00:00:00Z")
	if err != nil || snoozed {
		t.Fatalf("expected unsnoozed, got %v err=%v", snoozed, err)
	}
}
