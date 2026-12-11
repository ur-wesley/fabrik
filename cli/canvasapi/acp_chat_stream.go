package canvasapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func liveEntry(ctx context.Context, sess ACPSession, turnID string) (chatEntry, error) {
	if entry, ok := defaultChatStore.get(sess.ID); ok {
		entry.handle = hydrateHandle(ctx, sess, entry.handle)
		entry.handle.HostTurnID = strings.TrimSpace(turnID)
		return entry, nil
	}
	prov, err := liveProviderFor(ctx, sess.Provider, sess.Model)
	if err != nil {
		return chatEntry{}, err
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(sess.ScopeJSON))
	if err != nil {
		return chatEntry{}, err
	}
	handle = hydrateHandle(ctx, sess, handle)
	handle.HostTurnID = strings.TrimSpace(turnID)
	entry := chatEntry{provider: prov, handle: handle}
	defaultChatStore.set(sess.ID, entry)
	return entry, nil
}

// liveProviderFor resolves the ACPProvider a live turn starts on. It is a
// variable so tests can script per-provider turn behaviour.
//
//nolint:gochecknoglobals // test seam for the provider a live turn starts on.
var liveProviderFor = providerFor

// SendChat sends a message synchronously without a streaming emit callback.
func SendChat(sessionID, message string) (ChatSendOut, error) {
	return StreamChat(sessionID, message, nil)
}

// StreamChat appends the user message, drains provider events invoking emit
// per event, persists the assistant message, and returns everything.
func StreamChat(sessionID, message string, emit func(ev PatchEvent, index int)) (ChatSendOut, error) {
	return StreamChatWithAttachments(sessionID, message, "", withoutTurnID(emit))
}

// appendUserMessage persists the user message that starts a turn. It is a variable so tests can make it fail.
//
//nolint:gochecknoglobals // test seam for the turn's first write.
var appendUserMessage = canvasstore.AppendChatMessageWithAttachments

// isBuildStatusThread reports whether build_status lifecycle applies.
func isBuildStatusThread(sess canvasstore.ACPSession) bool {
	kind := strings.ToLower(strings.TrimSpace(sess.ThreadKind))
	if kind == "build" || kind == "verify" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(sess.Agent), canvasstore.CanvasAgentBuild)
}

// markBuildStatus best-effort persists build_status for build/verify threads.
func markBuildStatus(ctx context.Context, sessionID, status string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	sess, err := canvasstore.GetACPSession(context.WithoutCancel(ctx), sid)
	if err != nil {
		return
	}
	if !isBuildStatusThread(sess) {
		return
	}
	if strings.TrimSpace(sess.BuildStatus) == strings.TrimSpace(status) {
		return
	}
	if _, uerr := canvasstore.UpdateACPSessionBuildStatus(context.WithoutCancel(ctx), sid, status); uerr != nil {
		log.Printf("canvasapi: mark build status %q for session %s: %v", status, sid, uerr)
	}
}

// isInteractiveEventKind reports whether an event waits on a human answer, which
// means the build thread needs input.
func isInteractiveEventKind(kind string) bool {
	return kind == canvasacp.EventKindQuestion || kind == canvasacp.EventKindPermission ||
		kind == canvasacp.EventKindConfirm
}

func markBuildStatusNeedsInput(ctx context.Context, sessionID string) {
	markBuildStatus(ctx, sessionID, "needs_input")
}

func markBuildStatusRunning(ctx context.Context, sessionID string) {
	markBuildStatus(ctx, sessionID, "running")
}

