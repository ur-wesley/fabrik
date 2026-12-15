package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

func requireUsage(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var usage *clierr.UsageError
	require.True(t, errors.As(err, &usage), "expected UsageError, got %T: %v", err, err)
}

func issueIDFromJSON(t *testing.T, out string) string {
	t.Helper()
	var iss map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &iss))
	id, ok := iss["id"].(string)
	require.True(t, ok, "issue id must be a string, got %T", iss["id"])
	return id
}

func TestIssueValidationErrorsAreUsageAndAtomic(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	_, err := run(t, "issue", "create", "Bad kind", "--kind", "bogus")
	requireUsage(t, err)
	assert.NotContains(t, err.Error(), "fabrik: store: fabrik:")

	_, err = run(t, "issue", "create", "Bad priority", "--priority", "9")
	requireUsage(t, err)

	_, err = run(t, "issue", "create", "Bad label", "--label", "BAD LABEL")
	requireUsage(t, err)

	out, err := run(t, "issue", "create", "Original", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "edit", id, "--title", "Changed", "--status", "bogus")
	requireUsage(t, err)
	_, err = run(t, "issue", "edit", id, "--kind", "bogus")
	requireUsage(t, err)
	_, err = run(t, "issue", "edit", id, "--priority", "9")
	requireUsage(t, err)
	_, err = run(t, "issue", "edit", id, "--label", "BAD LABEL")
	requireUsage(t, err)

	shown, err := run(t, "issue", "show", id, "--json")
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(shown), &got))
	assert.Equal(t, "Original", got["title"])
	assert.Equal(t, "open", got["status"])
}

func TestIssueEditMissingParentNamesParent(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Child", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "edit", id, "--parent", "f-12345678")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parent f-12345678 not found")
	assert.NotContains(t, err.Error(), id)
	assert.NotContains(t, err.Error(), "fabrik: store: fabrik:")
}

func TestIssueShowTextRendersLifecycleAndRelates(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Lifecycle", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "edit", id, "--assignee", "alice")
	require.NoError(t, err)
	_, err = run(t, "issue", "claim", id, "--by", "alice")
	require.NoError(t, err)
	out, err = run(t, "issue", "comment", id, "hello comment", "--delivery", "steer_active", "--json")
	require.NoError(t, err)
	var comment map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &comment))
	assert.Equal(t, "steer_active", comment["delivery_mode"])
	_, err = run(t, "issue", "close", id, "--reason", "done", "--by", "alice")
	require.NoError(t, err)

	shown, err := run(t, "issue", "show", id)
	require.NoError(t, err)
	assert.Contains(t, shown, "Assignee: alice")
	assert.Contains(t, shown, "StartedAt: ")
	assert.Contains(t, shown, "ClosedAt: ")
	assert.Contains(t, shown, "Comments:")
	assert.Contains(t, shown, "hello comment")

	// Relates edges are rendered separately from blocks.
	out, err = run(t, "issue", "create", "Blocked", "--json")
	require.NoError(t, err)
	blockedID := issueIDFromJSON(t, out)
	out, err = run(t, "issue", "create", "Blocker", "--json")
	require.NoError(t, err)
	blockerID := issueIDFromJSON(t, out)
	out, err = run(t, "issue", "create", "Related", "--json")
	require.NoError(t, err)
	relatedID := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "dep", blockedID, blockerID)
	require.NoError(t, err)
	depOut, err := run(t, "issue", "dep", blockedID, relatedID, "--kind", "relates")
	require.NoError(t, err)
	assert.Contains(t, depOut, "relates to")
	assert.NotContains(t, depOut, " blocks ")

	text, err := run(t, "issue", "show", blockedID)
	require.NoError(t, err)
	idxBlockedBy := strings.Index(text, "Blocked by:")
	idxBlocks := strings.Index(text, "Blocks:")
	idxRelates := strings.Index(text, "Relates:")
	require.True(t, idxBlockedBy >= 0 && idxBlocks > idxBlockedBy && idxRelates > idxBlocks)
	assert.Contains(t, text[idxBlockedBy:idxBlocks], blockerID)
	assert.NotContains(t, text[idxBlockedBy:idxBlocks], relatedID)
	assert.Contains(t, text[idxRelates:], relatedID)
}

