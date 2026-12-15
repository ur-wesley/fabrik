package guiapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssueEditPassesByForceAndParentError(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	repo := newRepo(t)
	ctx := context.Background()

	created, err := IssueCreate(ctx, repo, IssueCreateInput{Title: "Edit me", Kind: "task", Priority: 2})
	require.NoError(t, err)
	var iss struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(created, &iss))

	_, err = IssueClaim(ctx, repo, iss.ID, "alice")
	require.NoError(t, err)

	done := "done"
	title := "Changed"
	_, err = IssueEdit(ctx, repo, iss.ID, IssueUpdateInput{Title: &title, Status: &done, By: "bob"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "assigned to alice")

	// Failed edit must leave the title untouched.
	shown, err := IssueShow(ctx, repo, iss.ID)
	require.NoError(t, err)
	var detail map[string]any
	require.NoError(t, json.Unmarshal(shown, &detail))
	assert.Equal(t, "Edit me", detail["title"])

	edited, err := IssueEdit(ctx, repo, iss.ID, IssueUpdateInput{Title: &title, Status: &done, By: "bob", Force: true})
	require.NoError(t, err)
	var editedIssue map[string]any
	require.NoError(t, json.Unmarshal(edited, &editedIssue))
	assert.Equal(t, "done", editedIssue["status"])
	assert.Equal(t, "Changed", editedIssue["title"])

	missing := "f-12345678"
	_, err = IssueEdit(ctx, repo, iss.ID, IssueUpdateInput{ParentID: &missing})
	require.Error(t, err)
	assert.Equal(t, "fabrik: parent f-12345678 not found", err.Error())
}

func TestIssueCreateAssigneeFields(t *testing.T) {
	t.Setenv("FABRIK_BIN", "")
	repo := newRepo(t)
	ctx := context.Background()

	created, err := IssueCreate(ctx, repo, IssueCreateInput{
		Title: "Assigned", Kind: "task", Priority: 2, Assignee: "bot", AssigneeType: "agent",
	})
	require.NoError(t, err)
	var iss map[string]any
	require.NoError(t, json.Unmarshal(created, &iss))
	assert.Equal(t, "bot", iss["assignee"])
	assert.Equal(t, "agent", iss["assignee_type"])
}
