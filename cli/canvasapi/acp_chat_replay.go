package canvasapi

import (
	"context"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Replay budget (spec R2.10): the last 30 messages, 2,000 characters per body,
// 24,000 characters in total, oldest dropped first.
const (
	replayMaxMessages   = 30
	replayMaxPerMessage = 2000
	replayMaxTotal      = 24000
)

// replayPreambleHeader opens every replayed transcript. The wording is fixed by
// the spec: it tells the agent why a transcript shows up after a session reset.
const replayPreambleHeader = "Conversation so far (restored by Fabrik after a rewind, fork or provider switch). " +
	"Continue from here."

// replayPreambleFooter closes the transcript so the typed message follows it as
// a new instruction rather than as another transcript line.
const replayPreambleFooter = "---\n\n"

// replayBodyEllipsis marks a body that the replay budget cut.
const replayBodyEllipsis = "…"

// replayLine renders one stored message as a transcript line. Only the body is
// replayed: patches, activity and attachments are not part of the conversation.
func replayLine(msg canvasstore.ChatMessage) string {
	role := strings.ToLower(strings.TrimSpace(msg.Role))
	if role == "" {
		role = "user"
	}
	return "[" + role + "] " + replayBody(msg.Body) + "\n\n"
}

// replayBody trims a body and cuts it to the per-message budget, marking the cut.
func replayBody(body string) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= replayMaxPerMessage {
		return trimmed
	}
	return string(runes[:replayMaxPerMessage-1]) + replayBodyEllipsis
}

// BuildReplayPreamble renders prior messages (oldest→newest, excluding the current user message) as
// "<header>\n\n[user] …\n\n[assistant] …\n\n---\n\n" within the budget; "" when msgs is empty.
func BuildReplayPreamble(msgs []canvasstore.ChatMessage) string {
	if len(msgs) == 0 {
		return ""
	}
	newest := msgs
	if len(newest) > replayMaxMessages {
		newest = newest[len(newest)-replayMaxMessages:]
	}
	// The newest messages win: walk backwards and keep what still fits, so the
	// oldest ones are the ones dropped.
	budget := replayMaxTotal - len(replayPreambleHeader) - len(replayPreambleFooter) - len("\n\n")
	kept := make([]string, 0, len(newest))
	for i := len(newest) - 1; i >= 0; i-- {
		if strings.TrimSpace(newest[i].Body) == "" {
			continue
		}
		line := replayLine(newest[i])
		if len(line) > budget {
			break
		}
		budget -= len(line)
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(replayMaxTotal)
	b.WriteString(replayPreambleHeader)
	b.WriteString("\n\n")
	for i := len(kept) - 1; i >= 0; i-- {
		b.WriteString(kept[i])
	}
	b.WriteString(replayPreambleFooter)
	return b.String()
}

// withReplayPreamble puts the stored transcript in front of the message the
// provider receives. The persisted user message keeps the typed text alone.
func withReplayPreamble(ctx context.Context, sessionID, currentUserMessageID, message string) string {
	preamble := replayPreamble(ctx, sessionID, currentUserMessageID)
	if preamble == "" {
		return message
	}
	return preamble + message
}

// replayPreamble reads the transcript of sessionID and renders it, leaving out
// the user message of the turn that is starting. Replay is best-effort: a read
// failure only means the turn runs without restored context.
func replayPreamble(ctx context.Context, sessionID, currentUserMessageID string) string {
	msgs, err := canvasstore.ListChatMessages(ctx, sessionID)
	if err != nil {
		log.Printf("fabrik: read chat messages for replay of %s: %v", sessionID, err)
		return ""
	}
	prior := make([]canvasstore.ChatMessage, 0, len(msgs))
	for _, msg := range msgs {
		if msg.ID == currentUserMessageID {
			continue
		}
		prior = append(prior, msg)
	}
	return BuildReplayPreamble(prior)
}