// StreamChatWithAttachments is like StreamChat but also handles JSON attachments. Each patch carries the turn id.
// Errors from before the turn began are returned as they are. Every error after that is a *TurnError that names
// the turn, and a send that finds the session busy returns ErrTurnInFlight, which belongs to no turn.
func StreamChatWithAttachments(
	sessionID, message, attachmentsJSON string,
	emit func(ev PatchEvent, index int, turnID string),
) (out ChatSendOut, err error) {
	ctx := background()
	sid, sess, attachments, persistedAttJSON, perr := prepareChatSend(sessionID, message, attachmentsJSON)
	if perr != nil {
		return ChatSendOut{}, perr
	}
	// A "Retry on X" chip prompt switches the session and re-sends the
	// previous user message on the new provider (I1); anything else passes
	// through untouched.
	retrySwitchEv := applyRetryOnSwitch(ctx, sid, &sess, &message)
	// Every human user send resets the consecutive auto-continue counter (E9).
	resetAutoContinueOnHumanSend(sid, "user")
	markBuildStatusRunning(ctx, sid)
	// A turn-level failure pauses the queue, so the drain loop stops instead of grinding through queued messages. A
	// cancelled turn, a single failed tool call and a send that found the session busy are not turn-level failures:
	// they leave the user's queue state alone, and Stop pauses explicitly when it has to.
	var turnFailed bool
	turnCtx, cancelTurn := context.WithCancel(ctx)
	activeTurn, err := defaultActiveTurns.begin(sid, cancelTurn)
	if err != nil {
		cancelTurn()
		return ChatSendOut{}, err
	}
	defer finishChatTurn(ctx, sid, activeTurn, turnCtx, cancelTurn, &turnFailed, &err)

	// seenArtifactPaths tracks store paths already upserted this turn so a path
	// revised twice in one turn bumps revision exactly once. artifactsChanged
	// marks the turn for the gui's canvas-chat-artifacts-changed event.
	seenArtifactPaths := map[string]struct{}{}
	var artifactsChanged bool
	var userMsg canvasstore.ChatMessage
	attempts := chatTurnAttempts{
		ctx: ctx, turnCtx: turnCtx, sess: sess, sid: sid, message: message,
		turnID: activeTurn.turnID, attachments: attachments,
	}
	recordAndEmit, recordAndEmitIndexed := bindTurnEmitters(turnEmitterBindings{
		ctx: ctx, sid: sid, attempts: &attempts, activeTurn: activeTurn, userMsg: &userMsg,
		emit: emit, artifacts: seenArtifactPaths, artifactsChanged: &artifactsChanged,
	})
	attempts.recordAndEmit = recordAndEmit

	userMsg, aerr := appendUserMessage(
		ctx, sid, "user", message, "", "", persistedAttJSON,
	)
	if aerr != nil {
		return ChatSendOut{}, aerr
	}
	attempts.userMsgID = userMsg.ID
	attempts.sess = ensureSessionTitle(ctx, sess, message, attachments)

	attempts.startEv = PatchEvent{
		Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running", TS: time.Now().UnixMilli(),
	}
	recordAndEmit(attempts.startEv)
	if retrySwitchEv != nil {
		recordAndEmit(*retrySwitchEv)
	}

	// The after snapshot is recorded once on exit (plus the harmless re-run in
	// finalizeChatTurn), never stacked per retry.
	defer func() {
		if attempts.endCheckpointScheduled {
			endTurnCheckpoint(ctx, sid, userMsg.ID, attempts.turnRepo)
		}
	}()
	res := attempts.run(activeTurn)
	if res.turnFailed {
		turnFailed = true
	}
	switch {
	case res.cancelled != nil:
		return *res.cancelled, nil
	case res.err != nil:
		return ChatSendOut{}, res.err
	}
	// Child subagent steps that landed after the provider stream closed still
	// belong in the turn's activity feed, ahead of any silent-error event.
	activity := mergeInjectedActivity(res.activity, activeTurn.drainInjectedActivity())
	events, activity, streamErr, silentFailed := applySilentTurnError(
		res.events, activity, res.streamErr, turnCtx, recordAndEmitIndexed)
	if silentFailed {
		turnFailed = true
	}
	return finalizeChatTurn(ctx, sid, attempts.sess, userMsg.ID, attempts.turnRepo, message,
		events, activity, streamErr, seenArtifactPaths, &artifactsChanged)
}

// turnEmitterBindings is what a turn's emitters need to stay in sync with the
// turn's state.
type turnEmitterBindings struct {
	ctx              context.Context
	emit             func(ev PatchEvent, index int, turnID string)
	attempts         *chatTurnAttempts
	activeTurn       *inFlightChatTurn
	userMsg          *canvasstore.ChatMessage
	artifacts        map[string]struct{}
	artifactsChanged *bool
	sid              string
}

// bindTurnEmitters wires the turn's emission steps. The live emitter does the
// artifact bookkeeping plus the caller's emit callback; the buffering variant
// records the event on the turn and emits it under the turn's emit lock, so one
// monotonic index sequence covers the provider stream and injected subagent
// events. The index is allocated there, never by the caller.
func bindTurnEmitters(
	b turnEmitterBindings,
) (record func(ev PatchEvent), recordIndexed func(ev PatchEvent, index int)) {
	b.activeTurn.setEmitter(func(ev PatchEvent, index int) {
		if ev.Artifact != nil {
			noteTurnArtifact(b.ctx, b.sid, b.userMsg.ID, b.attempts.turnRepo, b.artifacts, ev.Artifact,
				b.artifactsChanged)
		}
		if b.emit != nil {
			b.emit(ev, index, b.activeTurn.turnID)
		}
	})
	record = func(ev PatchEvent) {
		b.activeTurn.emitRecorded(defaultActiveTurns, b.sid, ev)
	}
	// recordIndexed adapts record for the turn-shaping helpers that still take an
	// index hint; the hint is not authoritative.
	recordIndexed = func(ev PatchEvent, _ int) { record(ev) }
	return record, recordIndexed
}

