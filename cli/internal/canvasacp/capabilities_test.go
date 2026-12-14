package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCapabilitiesMatrix(t *testing.T) {
	oc := CapabilitiesForProvider(ProviderOpenCode)
	assert.True(t, oc.InteractiveAsk)
	assert.True(t, oc.InteractiveQuestions)
	assert.True(t, oc.Compact)
	assert.True(t, oc.NonCodeToolBoundary)
	assert.True(t, oc.ResumeSession)
	assert.True(t, oc.QueuedMessages)
	assert.True(t, oc.InterruptTurn)
	assert.True(t, oc.StrongTerminalStatus)

	cl := CapabilitiesForProvider(ProviderClaude)
	assert.True(t, cl.InteractiveAsk)
	assert.True(t, cl.InteractiveQuestions)
	assert.True(t, cl.NonCodeToolBoundary)
	assert.True(t, cl.ResumeSession)
	assert.True(t, cl.QueuedMessages)
	assert.True(t, cl.InterruptTurn)
	assert.True(t, cl.StrongTerminalStatus)
	assert.True(t, cl.Compact, "claude supports native compact")

	for _, p := range []Provider{ProviderCursor, ProviderAntigravity} {
		c := CapabilitiesForProvider(p)
		assert.False(t, c.InteractiveAsk, "%s must not claim interactive ask", p)
		assert.False(t, c.InteractiveQuestions, "%s must not claim interactive questions", p)
		assert.True(t, c.NonCodeToolBoundary, "%s keeps the non-code boundary via ask/plan mode", p)
		assert.True(t, c.ResumeSession, "%s supports resume", p)
		assert.True(t, c.QueuedMessages, "%s supports queued messages", p)
		assert.True(t, c.InterruptTurn, "%s supports interrupt", p)
	}
	assert.True(t, CapabilitiesForProvider(ProviderCursor).Compact, "cursor supports native compact")
	assert.False(t, CapabilitiesForProvider(ProviderAntigravity).Compact, "antigravity has no compact")
	assert.False(t, CapabilitiesForProvider(ProviderACP).Compact, "generic ACP has no compact")

	assert.Equal(t, ProviderCapabilities{}, CapabilitiesForProvider("nope"),
		"unknown providers fail closed with zero capabilities")
}

func TestCapabilitiesForACPOverride(t *testing.T) {
	full := CapabilitiesForACP(true, true)
	assert.True(t, full.QueuedMessages)
	assert.True(t, full.ActiveSteering)
	assert.True(t, full.InteractiveAsk)
	assert.True(t, full.InteractiveQuestions)
	assert.True(t, full.InterruptTurn)
	assert.True(t, full.ResumeSession)

	none := CapabilitiesForACP(false, false)
	assert.False(t, none.QueuedMessages)
	assert.False(t, none.InteractiveAsk)
	assert.True(t, none.InterruptTurn, "interrupt stays available without handshake flags")
	assert.True(t, none.ResumeSession)

	base := CapabilitiesForProvider(ProviderACP)
	assert.Equal(t, CapabilitiesForACP(false, false), base)
	require.NotNil(t, base)
}
