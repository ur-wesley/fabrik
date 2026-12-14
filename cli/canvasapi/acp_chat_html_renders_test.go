package canvasapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// setupRenderChat starts one Chat thread whose provider stream is scripted, so a
// test can place a stored render exactly where a provider would call
// chat_render_html.
func setupRenderChat(t *testing.T) (ACPSession, *scriptedChatProvider) {
	t.Helper()
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	prov := &scriptedChatProvider{}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-render", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	return sess, prov
}

// insertRender stores one render for the session, as the chat_render_html tool
// handler does, and fails the test when the store rejects it.
func insertRender(t *testing.T, sessionID, title string, height int) canvasstore.ChatHTMLRender {
	t.Helper()
	saved, err := canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
		SessionID: sessionID, Title: title, HTML: "<style>body{color:red}</style><p>" + title + "</p>", Height: height,
	})
	require.NoError(t, err)
	return saved
}

// lastAssistantActivity returns the persisted activity feed of the session's
// last assistant message.
func lastAssistantActivity(t *testing.T, sessionID string) string {
	t.Helper()
	msgs, err := canvasstore.ListChatMessages(background(), sessionID)
	require.NoError(t, err)
	require.NotEmpty(t, msgs)
	last := msgs[len(msgs)-1]
	require.Equal(t, "assistant", last.Role)
	if last.ActivityJSON == nil {
		return ""
	}
	return *last.ActivityJSON
}

// renderEventIDs lists the ids of every html_render event in events, in order.
func renderEventIDs(events []PatchEvent) []string {
	var ids []string
	for _, ev := range events {
		if ev.Kind == canvasacp.EventKindHTMLRender && ev.HTMLRender != nil {
			ids = append(ids, ev.HTMLRender.ID)
		}
	}
	return ids
}

func TestRenderSweepEmitsOncePerID(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	sid := sess.ID
	saved := insertRender(t, sid, "Issue counts", 320)

	sweeper := newRenderSweeper(sid, "", time.Now().UTC())
	first := sweeper.sweep(ctx)
	require.Len(t, first, 1)
	assert.Equal(t, canvasacp.EventKindHTMLRender, first[0].Kind)
	require.NotNil(t, first[0].HTMLRender)
	assert.Equal(t, saved.ID, first[0].HTMLRender.ID)
	assert.Equal(t, "Issue counts", first[0].HTMLRender.Title)
	assert.Equal(t, 320, first[0].HTMLRender.Height)
	assert.NotZero(t, first[0].TS, "the live event carries a timestamp")

	assert.Empty(t, sweeper.sweep(ctx), "an id is emitted at most once per turn")

	// A second render arriving later is emitted on the next sweep.
	second := insertRender(t, sid, "Trend", 200)
	again := sweeper.sweep(ctx)
	require.Len(t, again, 1)
	assert.Equal(t, second.ID, again[0].HTMLRender.ID)
}

func TestRenderSweepOrdersAndScopesBySession(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	otherSess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	sid := sess.ID
	other := otherSess.ID
	since := time.Now().UTC().Add(-time.Minute)

	first := insertRender(t, sid, "First", 200)
	insertRender(t, other, "Elsewhere", 400)
	second := insertRender(t, sid, "Second", 260)

	sweeper := newRenderSweeper(sid, "", since)
	got := renderEventIDs(sweeper.sweep(ctx))
	assert.Equal(t, []string{first.ID, second.ID}, got, "this session's renders, oldest first")
}

func TestRenderSweepIgnoresStaleTurnID(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	legacySess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	sid := sess.ID
	since := time.Now().UTC()

	saved, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: sid, TurnID: "turn-from-an-older-send", Title: "Chart",
		HTML: "<p>chart</p>", Height: 300,
	})
	require.NoError(t, err)
	// A row from an earlier turn stays out of this turn.
	_, err = canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: sid, TurnID: "turn-from-an-older-send", Title: "Older",
		HTML: "<p>older</p>", Height: 300, CreatedAt: since.Add(-time.Minute).Format(time.RFC3339Nano),
	})
	require.NoError(t, err)

	sweeper := newRenderSweeper(sid, "turn-current", since)
	assert.Empty(t, sweeper.sweep(ctx), "a render bound to another turn is skipped")

	// With no turn id on the sweeper (legacy provider), creation time still
	// binds a row inside the skew window to this turn.
	legacy := newRenderSweeper(legacySess.ID, "", since)
	legacyRow, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: legacySess.ID, TurnID: "turn-from-an-older-send", Title: "Chart",
		HTML: "<p>chart</p>", Height: 300,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{legacyRow.ID}, renderEventIDs(legacy.sweep(ctx)))
	assert.NotEmpty(t, saved.ID)
}

