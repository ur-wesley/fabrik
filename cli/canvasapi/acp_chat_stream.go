package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func liveEntry(ctx context.Context, sess ACPSession) (chatEntry, error) {
	if entry, ok := defaultChatStore.get(sess.ID); ok {
		entry.handle = hydrateHandle(ctx, sess, entry.handle)
		return entry, nil
	}
	prov, err := providerFor(ctx, sess.Provider, sess.Model)
	if err != nil {
		return chatEntry{}, err
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, sess.Model, scopeList(sess.ScopeJSON))
	if err != nil {
		return chatEntry{}, err
	}
	handle = hydrateHandle(ctx, sess, handle)
	entry := chatEntry{provider: prov, handle: handle}
	defaultChatStore.set(sess.ID, entry)
	return entry, nil
}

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

// StreamChatWithAttachments is like StreamChat but also handles JSON attachments. Each patch carries the turn id.
// Errors from before the turn began are returned as they are. Every error after that is a *TurnError that names
// the turn, and a send that finds the session busy returns ErrTurnInFlight, which belongs to no turn.
func StreamChatWithAttachments(
	sessionID, message, attachmentsJSON string,
	emit func(ev PatchEvent, index int, turnID string),
) (out ChatSendOut, err error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ChatSendOut{}, fmt.Errorf("fabrik: session id is required")
	}
	attachments, persistedAttJSON, err := parseAndCompactAttachments(attachmentsJSON)
	if err != nil {
		return ChatSendOut{}, err
	}
	if strings.TrimSpace(message) == "" && len(attachments) == 0 {
		return ChatSendOut{}, fmt.Errorf("fabrik: message is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return ChatSendOut{}, err
	}
	turnCtx, cancelTurn := context.WithCancel(ctx)
	activeTurn, err := defaultActiveTurns.begin(sid, cancelTurn)
	if err != nil {
		cancelTurn()
		return ChatSendOut{}, err
	}
	defer func() {
		defaultActiveTurns.end(sid, activeTurn)
		cancelTurn()
	}()
	defer func() {
		var turnErr *TurnError
		if err != nil && !errors.As(err, &turnErr) {
			err = &TurnError{TurnID: activeTurn.turnID, Err: err}
		}
	}()

	recordAndEmit := func(ev PatchEvent, index int) {
		defaultActiveTurns.appendEvent(sid, activeTurn, ev, index)
		if emit != nil {
			emit(ev, index, activeTurn.turnID)
		}
	}

	if _, aerr := appendUserMessage(
		ctx, sid, "user", message, "", "", persistedAttJSON,
	); aerr != nil {
		return ChatSendOut{}, aerr
	}
	sess = ensureSessionTitle(ctx, sess, message, attachments)

	startEv := PatchEvent{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running"}
	recordAndEmit(startEv, 0)

	entry, err := liveEntry(turnCtx, sess)
	if err != nil {
		if turnCtx.Err() != nil {
			cancelEv := PatchEvent{
				Kind:   canvasacp.EventKindActivity,
				Title:  "Cancelled",
				Status: "cancelled",
				Detail: "agent run cancelled",
			}
			recordAndEmit(cancelEv, 1)
			return ChatSendOut{Session: sess, Events: []PatchEvent{startEv, cancelEv}, Replies: []string{}}, nil
		}
		return ChatSendOut{}, err
	}
	entry.handle.ScopeContext = buildScopedContext(turnCtx, sess.BoardID, scopeList(sess.ScopeJSON))
	ch, err := sendChatToProvider(turnCtx, entry, message, attachments)
	if err != nil {
		if turnCtx.Err() != nil {
			cancelEv := PatchEvent{
				Kind:   canvasacp.EventKindActivity,
				Title:  "Cancelled",
				Status: "cancelled",
				Detail: "agent run cancelled",
			}
			recordAndEmit(cancelEv, 1)
			return ChatSendOut{Session: sess, Events: []PatchEvent{startEv, cancelEv}, Replies: []string{}}, nil
		}
		return ChatSendOut{}, err
	}
	events, activity, streamErr := drainChatEvents(turnCtx, sid, ch, startEv, recordAndEmit)
	if streamErr == nil && turnCtx.Err() == nil && !hasSubstantiveTurnOutput(events) {
		silentErrEv := PatchEvent{
			Kind:   canvasacp.EventKindError,
			Status: "error",
			Title:  "Agent produced no output",
			Detail: "Agent exited without producing a response. Check provider login, CLI configuration, or retry.",
		}
		recordAndEmit(silentErrEv, len(events))
		events = append(events, silentErrEv)
		activity = append(activity, silentErrEv)
		streamErr = fmt.Errorf("%s", silentErrEv.Detail)
	}
	replies, body, patchJSON, activityJSON := collectRepliesAndPatches(events, activity)
	hasPersistedContent := strings.TrimSpace(body) != "" ||
		strings.TrimSpace(patchJSON) != "" ||
		strings.TrimSpace(activityJSON) != ""
	if streamErr == nil || hasPersistedContent {
		if _, err := canvasstore.AppendChatMessage(ctx, sid, "assistant", body, patchJSON, activityJSON); err != nil {
			return ChatSendOut{}, err
		}
	}
	turnUsage := computeChatTurnUsage(message, body, events)
	if turnUsage.TokensIn > 0 || turnUsage.TokensOut > 0 || turnUsage.CostUSD > 0 {
		if updatedSess, tokErr := canvasstore.RecordACPSessionUsage(ctx, sid, turnUsage); tokErr == nil {
			sess = updatedSess
		}
	}
	res := ChatSendOut{Session: sess, Events: events, Replies: replies}
	if streamErr != nil {
		return res, streamErr
	}
	return res, nil
}

func hasSubstantiveTurnOutput(events []PatchEvent) bool {
	for _, ev := range events {
		if ev.Op != "" || ev.BoardDirty || len(ev.SuggestedActions) > 0 {
			return true
		}
		if strings.TrimSpace(ev.Reply) != "" || (ev.Kind == canvasacp.EventKindText && ev.Reply != "") {
			return true
		}
		switch ev.Kind {
		case canvasacp.EventKindToolStart,
			canvasacp.EventKindToolEnd,
			canvasacp.EventKindQuestion,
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
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(cp.MimeType)), "image/") || len(cp.DataBase64) > 90*1024 {
			cp.DataBase64 = ""
		}
		meta = append(meta, cp)
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return attachments, "", fmt.Errorf("fabrik: marshal attachments: %w", err)
	}
	return attachments, string(raw), nil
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

func drainChatEvents(
	ctx context.Context,
	sid string,
	ch <-chan PatchEvent,
	startEv PatchEvent,
	emit func(ev PatchEvent, index int),
) ([]PatchEvent, []PatchEvent, error) {
	events := []PatchEvent{startEv}
	activity := []PatchEvent{startEv}
	var streamErr error
	for ev := range ch {
		if psid := strings.TrimSpace(ev.ProviderSessionID); psid != "" {
			//nolint:errcheck,gosec // best-effort: session-ID tracking; stream events carry the data regardless.
			canvasstore.UpdateACPSessionProviderID(context.WithoutCancel(ctx), sid, psid)
			defaultChatStore.update(sid, func(h *SessionHandle) {
				h.ProviderSessionID = psid
			})
		}
		if emit != nil {
			emit(ev, len(events))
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
		}
		if ev.Kind != "" || ev.BoardDirty {
			prev := len(activity) - 1
			if ev.Kind == canvasacp.EventKindText && len(activity) > 0 &&
				activity[prev].Kind == canvasacp.EventKindText && !activity[prev].BoardDirty {
				activity[prev].Reply += ev.Reply
			} else {
				activity = append(activity, ev)
			}
		}
		events = append(events, ev)
	}
	return events, activity, streamErr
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

// withoutTurnID adapts a per-patch callback that does not need the turn id.
func withoutTurnID(emit func(ev PatchEvent, index int)) func(ev PatchEvent, index int, turnID string) {
	if emit == nil {
		return nil
	}
	return func(ev PatchEvent, index int, _ string) { emit(ev, index) }
}
