package canvasapi

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClassifyTurnError is the table-driven classifier contract for S3: every
// row below must map to its TurnErrClass so provider failover (T4) can rely
// on the names.
func TestClassifyTurnError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want TurnErrClass
	}{
		{name: "429", err: errors.New("429 Too Many Requests"), want: TurnErrRateLimited},
		{name: "rate limit", err: errors.New("rate_limit_error: slow down"), want: TurnErrRateLimited},
		{name: "overloaded", err: errors.New("overloaded_error: try again"), want: TurnErrRateLimited},
		{name: "usage limit", err: errors.New("usage limit reached for today"), want: TurnErrQuota},
		{name: "insufficient quota", err: errors.New("insufficient_quota"), want: TurnErrQuota},
		{name: "credit balance", err: errors.New("credit balance is too low"), want: TurnErrQuota},
		{name: "invalid api key", err: errors.New("invalid api key"), want: TurnErrAuth},
		{name: "not logged in", err: errors.New("not logged in, please authenticate"), want: TurnErrAuth},
		{name: "login hint", err: errors.New("please run /login to continue"), want: TurnErrAuth},
		{name: "401", err: errors.New("request failed with status 401"), want: TurnErrAuth},
		{name: "missing binary", err: errors.New("executable file not found in $PATH"), want: TurnErrProviderDown},
		{name: "bare exit status", err: errors.New("exit status 1"), want: TurnErrProviderDown},
		{name: "wrapped exit status", err: errors.New("fabrik: provider CLI failed: exit status 1"), want: TurnErrProviderDown},
		{name: "connection refused", err: errors.New("connection refused"), want: TurnErrProviderDown},
		{name: "econnreset", err: errors.New("read: ECONNRESET"), want: TurnErrProviderDown},
		{name: "stale session", err: errors.New("session not found"), want: TurnErrStale},
		{name: "stale conversation", err: errors.New("Conversation not found for resume"), want: TurnErrStale},
		{name: "stale overlap auth code", err: errors.New("invalid session (401)"), want: TurnErrStale},
		{name: "in flight", err: ErrTurnInFlight, want: TurnErrInFlight},
		{name: "wrapped in flight", err: &TurnError{TurnID: "t1", Err: ErrTurnInFlight}, want: TurnErrInFlight},
		{name: "unknown", err: errors.New("disk full"), want: TurnErrUnknown},
		{name: "nil", err: nil, want: TurnErrUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, classifyTurnError(tc.err))
		})
	}
}

// TestClassifyTurnErrorExitStatusNeedsBareStatus guards the ruling that only a
// bare "exit status 1" (optionally wrapped before a colon) is provider-down:
// a message that merely mentions it among other output is not.
func TestClassifyTurnErrorExitStatusNeedsBareStatus(t *testing.T) {
	assert.Equal(t, TurnErrUnknown, classifyTurnError(errors.New("exit status 1: something broke")))
	assert.Equal(t, TurnErrUnknown, classifyTurnError(errors.New("command failed with exit status 10")))
}

// TestTurnErrClassFailoverable pins which classes T4 may fail over.
func TestTurnErrClassFailoverable(t *testing.T) {
	assert.True(t, TurnErrRateLimited.Failoverable())
	assert.True(t, TurnErrQuota.Failoverable())
	assert.True(t, TurnErrAuth.Failoverable())
	assert.True(t, TurnErrProviderDown.Failoverable())
	assert.False(t, TurnErrStale.Failoverable())
	assert.False(t, TurnErrInFlight.Failoverable())
	assert.False(t, TurnErrUnknown.Failoverable())
}

// TestTurnErrorCodePrefix pins the rendering ruling: the "[code] " prefix
// appears only for a known non-unknown code; unknown stays bare so existing
// user-visible messages and string assertions are unchanged.
func TestTurnErrorCodePrefix(t *testing.T) {
	known := &TurnError{TurnID: "t1", Err: errors.New("boom"), Code: string(TurnErrRateLimited)}
	assert.Equal(t, "[rate_limited] boom", known.Error())

	bare := &TurnError{TurnID: "t1", Err: errors.New("boom")}
	assert.Equal(t, "boom", bare.Error())

	explicitUnknown := &TurnError{TurnID: "t1", Err: errors.New("boom"), Code: string(TurnErrUnknown)}
	assert.Equal(t, "boom", explicitUnknown.Error())
	require.ErrorAs(t, known, new(*TurnError))
}
