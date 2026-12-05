package canvasapi

import (
	"context"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const rollupSummarizeTimeout = 45 * time.Second

// SummarizeOutcome generates an LLM-backed outcome summary for a chat session
// when a read-only ACP provider is available, returning "" if unavailable so
// callers can fall back to deterministic truncation.
func SummarizeOutcome(
	ctx context.Context,
	boardID, repoPath, sessionID string,
	msgs []canvasstore.ChatMessage,
) (string, error) {
	if len(msgs) == 0 {
		return "", nil
	}
	prompt := buildRollupSummarizePrompt(msgs)
	p, m := resolveQueueProviderAndModel(ctx, "", "")
	sumCtx, cancel := context.WithTimeout(ctx, rollupSummarizeTimeout)
	defer cancel()
	raw, err := runReadOnlyACPPrompt(sumCtx, p, m, boardID, canvasstore.CanvasAgentDiscuss, repoPath, prompt, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func buildRollupSummarizePrompt(msgs []canvasstore.ChatMessage) string {
	var b strings.Builder
	b.WriteString("Summarize the key conclusion, decisions, and next action from this discussion in 2-5 concise " +
		"sentences.\n\n")
	start := 0
	if len(msgs) > 20 {
		start = len(msgs) - 20
	}
	for _, m := range msgs[start:] {
		body := strings.TrimSpace(m.Body)
		if body == "" {
			continue
		}
		if len(body) > 1200 {
			body = body[:1200] + "..."
		}
		b.WriteString(strings.ToUpper(strings.TrimSpace(m.Role)))
		b.WriteString(": ")
		b.WriteString(body)
		b.WriteString("\n\n")
	}
	return b.String()
}