// chatTurnAttempts is the state one streamed send needs across its retry loop.
type chatTurnAttempts struct {
	ctx           context.Context
	turnCtx       context.Context
	recordAndEmit func(ev PatchEvent)
	sid           string
	message       string
	userMsgID     string
	turnID        string
	turnRepo      string
	attachments   []canvasacp.Attachment
	startEv       PatchEvent
	sess          canvasstore.ACPSession
	// endCheckpointScheduled guards the deferred after snapshot so a stale retry
	// never stacks snapshots.
	endCheckpointScheduled bool
}

// chatTurnOutcome is what one send's attempt loop produced.
type chatTurnOutcome struct {
	cancelled  *ChatSendOut
	err        error
	streamErr  error
	events     []PatchEvent
	activity   []PatchEvent
	turnFailed bool
}

// run starts provider turns until one completes. A stale native provider session
// (E12) clears the binding and retries ONCE with transcript replay instead of
// failing the turn. A failoverable error (rate limit, exhausted quota, auth
// failure, crashed CLI) with no substantive output continues the turn on the
// next FailoverChain target instead of failing it; retries are capped by the
// chain length because every attempt marks its target tried.
func (a *chatTurnAttempts) run(activeTurn *inFlightChatTurn) chatTurnOutcome {
	var res chatTurnOutcome
	cfg := subagentConfig(a.ctx)
	autoFailover := cfg.ACP.AutoFailover
	tried := map[string]bool{}
	triedOrder := []string{failoverTargetName(a.sess.Provider, a.sess.Model)}
	var switchActivity []PatchEvent
	staleRetried := false
	firstAttempt := true
	for {
		// The before snapshot is captured only on the first attempt: a stale
		// retry or a failover must not overwrite it.
		turnRepo, ch, cancelledOut, terr := startProviderTurn(
			a.ctx, a.turnCtx, a.sess, a.sid, a.userMsgID, a.message, a.attachments, a.startEv,
			a.recordAndEmit, a.turnID, firstAttempt,
		)
		a.turnRepo = turnRepo
		firstAttempt = false
		if cancelledOut != nil {
			res.cancelled = cancelledOut
			return res
		}
		if terr != nil {
			if !staleRetried && a.retryStale(terr) {
				staleRetried = true
				continue
			}
			if failoverEligible(terr, nil, autoFailover) {
				if continued, switchErr := a.failover(terr, nil, cfg, tried, &triedOrder, &switchActivity); continued {
					continue
				} else {
					res.turnFailed = true
					res.err = failoverExhaustedError(triedOrder, failoverCause(terr, switchErr))
					return res
				}
			}
			// The turn never reached the provider: no events will ever arrive, which is a turn-level failure.
			res.turnFailed = true
			res.err = terr
			return res
		}
		// Checkpoints are best-effort and never fail or alter the turn. They use ctx rather than turnCtx so a
		// cancelled turn still records its after snapshot. The caller's defer runs once on exit.
		a.endCheckpointScheduled = true
		events, activity, turnLevelErr, streamErr := drainChatEvents(
			a.turnCtx, a.sid, ch, a.startEv,
			func(ev PatchEvent, _ int) { a.recordAndEmit(ev) },
			activeTurn.drainInjectedActivity,
		)
		res.events, res.activity, res.streamErr, res.turnFailed = events, activity, streamErr, turnLevelErr
		if !staleRetried && staleStreamRetryable(a.sess, streamErr, events) && a.resetStaleSession() {
			staleRetried = true
			continue
		}
		if streamErr != nil && failoverEligible(streamErr, events, autoFailover) {
			if continued, switchErr := a.failover(streamErr, events, cfg, tried, &triedOrder, &switchActivity); continued {
				continue
			} else {
				res.turnFailed = true
				res.err = failoverExhaustedError(triedOrder, failoverCause(streamErr, switchErr))
				return res
			}
		}
		if streamErr != nil {
			a.attachFailoverRetryActions(&res.events, streamErr, cfg,
				failoverTargetName(a.sess.Provider, a.sess.Model), tried)
		}
		res.activity = mergeFailoverActivity(res.activity, switchActivity)
		return res
	}
}

// retryStale drops a stale provider-session binding so the turn replays its
// transcript on a fresh native session.
func (a *chatTurnAttempts) retryStale(err error) bool {
	if a.sess.ProviderSessionID == "" || !isStaleProviderSessionError(err) {
		return false
	}
	return a.resetStaleSession()
}

// resetStaleSession clears the provider session binding and marks the turn for
// transcript replay. A failed reset leaves the turn on its current session.
func (a *chatTurnAttempts) resetStaleSession() bool {
	if resetProviderSession(a.ctx, a.sess) != nil {
		return false
	}
	a.sess.ProviderSessionID = ""
	a.sess.ReplayPending = true
	return true
}

// staleStreamRetryable reports whether a stream error is a stale-session error on
// a turn that produced no substantive output, so a replay can heal it.
func staleStreamRetryable(sess canvasstore.ACPSession, streamErr error, events []PatchEvent) bool {
	if sess.ProviderSessionID == "" || !isStaleProviderSessionError(streamErr) {
		return false
	}
	return !hasNonErrorSubstantiveOutput(events)
}

