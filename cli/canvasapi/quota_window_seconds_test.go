package canvasapi

import (
	"testing"
)

func TestInferQuotaWindowSeconds(t *testing.T) {
	tests := []struct {
		name  string
		label string
		want  int64
	}{
		{name: "five hour window", label: "5h", want: 5 * 3600},
		{name: "antigravity five hour window", label: "Gemini 5h", want: 5 * 3600},
		{name: "weekly window", label: "Weekly", want: 7 * 86400},
		{name: "weekly sonnet window", label: "Weekly Sonnet", want: 7 * 86400},
		{name: "antigravity week abbreviation", label: "Claude/GPT Wk", want: 7 * 86400},
		{name: "seven day suffix", label: "Team 7d", want: 7 * 86400},
		{name: "monthly window", label: "Monthly", want: 30 * 86400},
		{name: "daily window", label: "Daily", want: 86400},
		{name: "label match is case insensitive", label: "WEEKLY", want: 7 * 86400},
		{name: "request counter has no duration", label: "Premium requests", want: 0},
		{name: "credit balance has no duration", label: "Credit balance", want: 0},
		{name: "empty label", label: "", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inferQuotaWindowSeconds(tt.label); got != tt.want {
				t.Fatalf("inferQuotaWindowSeconds(%q) = %d, want %d", tt.label, got, tt.want)
			}
		})
	}
}

func TestApplyInferredQuotaWindowSecondsKeepsProbeValue(t *testing.T) {
	windows := []QuotaWindow{
		{Label: "5h"},
		{Label: "Weekly", WindowSeconds: 123},
		{Label: "Chat"},
	}
	applyInferredQuotaWindowSeconds(windows)

	if windows[0].WindowSeconds != 5*3600 {
		t.Fatalf("5h window = %d, want %d", windows[0].WindowSeconds, 5*3600)
	}
	if windows[1].WindowSeconds != 123 {
		t.Fatalf("probe-provided value overwritten: got %d, want 123", windows[1].WindowSeconds)
	}
	if windows[2].WindowSeconds != 0 {
		t.Fatalf("non-time window = %d, want 0", windows[2].WindowSeconds)
	}
}

func TestParseOpenAIUsageJSONWindowSeconds(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantSeconds []int64
	}{
		{
			name: "limit_window_seconds present on both windows",
			body: `{"rate_limit":{
				"primary_window":{"used_percent":20,"limit_window_seconds":18000},
				"secondary_window":{"used_percent":50,"limit_window_seconds":604800}}}`,
			wantSeconds: []int64{18000, 604800},
		},
		{
			name: "limit_window_seconds absent keeps zero so label inference applies later",
			body: `{"rate_limit":{
				"primary_window":{"used_percent":20},
				"secondary_window":{"used_percent":50}}}`,
			wantSeconds: []int64{0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			windows, note := parseOpenAIUsageJSON([]byte(tt.body))
			if note != "" {
				t.Fatalf("unexpected note: %q", note)
			}
			if len(windows) != len(tt.wantSeconds) {
				t.Fatalf("got %d windows, want %d", len(windows), len(tt.wantSeconds))
			}
			for i, want := range tt.wantSeconds {
				if windows[i].WindowSeconds != want {
					t.Fatalf("window %q WindowSeconds = %d, want %d", windows[i].Label, windows[i].WindowSeconds, want)
				}
			}
		})
	}
}
