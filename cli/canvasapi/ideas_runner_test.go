package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// manualIdeasClock is a deterministic clock whose timers fire on AdvanceTo.
type manualIdeasClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []manualIdeasWaiter
	armed   int
}

type manualIdeasWaiter struct {
	at time.Time
	ch chan time.Time
}

func newManualIdeasClock(now time.Time) *manualIdeasClock {
	return &manualIdeasClock{now: now}
}

func (c *manualIdeasClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualIdeasClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.armed++
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.waiters = append(c.waiters, manualIdeasWaiter{at: c.now.Add(d), ch: ch})
	return ch
}

func (c *manualIdeasClock) armedCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.armed
}

func (c *manualIdeasClock) Advance(d time.Duration) {
	c.AdvanceTo(c.Now().Add(d))
}

func (c *manualIdeasClock) AdvanceTo(t time.Time) {
	c.mu.Lock()
	c.now = t
	due := make([]chan time.Time, 0)
	keep := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(t) {
			keep = append(keep, w)
			continue
		}
		due = append(due, w.ch)
	}
	c.waiters = keep
	c.mu.Unlock()
	for _, ch := range due {
		select {
		case ch <- t:
		default:
		}
	}
}

type ideasTestRig struct {
	t          *testing.T
	ctx        context.Context
	clock      *manualIdeasClock
	runner     *IdeasRunner
	calls      atomic.Int32
	changed    atomic.Int32
	lastPrompt atomic.Value
	prompt     func(ctx context.Context, prompt string) (string, error)
}

func enabledIdeasSettings() ideas.Settings {
	return ideas.Settings{AIEnabled: true, NoticeSeen: true, DailyLimit: 100}
}

func setupIdeasRunner(
	t *testing.T, settings ideas.Settings,
	prompt func(ctx context.Context, prompt string) (string, error),
) *ideasTestRig {
	t.Helper()
	return startIdeasRunnerForTest(t, setupIdeasTest(t), settings, prompt)
}

func startIdeasRunnerForTest(
	t *testing.T, ctx context.Context, settings ideas.Settings,
	prompt func(ctx context.Context, prompt string) (string, error),
) *ideasTestRig {
	t.Helper()
	_, err := SaveIdeaSettings(ctx, settings)
	require.NoError(t, err)
	clock := newManualIdeasClock(time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local))
	rig := &ideasTestRig{t: t, ctx: ctx, clock: clock, prompt: prompt}
	rig.lastPrompt.Store("")
	rig.runner = NewIdeasRunner(IdeasRunnerDeps{
		Clock: clock,
		Prompt: func(ctx context.Context, _ string, _ string, p string) (string, error) {
			rig.calls.Add(1)
			rig.lastPrompt.Store(p)
			if rig.prompt == nil {
				return "", nil
			}
			return rig.prompt(ctx, p)
		},
		OnChanged: func() { rig.changed.Add(1) },
	})
	SetIdeasRunner(rig.runner)
	rig.runner.Start(ctx)
	t.Cleanup(rig.runner.Stop)
	rig.waitArmed(1)
	return rig
}

func (r *ideasTestRig) waitArmed(n int) {
	r.t.Helper()
	waitForIdeas(r.t, func() bool { return r.clock.armedCount() >= n },
		fmt.Sprintf("clock armed >= %d", n))
}

func (r *ideasTestRig) waitCalls(n int32) {
	r.t.Helper()
	waitForIdeas(r.t, func() bool { return r.calls.Load() >= n },
		fmt.Sprintf("prompt calls >= %d", n))
}

func (r *ideasTestRig) saveParagraphs(paragraphs ...ideas.Paragraph) ideas.Sheet {
	r.t.Helper()
	sheet, err := SaveIdeaSheet(r.ctx, SaveIdeaSheetData{Paragraphs: paragraphs})
	require.NoError(r.t, err)
	return sheet
}

func (r *ideasTestRig) saveSheet(id string, revision int, paragraphs ...ideas.Paragraph) ideas.Sheet {
	r.t.Helper()
	sheet, err := SaveIdeaSheet(r.ctx, SaveIdeaSheetData{
		SheetID: id, BaseRevision: revision, Paragraphs: paragraphs,
	})
	require.NoError(r.t, err)
	return sheet
}