func TestIssueDepRmAndRelatesOutcome(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Blocked", "--json")
	require.NoError(t, err)
	blockedID := issueIDFromJSON(t, out)
	out, err = run(t, "issue", "create", "Blocker", "--json")
	require.NoError(t, err)
	blockerID := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "dep", blockedID, blockerID)
	require.NoError(t, err)
	out, err = run(t, "issue", "dep", "rm", blockedID, blockerID, "--json")
	require.NoError(t, err)
	var after map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &after))
	assert.Equal(t, "open", after["status"])

	shown, err := run(t, "issue", "show", blockedID, "--json")
	require.NoError(t, err)
	var detail map[string]any
	require.NoError(t, json.Unmarshal([]byte(shown), &detail))
	assert.Empty(t, detail["blockers"], "removed blocker must not be listed")
}

func TestIssueCreateAssigneeFlagsAndEditAssigneeType(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Assigned", "--assignee", "bot", "--assignee-type", "agent", "--json")
	require.NoError(t, err)
	var iss map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &iss))
	assert.Equal(t, "bot", iss["assignee"])
	assert.Equal(t, "agent", iss["assignee_type"])
	id, ok := iss["id"].(string)
	require.True(t, ok, "id should be a string")
	require.NotEmpty(t, id)

	out, err = run(t, "issue", "edit", id, "--assignee-type", "squad", "--json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(out), &iss))
	assert.Equal(t, "squad", iss["assignee_type"])

	out, err = run(t, "issue", "edit", id, "--clear-assignee", "--json")
	require.NoError(t, err)
	var cleared map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &cleared))
	assert.Nil(t, cleared["assignee"])
	assert.Empty(t, cleared["assignee_type"])

	out, err = run(t, "issue", "create", "Already active", "--status", "active", "--json")
	require.NoError(t, err)
	var active map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &active))
	assert.Equal(t, "active", active["status"])
	started, ok := active["started_at"].(string)
	require.True(t, ok, "started_at should be a string")
	assert.NotEmpty(t, started)
}

func TestIssueActiveCloseAndMoveRequireActorOrForce(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Owned", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)
	_, err = run(t, "issue", "claim", id, "--by", "tester")
	require.NoError(t, err)

	_, err = run(t, "issue", "close", id, "--reason", "ok")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "assigned to tester")

	_, err = run(t, "issue", "move", id, "in_review")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "assigned to tester")

	_, err = run(t, "issue", "move", id, "in_review", "--by", "tester")
	require.NoError(t, err)

	_, err = run(t, "issue", "close", id, "--reason", "ok")
	require.NoError(t, err)
	time.Sleep(10 * time.Millisecond)
}

func TestIssueCommentDeliveryValidation(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Comment target", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "comment", id, "bad delivery", "--delivery", "sideways")
	requireUsage(t, err)
}

func TestIssueListAndReadyRejectArgs(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	_, err := run(t, "issue", "list", "extra")
	requireUsage(t, err)
	_, err = run(t, "issue", "ready", "extra")
	requireUsage(t, err)
}

func TestIssueNoteTooLongIsUsageError(t *testing.T) {
	dir := t.TempDir()
	initIssueStore(t, dir)
	t.Chdir(dir)

	out, err := run(t, "issue", "create", "Notes", "--json")
	require.NoError(t, err)
	id := issueIDFromJSON(t, out)

	_, err = run(t, "issue", "note", id, strings.Repeat("n", 8001))
	requireUsage(t, err)
	assert.Contains(t, err.Error(), "note is too long")
}