// isStaleProviderSessionError reports whether err looks like an expired native
// provider session that a clear-and-replay retry can heal. It delegates to the
// turn-error classifier so the patterns live in one place (turn_errors.go).
func isStaleProviderSessionError(err error) bool {
	return classifyTurnError(err) == TurnErrStale
}

// hasNonErrorSubstantiveOutput reports whether events carry anything beyond
// error events: a turn that only produced errors delivered zero substantive
// output and may retry on a stale session.
func hasNonErrorSubstantiveOutput(events []PatchEvent) bool {
	for _, ev := range events {
		if ev.Kind == canvasacp.EventKindError {
			continue
		}
		if hasSubstantiveTurnOutput([]PatchEvent{ev}) {
			return true
		}
	}
	return false
}

// prepareChatSend validates a send's inputs and loads the session it targets.
func prepareChatSend(
	sessionID, message, attachmentsJSON string,
) (sid string, sess ACPSession, attachments []canvasacp.Attachment, persistedAttJSON string, err error) {
	sid = strings.TrimSpace(sessionID)
	if sid == "" {
		return "", ACPSession{}, nil, "", fmt.Errorf("fabrik: session id is required")
	}
	attachments, persistedAttJSON, err = parseAndCompactAttachments(attachmentsJSON)
	if err != nil {
		return "", ACPSession{}, nil, "", err
	}
	if strings.TrimSpace(message) == "" && len(attachments) == 0 {
		return "", ACPSession{}, nil, "", fmt.Errorf("fabrik: message is required")
	}
	sess, err = canvasstore.GetACPSession(background(), sid)
	if err != nil {
		return "", ACPSession{}, nil, "", err
	}
	return sid, sess, attachments, persistedAttJSON, nil
}

// finishChatTurn runs a turn's deferred clean-up: wrap the returning error in a
// TurnError, pause the queue after a turn-level failure, and release the active
// turn. The order matches the defers it replaces (LIFO).
func finishChatTurn(
	ctx context.Context,
	sid string,
	activeTurn *inFlightChatTurn,
	turnCtx context.Context,
	cancelTurn context.CancelFunc,
	turnFailed *bool,
	err *error,
) {
	var turnErr *TurnError
	if *err != nil && !errors.As(*err, &turnErr) {
		code := string(classifyTurnError(*err))
		if code == string(TurnErrUnknown) {
			code = ""
		}
		*err = &TurnError{TurnID: activeTurn.turnID, Err: *err, Code: code}
	}
	if *turnFailed && turnCtx.Err() == nil {
		pauseQueueAfterFailedTurn(ctx, sid)
	}
	settleBuildThreadStatus(ctx, sid, turnCtx, *turnFailed, *err)
	defaultActiveTurns.end(sid, activeTurn)
	cancelTurn()
}

// settleBuildThreadStatus moves a build/verify thread to its terminal build
// status: failed on a turn error or cancel, else verified for verify threads and
// review for build threads. Non-build threads and cancelled turns are left alone.
func settleBuildThreadStatus(ctx context.Context, sid string, turnCtx context.Context, turnFailed bool, turnErr error) {
	if turnCtx.Err() != nil {
		if turnFailed || turnErr != nil {
			markBuildStatus(ctx, sid, "failed")
		}
		return
	}
	if turnFailed || turnErr != nil {
		markBuildStatus(ctx, sid, "failed")
		return
	}
	sess, gerr := canvasstore.GetACPSession(context.WithoutCancel(ctx), sid)
	if gerr != nil || !isBuildStatusThread(sess) {
		return
	}
	if strings.EqualFold(strings.TrimSpace(sess.ThreadKind), "verify") {
		markBuildStatus(ctx, sid, "verified")
		return
	}
	markBuildStatus(ctx, sid, "review")
}

