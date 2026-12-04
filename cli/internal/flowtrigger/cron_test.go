package flowtrigger

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseCronAndNext(t *testing.T) {
	spec, err := ParseCron("15 2 * * 1-5")
	require.NoError(t, err)

	// 2026-12-01 is Tuesday (weekday 2)
	after := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	nxt := spec.Next(after)
	require.Equal(t, time.Date(2026, 12, 1, 2, 15, 0, 0, time.UTC), nxt)

	everySpec, err := ParseCron("@every 30s")
	require.NoError(t, err)
	require.Equal(t, 30*time.Second, everySpec.Every)

	_, err = ParseCron("bad cron")
	require.Error(t, err)

	preview, err := PreviewCron("*/15 * * * *", "UTC", 3)
	require.NoError(t, err)
	require.Len(t, preview, 3)
}
