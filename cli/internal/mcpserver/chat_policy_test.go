package mcpserver

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
)

func opsOf(body string, targets []string, auto bool) []string {
	ops := issueWriteOps(body, targets, auto)
	out := make([]string, 0, len(ops))
	for name := range ops {
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func TestIssueWritePolicyRequiresSpecificRequest(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		targets []string
		want    []string
	}{
		{"plain question", "What is a mutex?", nil, nil},
		{"mention summary", "Summarize @issue:f-12345678", nil, nil},
		{"status question", "What is the status of f-12345678?", nil, nil},
		{"negative close", "Don't close f-12345678", nil, nil},
		{"negative claim", "Do not claim the ticket", nil, nil},
		{"code request with bug noun", "Fix the login bug", nil, nil},
		{"ordinary imperative", "Implement the login fix", nil, nil},
		{"issue as English noun", "The issue is in auth.go", nil, nil},
		{"board explanation", "Explain how the board renderer works. Don't change anything.", nil, nil},
		{"canvas show", "/canvas show", nil, nil},
		{"take a look", "Take a look at f-12345678", nil, nil},
		{"track down a bug", "Track down the login bug", nil, nil},
		{"summarize tickets", "Summarize the tickets", nil, nil},
		{"board card is not a ticket", "Create a card on the board", nil, nil},
		{"canvas plan is not a ticket", "Put this plan on Canvas", nil, nil},
		{"open existing issue", "Open the issue in the browser", nil, nil},
		{"add issue to a list", "Add the issue to the list", nil, nil},
		{"bug fix is code", "Add a bug fix", nil, nil},
		{"make issue public", "Make the issue public", nil, nil},

		{"track steps", "Track steps 1 and 2", nil, []string{"issue_create"}},
		{"track steps words", "Track steps one and two", nil, []string{"issue_create"}},
		{"create ticket", "Create a ticket for the login bug", nil, []string{"issue_create"}},
		{"open a ticket", "Open a ticket for login", nil, []string{"issue_create"}},
		{"file issue", "File an issue about login", nil, []string{"issue_create"}},
		{"file bug as issue", "File the login bug as an issue", nil, []string{"issue_create"}},
		{"turn plan into tickets", "Turn this plan into tickets", nil, []string{"issue_create"}},
		{"add to backlog", "Add these to the backlog", nil, []string{"issue_create"}},

		{"progress note", "Add a progress note to f-12345678", nil, []string{"issue_note"}},
		{"note on ticket", "Add a note to the ticket", nil, []string{"issue_note"}},
		{"comment on mention", "Leave a comment on @issue:f-12345678", nil, []string{"issue_comment"}},
		{"comment on id", "Comment on f-12345678", nil, []string{"issue_comment"}},
		{"claim id", "Claim f-12345678", nil, []string{"issue_claim"}},
		{"assign ticket", "Assign the ticket to me", nil, []string{"issue_assign"}},
		{"close id", "Close f-12345678", nil, []string{"issue_close"}},
		{"mark ticket done", "Mark the ticket done", nil, []string{"issue_transition"}},
		{"reopen id", "Reopen f-12345678", nil, []string{"issue_transition"}},
		{"update id", "Update f-12345678 title to Cache fix", nil, []string{"issue_update"}},
		{"rename ticket", "Rename the ticket", nil, []string{"issue_update"}},
		{"link ids", "Link f-12345678 to f-87654321", nil, []string{"issue_dep"}},
		{"deictic close in issue thread", "Close it", []string{"f-12345678"}, []string{"issue_close"}},
		{"code deictic close is not a ticket", "Close it after the file compiles", []string{"f-12345678"}, nil},
		{"code deictic update is not a ticket", "Update it to use the new API", []string{"f-12345678"}, nil},
		{"deictic note in issue thread", "Add a progress note", []string{"f-12345678"}, []string{"issue_note"}},
		{"note about the thread", "Add a note to it", []string{"f-12345678"}, []string{"issue_note"}},
		{"code comment in issue thread", "Add a comment to the code", []string{"f-12345678"}, nil},
		{"deictic close after mention", "Fix @issue:f-12345678 and close it", nil, []string{"issue_close"}},
		{"explicit close plus summary", "Summarize f-12345678 and close f-87654321", nil, []string{"issue_close"}},
		{"negated clause stays local", "Don't close f-12345678, add a note to it", nil, []string{"issue_note"}},
		{"broad change block wins", "Don't change anything, close f-12345678", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, opsOf(tc.body, tc.targets, false))
		})
	}
}

func TestIssueWritePolicyAutoTrackOnlyWhenConfigured(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"implementation", "Implement the login fix"},
		{"refactor", "Refactor the cache layer"},
		{"board work is not project tracking", "Add a child card"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Empty(t, opsOf(tc.body, nil, false), "unconfigured tracking must not create tickets")
		})
	}
	assert.Equal(t, []string{"issue_create"}, opsOf("Implement the login fix", nil, true))
	assert.Equal(t, []string{"issue_create"}, opsOf("Refactor the cache layer", nil, true))
	assert.Empty(t, opsOf("Add a child card", nil, true), "a board action is not implementation tracking")
	assert.Empty(t, opsOf("What is a mutex?", nil, true), "questions never auto-track")
	assert.Empty(t, opsOf("Explain the board renderer", nil, true), "explanations never auto-track")
	assert.Equal(t, []string{"issue_note"}, opsOf("Add a progress note to f-12345678", nil, true),
		"an explicit note is not replaced by an automatic create")
}

func TestTrackingConfiguredIsExplicit(t *testing.T) {
	assert.False(t, trackingConfigured(nil, false))
	assert.False(t, trackingConfigured([]byte(`false`), false))
	assert.False(t, trackingConfigured([]byte(`"off"`), false))
	assert.False(t, trackingConfigured([]byte(`"nonsense"`), false))
	assert.False(t, trackingConfigured([]byte(`{"mode":"off"}`), false))
	assert.True(t, trackingConfigured([]byte(`true`), false))
	assert.True(t, trackingConfigured([]byte(`"auto"`), false))
	assert.True(t, trackingConfigured([]byte(`{"mode":"auto"}`), false))
	assert.True(t, trackingConfigured(nil, true))
	assert.False(t, trackingConfigured(nil, false))
}

func TestBoardIntentSeparatesReadsAndWrites(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		read, write bool
	}{
		{"canvas bare is a view", "/canvas", true, false},
		{"canvas show", "/canvas show", true, false},
		{"canvas status", "/canvas status", true, false},
		{"canvas prefix show", "/canvas: show the board", true, false},
		{"canvas publish", "/canvas publish", true, true},
		{"canvas apply", "/canvas apply the patch", true, true},
		{"canvas add card", "/canvas add a child card", true, true},
		{"canvas write is negated", "/canvas publish, don't change anything", true, false},
		{"explicit card", "Add a child card", true, true},
		{"plan on canvas", "Put this plan on Canvas", true, true},
		{"selected card", "Show the selected card", true, false},
		{"board question", "What does the board show?", true, false},
		{"question with add", "Can you add a card?", true, false},
		{"code discussion", "Explain how the board renderer works. Don't change anything.", false, false},
		{"plan for the renderer", "Make a plan for the board renderer", false, false},
		{"negated card write", "Don't add a card", true, false},
		{"card component", "Add a card component", false, false},
		{"canvaslike is not a command", "/canvaslike show", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			read, write := boardIntent(tc.body)
			assert.Equal(t, tc.read, read, "read")
			assert.Equal(t, tc.write, write, "write")
		})
	}
}