// startProviderTurn resolves the provider entry, records the checkpoint baseline
// and starts streaming. A cancelled turn returns a non-nil cancelledOut.
// captureBefore guards the before snapshot so a stale retry never overwrites it;
// the after snapshot is owned by the caller's once-guarded defer + finalize.
func startProviderTurn(
	ctx, turnCtx context.Context,
	sess ACPSession,
	sid, userMsgID, message string,
	attachments []canvasacp.Attachment,
	startEv PatchEvent,
	recordAndEmit func(ev PatchEvent),
	turnID string,
	captureBefore bool,
) (turnRepo string, ch <-chan PatchEvent, cancelledOut *ChatSendOut, err error) {
	entry, lerr := liveEntry(turnCtx, sess, turnID)
	if lerr != nil {
		if out, cancelled := abortCancelledTurn(turnCtx, sess, startEv,
			func(ev PatchEvent, _ int) { recordAndEmit(ev) }); cancelled {
			return "", nil, &out, nil
		}
		return "", nil, nil, lerr
	}
	entry.handle.ScopeContext = buildScopedContext(turnCtx, sess.BoardID, scopeList(sess.ScopeJSON))
	turnRepo = strings.TrimSpace(entry.handle.RepoPath)
	// The before snapshot must be taken before the provider can write any file.
	if captureBefore {
		beginTurnCheckpoint(ctx, sid, userMsgID, turnRepo)
	}
	// A rewind, fork or provider switch reset the provider session, so the
	// provider-bound message carries the stored transcript. Only the provider
	// sees it: the persisted user message stays as typed.
	providerMessage := message
	if sess.ReplayPending {
		providerMessage = withReplayPreamble(ctx, sid, userMsgID, message)
	}
	ch, serr := sendChatToProvider(turnCtx, entry, providerMessage, attachments)
	if serr != nil {
		if out, cancelled := abortCancelledTurn(turnCtx, sess, startEv,
			func(ev PatchEvent, _ int) { recordAndEmit(ev) }); cancelled {
			return turnRepo, nil, &out, nil
		}
		return turnRepo, nil, nil, serr
	}
	return turnRepo, ch, nil, nil
}

// finalizeChatTurn persists the assistant message, backfills artifacts, records
// usage and returns the turn's result.
func finalizeChatTurn(
	ctx context.Context,
	sid string,
	sess ACPSession,
	userMsgID, turnRepo, message string,
	events, activity []PatchEvent,
	streamErr error,
	seenArtifactPaths map[string]struct{},
	artifactsChanged *bool,
) (ChatSendOut, error) {
	replies, body, patchJSON, activityJSON := collectRepliesAndPatches(events, activity)
	if streamErr == nil || hasPersistedTurnContent(body, patchJSON, activityJSON) {
		if _, aerr := canvasstore.AppendChatMessage(ctx, sid, "assistant", body, patchJSON, activityJSON); aerr != nil {
			return ChatSendOut{}, aerr
		}
	}
	// Checkpoint fallback: providers that wrote plan/doc/media files via shell
	// (never emitting ev.Artifact) still land as artifacts. The finalize runs
	// here so the turn's after snapshot exists before the diff is read; the
	// deferred endTurnCheckpoint re-runs harmlessly.
	endTurnCheckpoint(ctx, sid, userMsgID, turnRepo)
	backfillTurnArtifacts(ctx, sid, userMsgID, turnRepo, seenArtifactPaths, artifactsChanged)
	sess = persistChatTurnUsage(ctx, sid, sess, message, body, events)
	res := ChatSendOut{Session: sess, Events: events, Replies: replies, ArtifactsChanged: *artifactsChanged}
	if streamErr != nil {
		return res, streamErr
	}
	// The turn ran without error, so the transcript is delivered and the next turn must not repeat it.
	return clearReplayPending(ctx, sid, sess, res), nil
}

// chatAgentSlug maps a session agent label to an agent slug for attribution.
func chatAgentSlug(agent string) string {
	a := strings.TrimSpace(agent)
	if strings.HasPrefix(strings.ToLower(a), "agent:") {
		return strings.TrimSpace(a[len("agent:"):])
	}
	return a
}

// persistChatTurnUsage records the turn's token and cost usage on the session.
func persistChatTurnUsage(
	ctx context.Context,
	sid string,
	sess ACPSession,
	message, body string,
	events []PatchEvent,
) ACPSession {
	turnUsage := computeChatTurnUsage(message, body, events)
	if turnUsage.TokensIn <= 0 && turnUsage.TokensOut <= 0 && turnUsage.CostUSD <= 0 {
		return sess
	}
	// Per-turn delta event feeds the usage insights time-series. Best-effort.
	if err := canvasstore.RecordTokenUsageEvent(ctx, canvasstore.TokenUsageEvent{
		Provider:       sess.Provider,
		Model:          sess.Model,
		Source:         canvasstore.TokenUsageSourceChat,
		SessionID:      sid,
		TokensIn:       turnUsage.TokensIn,
		TokensOut:      turnUsage.TokensOut,
		CacheRead:      turnUsage.CacheReadTokens,
		CacheWrite:     turnUsage.CacheWriteTokens,
		CostUSD:        turnUsage.CostUSD,
		AgentProfileID: chatAgentSlug(sess.Agent),
		RepoPath:       sess.WorktreePath,
	}); err != nil {
		log.Printf("usage insights: record chat turn usage failed: %v", err)
	}
	if updated, err := canvasstore.RecordACPSessionUsage(ctx, sid, turnUsage); err == nil {
		return updated
	}
	return sess
}

