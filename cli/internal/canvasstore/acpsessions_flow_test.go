package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestACPSessionFlowDefaultsToEmptyObject(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	flow, err := GetACPSessionFlow(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "{}", flow)
}

func TestACPSessionFlowSetGetRoundTrip(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	stored, err := SetACPSessionFlow(ctx, sess.ID, `{"mode":"guided","gates":{"plan":"ask"}}`)
	require.NoError(t, err)
	assert.Equal(t, `{"mode":"guided","gates":{"plan":"ask"}}`, stored)

	flow, err := GetACPSessionFlow(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, stored, flow)
}

func TestACPSessionFlowRejectsInvalidJSON(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSession(ctx, b.ID, "opencode", "m", `{}`)
	require.NoError(t, err)

	_, err = SetACPSessionFlow(ctx, sess.ID, `{not json`)
	require.Error(t, err)

	flow, err := GetACPSessionFlow(ctx, sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "{}", flow)
}

func TestACPSessionFlowUnknownSession(t *testing.T) {
	ctx, _ := setupBoard(t)

	_, err := GetACPSessionFlow(ctx, "missing-session")
	require.EqualError(t, err, "fabrik: acp session missing-session not found")

	_, err = SetACPSessionFlow(ctx, "missing-session", `{}`)
	require.EqualError(t, err, "fabrik: acp session missing-session not found")
}