func waitForIdeas(t *testing.T, cond func() bool, what string) {
	t.Helper()
	// Generous on purpose: database writes are slow while other suites run.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

type ideaPromptBatchItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func parseIdeaPromptBatch(t *testing.T, prompt string) []ideaPromptBatchItem {
	t.Helper()
	const marker = "Data (JSON):\n"
	idx := strings.Index(prompt, marker)
	require.GreaterOrEqual(t, idx, 0, "prompt has no data block")
	var doc struct {
		Batch []ideaPromptBatchItem `json:"batch"`
	}
	require.NoError(t, json.Unmarshal([]byte(prompt[idx+len(marker):]), &doc))
	return doc.Batch
}

func ideaAnswerFromPrompt(t *testing.T, prompt, tag string) string {
	t.Helper()
	batch := parseIdeaPromptBatch(t, prompt)
	results := make([]map[string]any, 0, len(batch))
	for i, item := range batch {
		words := strings.Fields(item.Text)
		label := strings.Join(words[:min(3, len(words))], " ")
		question := ""
		if i == 0 {
			question = "Was hilft dir?"
		}
		results = append(results, map[string]any{
			"id": item.ID, "label": label, "concepts": []string{"Fokus", "Zeit"},
			"tags": []string{tag}, "links": []any{}, "question": question,
		})
	}
	raw, err := json.Marshal(map[string]any{"results": results})
	require.NoError(t, err)
	return string(raw)
}

func answerFirstIdeaOnly(t *testing.T, prompt string) string {
	t.Helper()
	batch := parseIdeaPromptBatch(t, prompt)
	require.NotEmpty(t, batch)
	raw, err := json.Marshal(map[string]any{"results": []map[string]any{{
		"id": batch[0].ID, "label": "Erster", "concepts": []string{"Fokus", "Zeit"},
		"tags": []string{"fokus"}, "links": []any{}, "question": "",
	}}})
	require.NoError(t, err)
	return string(raw)
}

func findIdeaByBody(snap IdeaSnapshot, body string) ideas.Idea {
	for _, idea := range snap.Ideas {
		if idea.Body == body {
			return idea
		}
	}
	return ideas.Idea{}
}

func hasIdeaTag(idea ideas.Idea, name string) bool {
	for _, tag := range idea.Tags {
		if tag.Name == name {
			return true
		}
	}
	return false
}

func TestIdeasRunnerEndToEndEnrichesAfterQuiet(t *testing.T) {
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	bodyA := "Beim Joggen kommen mir die besten Ideen für den Fokus"
	bodyB := "Am Abend brauche ich Ruhe und wenig Zeitdruck"
	rig.saveParagraphs(ideas.Paragraph{Body: bodyA}, ideas.Paragraph{Body: bodyB})

	rig.waitArmed(2) // local tag timer at +3s
	rig.clock.Advance(4 * time.Second)
	rig.waitArmed(3) // local pass done; AI timer at +5s
	require.Zero(t, rig.calls.Load(), "nothing goes to the AI before AIQuiet")

	rig.clock.Advance(2 * time.Second)
	rig.waitCalls(1)
	waitForIdeas(t, func() bool { return rig.changed.Load() >= 1 }, "changed notification")

	snap, err := ListIdeas(rig.ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas, 2)
	ideaA := findIdeaByBody(snap, bodyA)
	ideaB := findIdeaByBody(snap, bodyB)
	require.NotEmpty(t, ideaA.ID)
	assert.Equal(t, "Beim Joggen kommen", ideaA.Label)
	assert.Equal(t, "Am Abend brauche", ideaB.Label)
	assert.ElementsMatch(t, []string{"Was hilft dir?", ""}, []string{ideaA.Question, ideaB.Question})
	for _, idea := range snap.Ideas {
		assert.True(t, hasIdeaTag(idea, "fokus"), "idea %s tags = %v", idea.ID, idea.Tags)
	}

	status, err := getIdeaAIStatusAt(rig.ctx, rig.clock.Now())
	require.NoError(t, err)
	assert.Equal(t, 1, status.RunsToday)
	assert.Equal(t, "", status.LastError)
}

func TestIdeasRunnerTypingResetsTimers(t *testing.T) {
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	body := "Erster Gedanke über Fokus und Zeit"
	sheet := rig.saveParagraphs(ideas.Paragraph{Body: body})

	rig.waitArmed(2)
	rig.clock.Advance(4 * time.Second)
	rig.waitArmed(3)
	require.Zero(t, rig.calls.Load())

	rig.saveSheet(sheet.ID, sheet.Revision, ideas.Paragraph{Body: body})
	rig.waitArmed(4)
	rig.clock.Advance(4 * time.Second)
	rig.waitArmed(5)
	require.Zero(t, rig.calls.Load(), "typing again must reset the AI timer")

	rig.clock.Advance(2 * time.Second)
	rig.waitCalls(1)
}

func TestIdeasRunnerDisabledOrNoticeUnseenNeverSends(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings ideas.Settings
	}{
		{name: "disabled", settings: ideas.Settings{AIEnabled: false, NoticeSeen: true, DailyLimit: 100}},
		{name: "notice-unseen", settings: ideas.Settings{AIEnabled: true, NoticeSeen: false, DailyLimit: 100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := setupIdeasRunner(t, tc.settings, func(context.Context, string) (string, error) {
				t.Error("prompt must not be called")
				return "", nil
			})
			rig.saveParagraphs(ideas.Paragraph{Body: "Dieser Gedanke hat genug Wörter für die KI"})
			rig.waitArmed(2)
			rig.clock.Advance(10 * time.Second)
			rig.waitArmed(3)
			assert.Zero(t, rig.calls.Load())
		})
	}
}