// abortCancelledTurn reports the cancelled-turn result when turnCtx is already
// cancelled, so a send that aborted before streaming still names its turn.
func abortCancelledTurn(
	turnCtx context.Context,
	sess ACPSession,
	startEv PatchEvent,
	recordAndEmit func(ev PatchEvent, index int),
) (ChatSendOut, bool) {
	if turnCtx.Err() == nil {
		return ChatSendOut{}, false
	}
	cancelEv := PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Title:  "Cancelled",
		Status: "cancelled",
		Detail: "agent run cancelled",
		TS:     time.Now().UnixMilli(),
	}
	recordAndEmit(cancelEv, 1)
	return ChatSendOut{Session: sess, Events: []PatchEvent{startEv, cancelEv}, Replies: []string{}}, true
}

// applySilentTurnError records the synthetic error event for a turn that ended
// without producing any substantive output, returning the updated streams.
func applySilentTurnError(
	events, activity []PatchEvent,
	streamErr error,
	turnCtx context.Context,
	recordAndEmit func(ev PatchEvent, index int),
) ([]PatchEvent, []PatchEvent, error, bool) {
	if streamErr != nil || turnCtx.Err() != nil || hasSubstantiveTurnOutput(events) {
		return events, activity, streamErr, false
	}
	silentErrEv := PatchEvent{
		Kind:   canvasacp.EventKindError,
		Status: "error",
		Title:  "Agent produced no output",
		Detail: "Agent exited without producing a response. Check provider login, CLI configuration, or retry.",
		TS:     time.Now().UnixMilli(),
	}
	recordAndEmit(silentErrEv, len(events))
	return append(events, silentErrEv), append(activity, silentErrEv), fmt.Errorf("%s", silentErrEv.Detail), true
}

// hasPersistedTurnContent reports whether a turn produced anything worth
// persisting as an assistant message.
func hasPersistedTurnContent(body, patchJSON, activityJSON string) bool {
	return strings.TrimSpace(body) != "" ||
		strings.TrimSpace(patchJSON) != "" ||
		strings.TrimSpace(activityJSON) != ""
}

// clearReplayPending clears the session's replay flag after a successful turn
// so the next turn does not repeat the transcript.
func clearReplayPending(ctx context.Context, sid string, sess ACPSession, res ChatSendOut) ChatSendOut {
	if !sess.ReplayPending {
		return res
	}
	if ferr := canvasstore.SetACPSessionReplayPending(ctx, sid, false); ferr != nil {
		log.Printf("fabrik: clear replay flag of session %s: %v", sid, ferr)
		return res
	}
	sess.ReplayPending = false
	res.Session = sess
	return res
}

// hasSubstantiveTurnOutput reports whether the turn delivered anything to the
// user or the board. Tool start/end events do not count on their own: a
// provider that runs read-only tools and then exits without a reply produced no
// output, so a tool-only turn must stay visible to applySilentTurnError.
func hasSubstantiveTurnOutput(events []PatchEvent) bool {
	for _, ev := range events {
		if ev.Op != "" || ev.BoardDirty || len(ev.SuggestedActions) > 0 {
			return true
		}
		if strings.TrimSpace(ev.Reply) != "" || (ev.Kind == canvasacp.EventKindText && ev.Reply != "") {
			return true
		}
		switch ev.Kind {
		case canvasacp.EventKindQuestion,
			canvasacp.EventKindPermission,
			canvasacp.EventKindConfirm,
			canvasacp.EventKindError,
			canvasacp.EventKindThinking:
			return true
		case canvasacp.EventKindActivity:
			if strings.EqualFold(strings.TrimSpace(ev.Status), "cancelled") {
				return true
			}
		}
	}
	return false
}

func parseAndCompactAttachments(attachmentsJSON string) ([]canvasacp.Attachment, string, error) {
	if strings.TrimSpace(attachmentsJSON) == "" {
		return nil, "", nil
	}
	var attachments []canvasacp.Attachment
	if err := json.Unmarshal([]byte(attachmentsJSON), &attachments); err != nil {
		return nil, "", fmt.Errorf("fabrik: invalid attachments JSON: %w", err)
	}
	if len(attachments) == 0 {
		return attachments, "", nil
	}
	meta := make([]canvasacp.Attachment, 0, len(attachments))
	for _, att := range attachments {
		cp := att
		cp.TextContent = ""
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cp.MimeType)), "image/") {
			cp.DataBase64 = ""
		} else if len(cp.DataBase64) > maxCompactImageBytes {
			if thumbB64, thumbMime, ok := thumbnailImageBase64(cp.DataBase64); ok {
				cp.DataBase64 = thumbB64
				cp.MimeType = thumbMime
			} else {
				cp.DataBase64 = ""
			}
		}
		meta = append(meta, cp)
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return attachments, "", fmt.Errorf("fabrik: marshal attachments: %w", err)
	}
	return attachments, string(raw), nil
}

// maxCompactImageBytes caps persisted inline image data. Larger images keep a
// small downscaled JPEG thumbnail so the chat bubble can still render a
// preview after reload.
const maxCompactImageBytes = 90 * 1024

