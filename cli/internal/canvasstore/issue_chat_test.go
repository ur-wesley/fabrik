package canvasstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestIssueSessionIDReusesOldestActiveLink: the oldest non-archived issue chat
// wins, archived threads never come back, and build/verify children never shadow
// the conversation they were spawned from.
func TestIssueSessionIDReusesOldestActiveLink(t *testing.T) {
	ctx, b := setupBoard(t)
	link := func(kind string) ACPSession {
		t.Helper()
		sess, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "m", "[]", CreateACPSessionOptions{
			ToolsConfigJSON: `{"linked_issues":["f-shared"],"mcp":{"fabrik":false}}`,
			ThreadKind:      kind,
		})
		require.NoError(t, err)
		return sess
	}
	first := link("issue")
	second := link("issue")
	build := link("build")

	id, err := IssueSessionID(ctx, []string{b.ProjectID}, "f-shared")
	require.NoError(t, err)
	assert.Equal(t, first.ID, id)

	_, err = SetACPSessionArchived(ctx, first.ID, true)
	require.NoError(t, err)
	id, err = IssueSessionID(ctx, []string{b.ProjectID}, "f-shared")
	require.NoError(t, err)
	assert.Equal(t, second.ID, id, "an archived thread is not reopened")

	id, err = IssueSessionID(ctx, []string{b.ProjectID}, "f-unknown")
	require.NoError(t, err)
	assert.Empty(t, id)
	assert.NotEqual(t, build.ID, second.ID)
}

// TestLinkChatIssueAppendsOnceKeepingOtherKeys: MCP issue_create links stay in
// one deduplicated list and never drop the session's skill or MCP overrides.
func TestLinkChatIssueAppendsOnceKeepingOtherKeys(t *testing.T) {
	ctx, b := setupBoard(t)
	sess, err := CreateACPSessionWithOptions(ctx, b.ID, "opencode", "m", "[]", CreateACPSessionOptions{
		ToolsConfigJSON: `{"mcp":{"fabrik":false},"skills":{"tdd":true}}`,
	})
	require.NoError(t, err)
	require.NoError(t, LinkChatIssue(ctx, sess.ID, "f-one"))
	require.NoError(t, LinkChatIssue(ctx, sess.ID, "f-one"))
	require.NoError(t, LinkChatIssue(ctx, sess.ID, "f-two"))

	stored, err := GetACPSession(ctx, sess.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"mcp":{"fabrik":false},"skills":{"tdd":true},"linked_issues":["f-one","f-two"]}`,
		stored.ToolsConfigJSON)
}
