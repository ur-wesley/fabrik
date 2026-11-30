package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssueNoStore(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	_, err := run(t, "issue", "list")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no store")
}

func TestIssueListEmptyJSON(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)
	out, err := run(t, "issue", "list", "--json")
	require.NoError(t, err)
	var list []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &list))
	assert.Empty(t, list)
}

func TestIssueCreateShow(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)
	out, err := run(t, "issue", "create", "Document claim", "--acceptance", "Docs name exit codes", "--json")
	require.NoError(t, err)
	var iss map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &iss))
	id, _ := iss["id"].(string)
	require.Regexp(t, `^f-[0-9a-f]{8}$`, id)

	out, err = run(t, "issue", "show", id, "--json")
	require.NoError(t, err)
	var shown map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &shown))
	assert.Equal(t, "Document claim", shown["title"])
}

func TestIssueReadyClaimClose(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Blocker", "--json")
	require.NoError(t, err)
	var blocker map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &blocker))
	blockerID := blocker["id"].(string)

	out, err = run(t, "issue", "create", "Work", "--json")
	require.NoError(t, err)
	var work map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &work))
	workID := work["id"].(string)

	_, err = run(t, "issue", "dep", workID, blockerID)
	require.NoError(t, err)

	out, err = run(t, "issue", "ready", "--json")
	require.NoError(t, err)
	var ready []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &ready))
	assert.Len(t, ready, 1)
	assert.Equal(t, blockerID, ready[0]["id"])

	_, err = run(t, "issue", "claim", blockerID, "--by", "tester")
	require.NoError(t, err)

	_, err = run(t, "issue", "close", blockerID, "--reason", "ok")
	require.NoError(t, err)

	out, err = run(t, "issue", "show", workID, "--json")
	require.NoError(t, err)
	var shown map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &shown))
	assert.Equal(t, "open", shown["status"])
	time.Sleep(400 * time.Millisecond)
}

func TestIssueCreateTemplateMoveEditAndListFilters(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Login crash on blank token", "--template", "bug", "--label", "auth,Urgent", "--reporter", "alice", "--json")
	require.NoError(t, err)
	var bug map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &bug))
	bugID := bug["id"].(string)
	assert.Equal(t, "bug", bug["kind"])
	assert.Equal(t, "backlog", bug["status"])
	assert.Equal(t, []any{"auth", "urgent"}, bug["labels"])

	out, err = run(t, "issue", "create", "Validate token before decode", "--parent", bugID, "--json")
	require.NoError(t, err)
	var task map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &task))
	taskID := task["id"].(string)

	// Backlog bug does not appear in ready; child task does.
	out, err = run(t, "issue", "ready", "--json")
	require.NoError(t, err)
	var ready []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &ready))
	require.Len(t, ready, 1)
	assert.Equal(t, taskID, ready[0]["id"])

	// Claim and transition to in_review -> needs_testing -> done.
	_, err = run(t, "issue", "claim", taskID, "--by", "builder")
	require.NoError(t, err)
	out, err = run(t, "issue", "move", taskID, "in_review", "--by", "builder", "--note", "PR ready", "--json")
	require.NoError(t, err)
	var moved map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &moved))
	assert.Equal(t, "in_review", moved["status"])

	out, err = run(t, "issue", "move", taskID, "needs_testing", "--json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(out), &moved))
	assert.Equal(t, "needs_testing", moved["status"])

	// Edit labels and priority.
	out, err = run(t, "issue", "edit", bugID, "--add-label", "p0-hotfix", "--priority", "1", "--json")
	require.NoError(t, err)
	var edited map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &edited))
	assert.Equal(t, float64(1), edited["priority"])
	assert.Equal(t, []any{"auth", "urgent", "p0-hotfix"}, edited["labels"])

	// List tier filters.
	out, err = run(t, "issue", "list", "--tier", "human", "--json")
	require.NoError(t, err)
	var humanList []map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &humanList))
	require.Len(t, humanList, 1)
	assert.Equal(t, bugID, humanList[0]["id"])
}