func TestRenderSweepAllowsClockSkew(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	sid := sess.ID
	since := time.Now().UTC()

	// A row written a moment before the turn started (same-second rounding of
	// the stored timestamp) still belongs to this turn.
	skewed, err := canvasstore.InsertChatHTMLRender(ctx, canvasstore.ChatHTMLRender{
		SessionID: sid, Title: "Just before", HTML: "<p>a</p>", Height: 200,
		CreatedAt: since.Add(-time.Second).Format(time.RFC3339Nano),
	})
	require.NoError(t, err)

	sweeper := newRenderSweeper(sid, "", since)
	assert.Equal(t, []string{skewed.ID}, renderEventIDs(sweeper.sweep(ctx)))
}

func TestStreamEmitsHTMLRenderAfterRenderToolEnd(t *testing.T) {
	sess, prov := setupRenderChat(t)
	var saved canvasstore.ChatHTMLRender
	var insertErr error
	prov.onSend = func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
		out <- PatchEvent{Kind: canvasacp.EventKindToolStart, Tool: "chat_render_html", Status: canvasacp.StatusRunning, Detail: "Issue counts"}
		saved, insertErr = canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
			SessionID: sess.ID, Title: "Issue counts",
			HTML: "<style>body{color:red}</style><p>chart</p>", Height: 320,
		})
		out <- PatchEvent{Kind: canvasacp.EventKindToolEnd, Tool: "fabrik_chat_render_html", Status: canvasacp.StatusCompleted}
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "—"}
	}

	var live []PatchEvent
	out, err := StreamChatWithAttachments(sess.ID, "show issue counts per status as a chart", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, insertErr)
	require.NotEmpty(t, saved.ID)

	// The render event lands live, directly after the render tool's tool_end.
	toolEnd := -1
	for i, ev := range live {
		if ev.Kind == canvasacp.EventKindToolEnd && strings.HasSuffix(ev.Tool, "chat_render_html") {
			toolEnd = i
			break
		}
	}
	require.GreaterOrEqual(t, toolEnd, 0, "the tool_end is emitted live")
	require.Len(t, live, toolEnd+3, "tool_end, then the render event, then the reply")
	assert.Equal(t, canvasacp.EventKindHTMLRender, live[toolEnd+1].Kind)
	require.NotNil(t, live[toolEnd+1].HTMLRender)
	assert.Equal(t, saved.ID, live[toolEnd+1].HTMLRender.ID)
	assert.Equal(t, []string{saved.ID}, renderEventIDs(out.Events))
	assert.Equal(t, []string{saved.ID}, renderEventIDs(live))

	// The persisted activity feed carries the same event, so a reload rebuilds
	// the frame without parsing any tool output.
	activity := lastAssistantActivity(t, sess.ID)
	assert.Contains(t, activity, `"kind":"html_render"`)
	assert.Contains(t, activity, saved.ID)
	assert.NotContains(t, activity, "<style>", "the sweep never copies the page html into the feed")

	// History hydration hands the same event back untouched.
	history, herr := ChatHistory(sess.ID, 1)
	require.NoError(t, herr)
	require.Len(t, history, 1)
	require.NotNil(t, history[0].ActivityJSON)
	assert.Contains(t, *history[0].ActivityJSON, `"kind":"html_render"`)
	assert.Contains(t, *history[0].ActivityJSON, saved.ID)
}

func TestFinalizeSweepsRendersWithoutToolEnd(t *testing.T) {
	sess, prov := setupRenderChat(t)
	var saved canvasstore.ChatHTMLRender
	var insertErr error
	prov.onSend = func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
		// The tool ran and stored its page, but the provider never reported a
		// tool_end for it.
		saved, insertErr = canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
			SessionID: sess.ID, Title: "Trend", HTML: "<p>trend</p>", Height: 240,
		})
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Partial work"}
	}

	out, err := StreamChatWithAttachments(sess.ID, "chart the trend", "", nil)
	require.NoError(t, err)
	require.NoError(t, insertErr)
	require.NotEmpty(t, saved.ID)

	assert.Equal(t, []string{saved.ID}, renderEventIDs(out.Events))
	activity := lastAssistantActivity(t, sess.ID)
	assert.Contains(t, activity, `"kind":"html_render"`)
	assert.Contains(t, activity, saved.ID)
}

