package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuotaGuardMinClampsToValidRange(t *testing.T) {
	tests := []struct {
		name  string
		value int
		want  int
	}{
		{name: "unset is off", value: 0, want: 0},
		{name: "negative is off", value: -5, want: 0},
		{name: "lower bound kept", value: 1, want: 1},
		{name: "upper bound kept", value: 50, want: 50},
		{name: "above upper bound clamped", value: 99, want: QuotaGuardMinPercentMax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ACPProviderConfig{QuotaGuardMinPercent: tt.value}.QuotaGuardMin())
		})
	}
}

func TestQuotaGuardAndAlertFieldsRoundTripThroughSaveAndGet(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	cfg := DefaultCanvasConfig()
	pc := cfg.ACP.Providers[ACPProviderClaude]
	pc.QuotaGuardMinPercent = 15
	cfg.ACP.Providers[ACPProviderClaude] = pc
	cfg.ACP.QuotaAlertsDisabled = true

	_, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	got, err := GetCanvasConfig(ctx)
	require.NoError(t, err)
	assert.Equal(t, 15, got.ACP.Providers[ACPProviderClaude].QuotaGuardMinPercent)
	assert.True(t, got.ACP.QuotaAlertsDisabled)
	assert.Equal(t, 0, got.ACP.Providers[ACPProviderCursor].QuotaGuardMinPercent, "unset providers stay off")
}

func TestSaveCanvasConfigNormalizesQuotaGuardAndAlertDefaults(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	cfg := DefaultCanvasConfig()
	pc := cfg.ACP.Providers[ACPProviderOpenCode]
	pc.QuotaGuardMinPercent = 80
	cfg.ACP.Providers[ACPProviderOpenCode] = pc

	saved, err := SaveCanvasConfig(ctx, SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	assert.Equal(t, QuotaGuardMinPercentMax, saved.ACP.Providers[ACPProviderOpenCode].QuotaGuardMinPercent)
	assert.False(t, saved.ACP.QuotaAlertsDisabled, "alerts stay on by default")
}