// thumbnailImageBase64 decodes a base64 image and re-encodes a small JPEG
// thumbnail (max 320px, then 160px fallback). It returns the thumbnail base64,
// its mime type and true on success.
func thumbnailImageBase64(dataB64 string) (string, string, bool) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(dataB64))
	if err != nil || len(raw) == 0 {
		return "", "", false
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", "", false
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return "", "", false
	}
	for _, maxDim := range []int{320, 160} {
		scaled := downscaleImage(img, bounds, w, h, maxDim)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: 72}); err != nil {
			continue
		}
		if buf.Len() == 0 || buf.Len() > maxCompactImageBytes {
			continue
		}
		return base64.StdEncoding.EncodeToString(buf.Bytes()), "image/jpeg", true
	}
	return "", "", false
}

// downscaleImage fits src inside maxDim using nearest-neighbor sampling.
func downscaleImage(img image.Image, bounds image.Rectangle, w, h, maxDim int) image.Image {
	maxSide := w
	if h > maxSide {
		maxSide = h
	}
	if maxSide <= maxDim {
		return img
	}
	scale := float64(maxDim) / float64(maxSide)
	dw := int(float64(w) * scale)
	if dw < 1 {
		dw = 1
	}
	dh := int(float64(h) * scale)
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := bounds.Min.Y + int(float64(y)/scale)
		if sy > bounds.Max.Y-1 {
			sy = bounds.Max.Y - 1
		}
		for x := 0; x < dw; x++ {
			sx := bounds.Min.X + int(float64(x)/scale)
			if sx > bounds.Max.X-1 {
				sx = bounds.Max.X - 1
			}
			dst.Set(x, y, img.At(sx, sy))
		}
	}
	return dst
}

func ensureSessionTitle(
	ctx context.Context,
	sess ACPSession,
	message string,
	attachments []canvasacp.Attachment,
) ACPSession {
	if strings.TrimSpace(sess.Title) != "" {
		return sess
	}
	titleSeed := message
	if strings.TrimSpace(titleSeed) == "" && len(attachments) > 0 {
		titleSeed = attachments[0].Name
	}
	derived := deriveChatTitle(titleSeed)
	if derived == "" {
		return sess
	}
	if updated, err := canvasstore.RenameACPSession(ctx, sess.ID, derived); err == nil {
		sess = updated
	}
	promptSeed := strings.TrimSpace(message)
	if promptSeed == "" {
		promptSeed = strings.TrimSpace(titleSeed)
	}
	maybeGenerateTitleAsync(ctx, sess.ID, promptSeed, derived)
	return sess
}

func sendChatToProvider(
	ctx context.Context,
	entry chatEntry,
	message string,
	attachments []canvasacp.Attachment,
) (<-chan PatchEvent, error) {
	if len(attachments) > 0 {
		if ap, ok := entry.provider.(canvasacp.AttachmentProvider); ok {
			return ap.SendWithAttachments(ctx, entry.handle, message, attachments)
		}
	}
	return entry.provider.Send(ctx, entry.handle, message)
}

const (
	maxDrainEvents    = 2000
	maxActivityEvents = 500
)

// drainChatEvents drains a provider stream into the turn's event and activity
// feeds. drainInjected, when given, yields synthetic child subagent events that
// arrived since the last call; they are folded into the activity feed ahead of
// the provider event being handled, so a subagent's steps land in the exact
// order they happened, between tool_start(subagent_run) and its tool_end. The
// feed is drained once more when the stream ends.
func drainChatEvents(
	ctx context.Context,
	sid string,
	ch <-chan PatchEvent,
	startEv PatchEvent,
	emit func(ev PatchEvent, index int),
	drainInjected ...func() []PatchEvent,
) (events []PatchEvent, activity []PatchEvent, turnLevelErr bool, err error) {
	events = []PatchEvent{startEv}
	activity = []PatchEvent{startEv}
	var streamErr error
	emittedCount := 1
	pullInjected := func() {
		for _, drain := range drainInjected {
			if drain == nil {
				continue
			}
			activity = mergeInjectedActivity(activity, drain())
		}
	}
	for ev := range ch {
		pullInjected()
		if ev.TS == 0 {
			ev.TS = time.Now().UnixMilli()
		}
		if psid := strings.TrimSpace(ev.ProviderSessionID); psid != "" {
			//nolint:errcheck,gosec // best-effort: session-ID tracking; stream events carry the data regardless.
			canvasstore.UpdateACPSessionProviderID(context.WithoutCancel(ctx), sid, psid)
			defaultChatStore.update(sid, func(h *SessionHandle) {
				h.ProviderSessionID = psid
			})
		}
		if emit != nil {
			emit(ev, emittedCount)
		}
		emittedCount++
		if isInteractiveEventKind(ev.Kind) {
			markBuildStatusNeedsInput(ctx, sid)
		}
		if ev.Kind == canvasacp.EventKindError && streamErr == nil {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = strings.TrimSpace(ev.Title)
			}
			if detail == "" {
				detail = "agent run failed"
			}
			streamErr = fmt.Errorf("%s", detail)
			// Only an error that belongs to the whole turn pauses the queue. An error event that names its tool is one
			// failed tool call inside a turn that carries on.
			turnLevelErr = strings.TrimSpace(ev.Tool) == ""
		}
		// Focus and session markers are ephemeral live status: emitted and kept in the turn buffer, but never persisted.
		if ev.Kind != canvasacp.EventKindFocus && ev.Kind != canvasacp.EventKindSession && (ev.Kind != "" || ev.BoardDirty) {
			activity = appendActivityEvent(activity, ev)
		}
		if len(events) >= maxDrainEvents {
			copy(events, events[1:])
			events[len(events)-1] = ev
		} else {
			events = append(events, ev)
		}
	}
	pullInjected()
	return events, activity, turnLevelErr, streamErr
}

