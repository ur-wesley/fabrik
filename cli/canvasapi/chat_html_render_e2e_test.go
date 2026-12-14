// End-to-end acceptance for the inline HTML render: one full chat turn on a
// FakeProvider, the stored page the chat_render_html tool writes, and the
// provider's tool_end that carries no detail at all — exactly the activity_json
// shape the Investigation found. Every frame asserted here comes from the stored
// render row and nothing else.
package canvasapi

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// renderE2EToolName is the display tool as Claude and Cursor name it on the
// wire. The sweep never matches on the name, so the tests keep a provider form
// that is not the bare tool name on purpose.
const renderE2EToolName = "mcp__fabrik__chat_render_html"

// renderE2EHTML is a page with more than 24 CSS braces before any payload — the
// shape that made the deleted GUI text scanner give up on real renders.
const renderE2EHTML = `<style>
.chart{display:grid;gap:4px}.bar{background:var(--chart-1)}
.bar:hover{background:var(--chart-2)}.axis{color:var(--muted-foreground)}
</style><div class="chart"><div class="bar" style="width:40%">open 4</div>` +
	`<div class="bar" style="width:20%">done 2</div></div>`

// renderE2EChat starts one chat thread whose turn runs on a real FakeProvider.
func renderE2EChat(t *testing.T) (ACPSession, *canvasacp.FakeProvider) {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	fake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	handle, herr := fake.StartSession(context.Background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, herr)
	defaultChatStore.set(sess.ID, chatEntry{provider: fake, handle: handle})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	return sess, fake
}

// insertRenderRow stores one page the way the chat_render_html handler does for
// the chat session. The tool-to-store binding itself is pinned in
// internal/mcpserver/handlers_html_render_test.go, which cannot be reached from
// here: that package imports this one. It returns the error instead of failing,
// because a scripted step runs off the test goroutine.
func insertRenderRow(sessionID, title string, height int) (canvasacp.HTMLRenderRef, error) {
	saved, err := canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
		SessionID: sessionID, Title: title, HTML: renderE2EHTML, Height: height,
	})
	if err != nil {
		return canvasacp.HTMLRenderRef{}, err
	}
	return canvasacp.HTMLRenderRef{ID: saved.ID, Title: saved.Title, Height: saved.Height}, nil
}

// historyRenderIDs returns the html_render ids of the session's persisted
// assistant activity, read back through ChatHistory.
func historyRenderIDs(t *testing.T, sessionID string) []string {
	t.Helper()
	history, err := ChatHistory(sessionID, 5)
	require.NoError(t, err)
	var ids []string
	for _, msg := range history {
		if msg.ActivityJSON == nil {
			continue
		}
		var events []struct {
			Kind       string `json:"kind"`
			HTMLRender *struct {
				ID string `json:"id"`
			} `json:"html_render"`
		}
		require.NoError(t, json.Unmarshal([]byte(*msg.ActivityJSON), &events))
		for _, ev := range events {
			if ev.Kind == canvasacp.EventKindHTMLRender && ev.HTMLRender != nil {
				ids = append(ids, ev.HTMLRender.ID)
			}
		}
	}
	return ids
}

// TestChatHTMLRenderE2ELiveAndPersisted is the acceptance case the plan names:
// the agent renders mid-turn, the provider reports the call under its own MCP
// name with an empty detail, and the frame still arrives live and survives a
// reload.
func TestChatHTMLRenderE2ELiveAndPersisted(t *testing.T) {
	sess, fake := renderE2EChat(t)

	var stored canvasacp.HTMLRenderRef
	var hookErr error
	fake.SetScript(
		canvasacp.FakeStep{ToolCall: func(context.Context) {
			stored, hookErr = insertRenderRow(sess.ID, "Issue counts by status", 320)
		}},
		canvasacp.FakeStep{Events: []PatchEvent{
			{Kind: canvasacp.EventKindToolStart, Tool: renderE2EToolName, Status: canvasacp.StatusRunning,
				Detail: "Issue counts by status"},
			// No detail: the provider gave Fabrik nothing to display.
			{Kind: canvasacp.EventKindToolEnd, Tool: renderE2EToolName, Status: canvasacp.StatusCompleted},
		}},
		canvasacp.FakeStep{Text: "Open leads, two done."},
	)

	var live []PatchEvent
	out, err := StreamChatWithAttachments(sess.ID, "show issue counts per status as a chart", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, hookErr)
	require.NotEmpty(t, stored.ID, "the tool stored a render row")

	toolEnd := -1
	for i, ev := range live {
		if ev.Kind == canvasacp.EventKindToolEnd && ev.Tool == renderE2EToolName {
			toolEnd = i
		}
	}
	require.GreaterOrEqual(t, toolEnd, 0, "the provider tool_end reaches the live stream")
	assert.Empty(t, live[toolEnd].Detail, "the provider sent no tool output")

	require.Greater(t, len(live), toolEnd+1, "a render event follows the tool_end")
	assert.Equal(t, canvasacp.EventKindHTMLRender, live[toolEnd+1].Kind)
	require.NotNil(t, live[toolEnd+1].HTMLRender)
	assert.Equal(t, stored.ID, live[toolEnd+1].HTMLRender.ID)
	assert.Equal(t, "Issue counts by status", live[toolEnd+1].HTMLRender.Title)
	assert.Equal(t, 320, live[toolEnd+1].HTMLRender.Height)

	assert.Equal(t, []string{stored.ID}, renderEventIDs(out.Events))
	assert.Equal(t, []string{stored.ID}, renderEventIDs(live), "exactly one frame per stored page")

	activity := lastAssistantActivity(t, sess.ID)
	assert.Contains(t, activity, `"kind":"html_render"`)
	assert.Contains(t, activity, stored.ID)
	assert.NotContains(t, activity, renderE2EHTML, "the feed carries the reference, never the page")
	assert.Equal(t, []string{stored.ID}, historyRenderIDs(t, sess.ID), "a reload still gets the frame")
}