func TestRenderSweepStaysOutOfOtherTurns(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ctx := background()
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "fake-default", "[]")
	require.NoError(t, err)
	sid := sess.ID
	past := time.Now().UTC()
	insertRender(t, sid, "Previous turn", 200)

	// A turn that starts now must not re-emit the page of the previous turn.
	sweeper := newRenderSweeper(sid, "turn-next", past.Add(time.Minute))
	assert.Empty(t, sweeper.sweep(ctx))
}

func TestRenderSweepConsecutiveTurnsDoNotDuplicate(t *testing.T) {
	sess, prov := setupRenderChat(t)
	var (
		saved      canvasstore.ChatHTMLRender
		insertErr  error
		insertOnce bool
	)
	prov.onSend = func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
		if !insertOnce {
			insertOnce = true
			saved, insertErr = canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
				SessionID: sess.ID, Title: "Previous turn", HTML: "<p>old</p>", Height: 200,
			})
		}
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
	}

	first, err := StreamChatWithAttachments(sess.ID, "first turn", "", nil)
	require.NoError(t, err)
	require.NoError(t, insertErr)
	assert.Equal(t, []string{saved.ID}, renderEventIDs(first.Events))

	// The second turn starts well inside renderSweepSkew, so the first turn's
	// render row is still in the time window and must not be emitted again.
	second, err := StreamChatWithAttachments(sess.ID, "second turn", "", nil)
	require.NoError(t, err)
	assert.Empty(t, renderEventIDs(second.Events), "a consecutive turn must not replay the prior render")
}

func TestRenderSweepFinalSweepEmitsLive(t *testing.T) {
	sess, prov := setupRenderChat(t)
	var saved canvasstore.ChatHTMLRender
	var insertErr error
	prov.onSend = func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
		saved, insertErr = canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
			SessionID: sess.ID, Title: "Trend", HTML: "<p>trend</p>", Height: 240,
		})
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "Partial work"}
	}

	var live []PatchEvent
	out, err := StreamChatWithAttachments(sess.ID, "chart the trend", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, insertErr)
	require.NotEmpty(t, saved.ID)

	assert.Equal(t, []string{saved.ID}, renderEventIDs(out.Events))
	assert.Equal(t, []string{saved.ID}, renderEventIDs(live),
		"the final sweep must emit the html_render live before reload")
}

func TestStreamEmitsHTMLRenderAfterAnyToolEnd(t *testing.T) {
	sess, prov := setupRenderChat(t)
	var saved canvasstore.ChatHTMLRender
	var insertErr error
	prov.onSend = func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
		out <- PatchEvent{Kind: canvasacp.EventKindToolStart, Tool: "mcp_tool_call", Status: canvasacp.StatusRunning}
		saved, insertErr = canvasstore.InsertChatHTMLRender(background(), canvasstore.ChatHTMLRender{
			SessionID: sess.ID, Title: "Generic", HTML: "<p>chart</p>", Height: 320,
		})
		out <- PatchEvent{Kind: canvasacp.EventKindToolEnd, Tool: "mcp_tool_call", Status: canvasacp.StatusCompleted}
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
	}

	var live []PatchEvent
	_, err := StreamChatWithAttachments(sess.ID, "chart it", "",
		func(ev PatchEvent, _ int, _ string) { live = append(live, ev) })
	require.NoError(t, err)
	require.NoError(t, insertErr)

	toolEnd := -1
	for i, ev := range live {
		if ev.Kind == canvasacp.EventKindToolEnd {
			toolEnd = i
			break
		}
	}
	require.GreaterOrEqual(t, toolEnd, 0)
	require.Greater(t, len(live), toolEnd+1)
	assert.Equal(t, canvasacp.EventKindHTMLRender, live[toolEnd+1].Kind,
		"a provider that reports the MCP call under a generic name still shows the page mid-turn")
	require.NotNil(t, live[toolEnd+1].HTMLRender)
	assert.Equal(t, saved.ID, live[toolEnd+1].HTMLRender.ID)
}
