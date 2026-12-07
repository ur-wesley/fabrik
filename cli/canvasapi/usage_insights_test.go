package canvasapi

import "testing"

func TestNormalizeUsageInsightsRange(t *testing.T) {
	tests := []struct {
		name  string
		hours int
		want  int
	}{
		{name: "zero selects seven day default", hours: 0, want: 168},
		{name: "negative selects seven day default", hours: -5, want: 168},
		{name: "24h stays", hours: 24, want: 24},
		{name: "7d stays", hours: 168, want: 168},
		{name: "30d stays", hours: 720, want: 720},
		{name: "90d stays", hours: 2160, want: 2160},
		{name: "above 90d clamps to 90d", hours: 5000, want: 2160},
		{name: "between 24h and 7d snaps to nearest", hours: 40, want: 24},
		{name: "between 7d and 30d snaps to nearest", hours: 300, want: 168},
		{name: "tie goes to the longer window", hours: 96, want: 168},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeUsageInsightsRange(tt.hours); got != tt.want {
				t.Fatalf("normalizeUsageInsightsRange(%d) = %d, want %d", tt.hours, got, tt.want)
			}
		})
	}
}