func TestIdeasRunnerDailyLimitWaitsUntilNextMidnight(t *testing.T) {
	rig := setupIdeasRunner(t, ideas.Settings{AIEnabled: true, NoticeSeen: true, DailyLimit: 1},
		func(_ context.Context, prompt string) (string, error) {
			return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
		})
	require.NoError(t, canvasstore.RecordIdeaAIRun(rig.ctx, rig.clock.Now(), 1, ""))
	rig.saveParagraphs(ideas.Paragraph{Body: "Ein Gedanke mit genug Wörtern für die KI"})

	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	rig.waitArmed(3) // parked until next local midnight
	require.Zero(t, rig.calls.Load())

	midnight := ideaNextLocalMidnight(rig.clock.Now())
	rig.clock.AdvanceTo(midnight.Add(-time.Second))
	assert.Zero(t, rig.calls.Load())

	rig.clock.AdvanceTo(midnight.Add(time.Second))
	rig.waitCalls(1)
}

func TestIdeasRunnerPrivateDeletedAndSettingsOffNeverSend(t *testing.T) {
	t.Run("private", func(t *testing.T) {
		rig := setupIdeasRunner(t, enabledIdeasSettings(), func(context.Context, string) (string, error) {
			t.Error("prompt must not be called")
			return "", nil
		})
		sheet := rig.saveParagraphs(ideas.Paragraph{Body: "Privater Gedanke mit genug Wörtern"})
		rig.waitArmed(2)
		require.NoError(t, SetIdeaPrivate(rig.ctx, sheet.Ideas[0].ID, true))
		rig.clock.Advance(10 * time.Second)
		rig.waitArmed(3)
		assert.Zero(t, rig.calls.Load())
	})

	t.Run("deleted", func(t *testing.T) {
		rig := setupIdeasRunner(t, enabledIdeasSettings(), func(context.Context, string) (string, error) {
			t.Error("prompt must not be called")
			return "", nil
		})
		sheet := rig.saveParagraphs(ideas.Paragraph{Body: "Gelöschter Gedanke mit genug Wörtern"})
		rig.waitArmed(2)
		require.NoError(t, DeleteIdea(rig.ctx, sheet.Ideas[0].ID))
		rig.clock.Advance(10 * time.Second)
		rig.waitArmed(3)
		assert.Zero(t, rig.calls.Load())
	})

	t.Run("settings-off-before-quiet", func(t *testing.T) {
		rig := setupIdeasRunner(t, enabledIdeasSettings(), func(context.Context, string) (string, error) {
			t.Error("prompt must not be called")
			return "", nil
		})
		rig.saveParagraphs(ideas.Paragraph{Body: "Gedanke mit genug Wörtern für die KI"})
		rig.waitArmed(2)
		_, err := SaveIdeaSettings(rig.ctx, ideas.Settings{AIEnabled: false, NoticeSeen: true, DailyLimit: 100})
		require.NoError(t, err)
		rig.waitArmed(3) // wake re-arms the local timer
		rig.clock.Advance(10 * time.Second)
		rig.waitArmed(4)
		assert.Zero(t, rig.calls.Load())
	})
}