// mergeInjectedActivity folds synthetic child-subagent events into the turn's
// activity feed in arrival order. Session and focus markers are ephemeral live
// status: they reach the live turn but are never persisted.
func mergeInjectedActivity(activity []PatchEvent, injected []PatchEvent) []PatchEvent {
	for _, ev := range injected {
		if ev.Kind == canvasacp.EventKindSession || ev.Kind == canvasacp.EventKindFocus {
			continue
		}
		activity = appendActivityEvent(activity, ev)
	}
	return activity
}

// appendActivityEvent merges a streamed event into the activity feed, folding
// consecutive text replies and capping the feed size.
func appendActivityEvent(activity []PatchEvent, ev PatchEvent) []PatchEvent {
	if ev.Kind == canvasacp.EventKindTodos {
		// Keep only the latest todo snapshot per turn: a turn can emit many
		// todos updates, and persisting them all bloats activity_json in
		// SQLite without helping reload hydration (which only needs the last).
		kept := make([]PatchEvent, 0, len(activity)+1)
		for _, a := range activity {
			if a.Kind == canvasacp.EventKindTodos {
				continue
			}
			kept = append(kept, a)
		}
		activity = kept
	}
	prev := len(activity) - 1
	if ev.Kind == canvasacp.EventKindText && len(activity) > 0 &&
		activity[prev].Kind == canvasacp.EventKindText && !activity[prev].BoardDirty {
		activity[prev].Reply += ev.Reply
		return activity
	}
	if len(activity) >= maxActivityEvents {
		copy(activity, activity[1:])
		activity[len(activity)-1] = ev
		return activity
	}
	return append(activity, ev)
}

func collectRepliesAndPatches(events, activity []PatchEvent) (replies []string, body, patchJSON, activityJSON string) {
	var bodyBuf strings.Builder
	var prevWasText bool
	var patches []PatchEvent
	for _, ev := range events {
		if ev.Kind == canvasacp.EventKindText && ev.Reply != "" {
			if bodyBuf.Len() > 0 && !prevWasText {
				bodyBuf.WriteByte('\n')
			}
			bodyBuf.WriteString(ev.Reply)
			prevWasText = true
			if strings.TrimSpace(ev.Reply) != "" {
				replies = append(replies, ev.Reply)
			}
		} else if strings.TrimSpace(ev.Reply) != "" {
			if bodyBuf.Len() > 0 {
				bodyBuf.WriteByte('\n')
			}
			bodyBuf.WriteString(ev.Reply)
			prevWasText = false
			replies = append(replies, ev.Reply)
		}
		if ev.Op != "" {
			patches = append(patches, ev)
		}
	}
	if len(patches) > 0 {
		if raw, err := json.Marshal(patches); err == nil {
			patchJSON = string(raw)
		}
	}
	if len(activity) > 0 {
		if raw, err := json.Marshal(activity); err == nil {
			activityJSON = string(raw)
		}
	}
	if replies == nil {
		replies = []string{}
	}
	return replies, bodyBuf.String(), patchJSON, activityJSON
}

// pauseQueueAfterFailedTurn pauses a session's queue after a turn-level failure, but only when messages are waiting: an
// empty queue has nothing to hold back. The caller decides what counts as turn-level, see StreamChatWithAttachments.
func pauseQueueAfterFailedTurn(ctx context.Context, sid string) {
	if err := pauseQueueIfNonEmpty(ctx, sid); err != nil {
		// Best effort: the turn's own error is what the caller needs to see, but the missed pause is logged so a
		// queue that keeps draining after a failed turn is diagnosable.
		log.Printf("canvas chat: pause queue after failed turn session=%s: %v", sid, err)
	}
}

// withoutTurnID adapts a per-patch callback that does not need the turn id.
func withoutTurnID(emit func(ev PatchEvent, index int)) func(ev PatchEvent, index int, turnID string) {
	if emit == nil {
		return nil
	}
	return func(ev PatchEvent, index int, _ string) { emit(ev, index) }
}