// TestChatHTMLRenderE2EPersistedWithoutToolEnd covers a provider that never
// reports the call (a cancelled turn, a renamed tool): the finalize sweep still
// attaches the page to the persisted turn.
func TestChatHTMLRenderE2EPersistedWithoutToolEnd(t *testing.T) {
	sess, fake := renderE2EChat(t)

	var stored canvasacp.HTMLRenderRef
	var hookErr error
	fake.SetScript(
		canvasacp.FakeStep{ToolCall: func(context.Context) {
			stored, hookErr = insertRenderRow(sess.ID, "Trend", 240)
		}},
		canvasacp.FakeStep{Text: "Trend is up."},
	)

	var live []PatchEvent
	out, err := StreamChatWithAttachments(sess.ID, "chart the trend", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, hookErr)
	require.NotEmpty(t, stored.ID)

	assert.Equal(t, []string{stored.ID}, renderEventIDs(live),
		"finalize emits the page live even without a tool_end")
	assert.Equal(t, []string{stored.ID}, renderEventIDs(out.Events), "finalize still attaches the page")
	assert.Contains(t, lastAssistantActivity(t, sess.ID), stored.ID)
	assert.Equal(t, []string{stored.ID}, historyRenderIDs(t, sess.ID))
}

// TestChatHTMLRenderE2ENeverEmitsAnotherSessionsRender keeps the sweep scoped to
// the chat that owns the row, even when a parallel chat renders in the same
// second.
func TestChatHTMLRenderE2ENeverEmitsAnotherSessionsRender(t *testing.T) {
	sess, fake := renderE2EChat(t)
	other, err := canvasstore.CreateACPSession(background(), sess.BoardID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	otherSession := other.ID

	var mine, theirs canvasacp.HTMLRenderRef
	var hookErr error
	fake.SetScript(
		canvasacp.FakeStep{ToolCall: func(context.Context) {
			if theirs, hookErr = insertRenderRow(otherSession, "Another chat", 400); hookErr != nil {
				return
			}
			mine, hookErr = insertRenderRow(sess.ID, "This chat", 200)
		}},
		canvasacp.FakeStep{Events: []PatchEvent{
			{Kind: canvasacp.EventKindToolEnd, Tool: renderE2EToolName, Status: canvasacp.StatusCompleted},
		}},
		canvasacp.FakeStep{Text: "Only mine."},
	)

	var live []PatchEvent
	out, err := StreamChatWithAttachments(sess.ID, "chart it", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, hookErr)
	require.NotEmpty(t, mine.ID)
	require.NotEmpty(t, theirs.ID)

	assert.Equal(t, []string{mine.ID}, renderEventIDs(live))
	assert.Equal(t, []string{mine.ID}, renderEventIDs(out.Events))
	activity := lastAssistantActivity(t, sess.ID)
	assert.Contains(t, activity, mine.ID)
	assert.NotContains(t, activity, theirs.ID, "another chat's page never rides this turn")

	// The other chat owns its own row, and this turn's page is not in it.
	rows, lerr := canvasstore.ListChatHTMLRendersSince(background(), otherSession, time.Now().Add(-time.Minute))
	require.NoError(t, lerr)
	require.Len(t, rows, 1)
	assert.Equal(t, theirs.ID, rows[0].ID)
}