func TestIdeasRunnerSettingsAndPrivacyOffWake(t *testing.T) {
	t.Run("settings-on-wakes", func(t *testing.T) {
		rig := setupIdeasRunner(t, ideas.Settings{AIEnabled: false, NoticeSeen: true, DailyLimit: 100},
			func(_ context.Context, prompt string) (string, error) {
				return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
			})
		rig.saveParagraphs(ideas.Paragraph{Body: "Ein Gedanke mit genug Wörtern für die KI"})
		rig.waitArmed(2)
		rig.clock.Advance(10 * time.Second)
		rig.waitArmed(3)
		require.Zero(t, rig.calls.Load())

		_, err := SaveIdeaSettings(rig.ctx, enabledIdeasSettings())
		require.NoError(t, err)
		rig.waitCalls(1)
	})

	t.Run("privacy-off-wakes", func(t *testing.T) {
		rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
			return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
		})
		sheet := rig.saveParagraphs(ideas.Paragraph{Body: "Privater Gedanke mit genug Wörtern"})
		rig.waitArmed(2)
		require.NoError(t, SetIdeaPrivate(rig.ctx, sheet.Ideas[0].ID, true))
		rig.clock.Advance(10 * time.Second)
		rig.waitArmed(3)
		require.Zero(t, rig.calls.Load())

		require.NoError(t, SetIdeaPrivate(rig.ctx, sheet.Ideas[0].ID, false))
		rig.waitCalls(1)
	})
}

func TestIdeasRunnerIneligibleIdeaMarkedDoneWithoutCall(t *testing.T) {
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	rig.saveParagraphs(
		ideas.Paragraph{Body: "zwei Wörter"},
		ideas.Paragraph{Body: "Dieser lange Gedanke geht an die KI"},
	)
	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	rig.waitCalls(1)
	waitForIdeas(t, func() bool {
		pending, err := canvasstore.PendingIdeas(rig.ctx, rig.clock.Now(), 0)
		return err == nil && len(pending) == 0
	}, "short idea marked done")

	prompt, _ := rig.lastPrompt.Load().(string)
	batch := parseIdeaPromptBatch(t, prompt)
	require.Len(t, batch, 1)
	assert.Equal(t, "Dieser lange Gedanke geht an die KI", batch[0].Text)
}

func TestIdeasRunnerFailureBackoffAndFixedReason(t *testing.T) {
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return "", errors.New("provider echoed: " + prompt)
	})
	rig.saveParagraphs(ideas.Paragraph{Body: "Ein Gedanke mit genug Wörtern für die KI"})

	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	rig.waitCalls(1)
	rig.waitArmed(3) // 1 minute backoff timer

	status, err := getIdeaAIStatusAt(rig.ctx, rig.clock.Now())
	require.NoError(t, err)
	assert.Equal(t, ideaReasonProviderFailed, status.LastError)
	assert.NotContains(t, status.LastError, "Ein Gedanke")

	rig.clock.Advance(30 * time.Second)
	assert.Equal(t, int32(1), rig.calls.Load())

	rig.clock.Advance(31 * time.Second)
	rig.waitCalls(2)
	rig.waitArmed(4) // 5 minute backoff timer

	rig.clock.Advance(5 * time.Minute)
	rig.waitCalls(3)
	rig.waitArmed(5) // failed after MaxAttempts, idle timer

	rig.clock.Advance(10 * time.Minute)
	assert.Equal(t, int32(3), rig.calls.Load())
	pending, err := canvasstore.PendingIdeas(rig.ctx, rig.clock.Now(), 0)
	require.NoError(t, err)
	assert.Empty(t, pending, "an idea that failed MaxAttempts times is no longer pending")
}

func TestIdeasRunnerUnansweredBatchIdeaRetriesThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		if calls.Add(1) == 1 {
			return answerFirstIdeaOnly(t, prompt), nil
		}
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	rig.saveParagraphs(
		ideas.Paragraph{Body: "Erster Gedanke mit genug Wörtern hier"},
		ideas.Paragraph{Body: "Zweiter Gedanke mit genug Wörtern hier"},
	)

	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	rig.waitCalls(1)
	rig.waitForPendingCount(1)
	rig.waitArmed(3) // 1 minute retry timer for the unanswered idea
	assert.Equal(t, int32(1), rig.calls.Load())

	rig.clock.Advance(time.Minute + time.Second)
	rig.waitCalls(2)
	waitForIdeas(t, func() bool {
		snap, err := ListIdeas(rig.ctx)
		if err != nil {
			return false
		}
		for _, idea := range snap.Ideas {
			if idea.Label == "" {
				return false
			}
		}
		return len(snap.Ideas) == 2
	}, "both ideas enriched")
}

func (r *ideasTestRig) waitForPendingCount(n int) {
	r.t.Helper()
	waitForIdeas(r.t, func() bool {
		pending, err := canvasstore.PendingIdeas(r.ctx, r.clock.Now().Add(ideaPendingLookahead), 0)
		return err == nil && len(pending) == n
	}, fmt.Sprintf("pending ideas == %d", n))
}

func TestIdeasRunnerStaleAnswerIsNoFailure(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(ctx context.Context, prompt string) (string, error) {
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	sheet := rig.saveParagraphs(ideas.Paragraph{Body: "Originaler Gedanke mit genug Wörtern"})
	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	waitForIdeas(t, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	}, "first prompt started")

	updated := rig.saveSheet(sheet.ID, sheet.Revision,
		ideas.Paragraph{Body: "Veränderter Gedanke mit genug Wörtern"})
	require.Len(t, updated.Ideas, 1)
	require.Equal(t, 2, updated.Ideas[0].Revision)
	close(release)

	waitForIdeas(t, func() bool {
		status, err := getIdeaAIStatusAt(rig.ctx, rig.clock.Now())
		return err == nil && status.RunsToday == 1
	}, "stale answer processed")
	status, err := getIdeaAIStatusAt(rig.ctx, rig.clock.Now())
	require.NoError(t, err)
	assert.Equal(t, "", status.LastError)
	snap, err := ListIdeas(rig.ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas, 1)
	assert.Empty(t, snap.Ideas[0].Label, "stale answer must not be applied")
	pending, err := canvasstore.PendingIdeas(rig.ctx, rig.clock.Now(), 0)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, 2, pending[0].Revision)

	rig.waitArmed(3) // new quiet timer for the edited revision
	rig.clock.Advance(4 * time.Second)
	rig.waitArmed(4)
	rig.clock.Advance(2 * time.Second)
	rig.waitCalls(2)
	waitForIdeas(t, func() bool {
		snap, err := ListIdeas(rig.ctx)
		return err == nil && len(snap.Ideas) == 1 && snap.Ideas[0].Label != ""
	}, "edited revision enriched")
}

func TestIdeasRunnerLocalTagsAfterQuiet(t *testing.T) {
	rig := setupIdeasRunner(t, ideas.Settings{AIEnabled: false, NoticeSeen: true, DailyLimit: 100},
		func(context.Context, string) (string, error) {
			t.Error("prompt must not be called")
			return "", nil
		})
	seeds := rig.saveParagraphs(
		ideas.Paragraph{Body: "fokus eins"},
		ideas.Paragraph{Body: "fokus zwei"},
	)
	rig.waitArmed(2)
	for _, idea := range seeds.Ideas {
		require.NoError(t, AddIdeaTag(rig.ctx, idea.ID, "fokus"))
	}
	body := "Neuer Gedanke über Fokus und Konzentration"
	rig.saveParagraphs(ideas.Paragraph{Body: body})
	rig.waitArmed(3)

	rig.clock.Advance(4 * time.Second)
	rig.waitArmed(4)
	assert.Zero(t, rig.calls.Load())
	waitForIdeas(t, func() bool { return rig.changed.Load() >= 1 }, "local tag change")

	snap, err := ListIdeas(rig.ctx)
	require.NoError(t, err)
	idea := findIdeaByBody(snap, body)
	require.NotEmpty(t, idea.ID)
	assert.True(t, hasIdeaTag(idea, "fokus"), "tags = %v", idea.Tags)
}

func TestIdeasRunnerStopCancelsRunningCallAndWaits(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(ctx context.Context, _ string) (string, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return "", ctx.Err()
	})
	rig.saveParagraphs(ideas.Paragraph{Body: "Ein Gedanke mit genug Wörtern für die KI"})
	rig.waitArmed(2)
	rig.clock.Advance(10 * time.Second)
	waitForIdeas(t, func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	}, "prompt started")

	done := make(chan struct{})
	go func() {
		rig.runner.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not wait for the running call to end")
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("running call was not cancelled")
	}
	status, err := getIdeaAIStatusAt(rig.ctx, rig.clock.Now())
	require.NoError(t, err)
	assert.Equal(t, "", status.LastError)
	assert.Equal(t, 0, status.RunsToday)
}

func TestFreshIdeaBatchDropsChangedPrivateDeleted(t *testing.T) {
	ctx := setupIdeasTest(t)
	sheet, err := SaveIdeaSheet(ctx, SaveIdeaSheetData{Paragraphs: []IdeaParagraph{
		{Body: "Gedanke eins mit genug Wörtern"},
		{Body: "Gedanke zwei mit genug Wörtern"},
		{Body: "Gedanke drei mit genug Wörtern"},
	}})
	require.NoError(t, err)
	require.Len(t, sheet.Ideas, 3)
	oldPending, err := canvasstore.PendingIdeas(ctx, time.Now(), 0)
	require.NoError(t, err)
	require.Len(t, oldPending, 3)

	keptID := sheet.Ideas[0].ID
	_, err = SaveIdeaSheet(ctx, SaveIdeaSheetData{
		SheetID:      sheet.ID,
		BaseRevision: sheet.Revision,
		Paragraphs: []IdeaParagraph{
			{Body: "Gedanke eins mit genug Wörtern"},
			{Body: "Gedanke zwei geändert mit Wörtern"},
		},
	})
	require.NoError(t, err)

	fresh, err := freshIdeaBatch(ctx, time.Now(), oldPending)
	require.NoError(t, err)
	require.Len(t, fresh, 1)
	assert.Equal(t, keptID, fresh[0].ID)

	require.NoError(t, SetIdeaPrivate(ctx, keptID, true))
	fresh, err = freshIdeaBatch(ctx, time.Now(), oldPending)
	require.NoError(t, err)
	assert.Empty(t, fresh)
}

func TestIdeasRunnerStartPicksUpPendingAfterReset(t *testing.T) {
	ctx := setupIdeasTest(t)
	sheet, err := SaveIdeaSheet(ctx, SaveIdeaSheetData{Paragraphs: []IdeaParagraph{
		{Body: "Ein Gedanke mit genug Wörtern für die KI"},
	}})
	require.NoError(t, err)
	id := sheet.Ideas[0].ID
	for range ideas.MaxAttempts {
		require.NoError(t, canvasstore.MarkIdeaAIFailure(ctx, []string{id}, time.Now().Add(time.Hour)))
	}
	pending, err := canvasstore.PendingIdeas(ctx, time.Now(), 0)
	require.NoError(t, err)
	require.Empty(t, pending)

	rig := startIdeasRunnerForTest(t, ctx, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return ideaAnswerFromPrompt(t, prompt, "fokus"), nil
	})
	rig.waitCalls(1)
	waitForIdeas(t, func() bool {
		snap, err := ListIdeas(rig.ctx)
		return err == nil && len(snap.Ideas) == 1 && snap.Ideas[0].Label != ""
	}, "pending work picked up at start")
}
