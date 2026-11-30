package canvasapi

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	maxDerivedChatTitleRunes = 52
	maxAutoChatTitleRunes    = 52
)

// titlePromptFor builds the LLM prompt for an auto chat title.
func titlePromptFor(message string) string {
	trimmed := strings.TrimSpace(message)
	if utf8.RuneCountInString(trimmed) > 500 {
		runes := []rune(trimmed)
		trimmed = strings.TrimSpace(string(runes[:500])) + "…"
	}
	return "Generate a concise chat title for this conversation start.\n" +
		"Rules: 3-6 words, Title Case, max 50 characters, single line, no quotes, no trailing period.\n" +
		"Reply with only the title, nothing else.\n\nConversation start:\n" + trimmed
}

// sanitizeTitle cleans a raw LLM title and caps it cleanly at a word boundary.
func sanitizeTitle(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.TrimSpace(s)
	for len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		paired := (first == '"' && last == '"') ||
			(first == '\'' && last == '\'') ||
			(first == '`' && last == '`')
		if paired {
			s = strings.TrimSpace(s[1 : len(s)-1])
			continue
		}
		break
	}
	s = strings.Trim(s, "\"'`“”‘’«»")
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ".!…")
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxAutoChatTitleRunes {
		return s
	}
	runes := []rune(s)
	cut := maxAutoChatTitleRunes
	for i := maxAutoChatTitleRunes; i > maxAutoChatTitleRunes/2; i-- {
		if runes[i] == ' ' {
			cut = i
			break
		}
	}
	out := strings.TrimSpace(string(runes[:cut]))
	out = strings.TrimRight(out, ".!…")
	return strings.TrimSpace(out)
}

// resolveTitleModel picks the model for LLM auto titles.
func resolveTitleModel(cfg canvasstore.CanvasConfig, provider, sessionModel string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(provider))
	pc, ok := cfg.ACP.Providers[key]
	if !ok || !pc.TitleEnabled {
		return "", false
	}
	if tm := strings.TrimSpace(pc.TitleModel); tm != "" && pc.IsModelEnabled(tm) {
		return tm, true
	}
	if sm := strings.TrimSpace(sessionModel); sm != "" {
		return sm, true
	}
	if dm := strings.TrimSpace(pc.DefaultModel); dm != "" && pc.IsModelEnabled(dm) {
		return dm, true
	}
	defKey := strings.ToLower(strings.TrimSpace(cfg.ACP.DefaultProvider))
	if defKey != "" && defKey != key {
		if defPC, ok := cfg.ACP.Providers[defKey]; ok {
			if dm := strings.TrimSpace(defPC.DefaultModel); dm != "" && defPC.IsModelEnabled(dm) {
				return dm, true
			}
		}
	}
	return "", false
}

// GenerateTitle runs one synchronous LLM title generation for a session and
// persists it when valid, skipping silently when disabled or renamed since.
func GenerateTitle(sessionID, userMessage, heuristicTitle string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", fmt.Errorf("fabrik: session id is required")
	}
	ctx, cancel := context.WithTimeout(background(), 30*time.Second)
	defer cancel()
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return "", err
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=config-load: %v", sid, sess.Provider, sess.Model, err)
		return "", nil
	}
	heuristic := strings.TrimSpace(heuristicTitle)
	if heuristic == "" {
		heuristic = strings.TrimSpace(sess.Title)
	}
	model, ok := resolveTitleModel(cfg, sess.Provider, sess.Model)
	if !ok || strings.TrimSpace(model) == "" {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=disabled-or-unresolved", sid, sess.Provider, sess.Model)
		return "", nil
	}
	if strings.TrimSpace(userMessage) == "" {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=empty-prompt", sid, sess.Provider, model)
		return "", nil
	}
	log.Printf("canvas title: start session=%s provider=%s model=%s", sid, sess.Provider, model)
	prov, err := providerFor(sess.Provider, model)
	if err != nil {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=provider: %v", sid, sess.Provider, model, err)
		return "", nil
	}
	handle, err := prov.StartSession(ctx, sess.BoardID, model, nil)
	if err != nil {
		log.Printf("canvas title: fail session=%s provider=%s model=%s stage=start: %v", sid, sess.Provider, model, err)
		return "", nil
	}
	ch, err := prov.Send(ctx, handle, titlePromptFor(userMessage))
	if err != nil {
		log.Printf("canvas title: fail session=%s provider=%s model=%s stage=send: %v", sid, sess.Provider, model, err)
		return "", nil
	}
	var sb strings.Builder
	for ev := range ch {
		if strings.TrimSpace(ev.Reply) == "" || ev.Op != "" {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString(" ")
		}
		sb.WriteString(strings.TrimSpace(ev.Reply))
	}
	_ = prov.Cancel(handle)
	cleaned := sanitizeTitle(sb.String())
	if cleaned == "" || cleaned == heuristic {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=empty-or-unchanged", sid, sess.Provider, model)
		return "", nil
	}
	cur, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		log.Printf("canvas title: fail session=%s provider=%s model=%s stage=re-read: %v", sid, sess.Provider, model, err)
		return "", nil
	}
	curTitle := strings.TrimSpace(cur.Title)
	if curTitle != "" && curTitle != heuristic {
		log.Printf("canvas title: skip session=%s provider=%s model=%s reason=renamed-since", sid, sess.Provider, model)
		return "", nil
	}
	if _, err := canvasstore.RenameACPSession(ctx, sid, cleaned); err != nil {
		log.Printf("canvas title: fail session=%s provider=%s model=%s stage=persist: %v", sid, sess.Provider, model, err)
		return "", nil
	}
	log.Printf("canvas title: ok session=%s provider=%s model=%s", sid, sess.Provider, model)
	return cleaned, nil
}

// maybeGenerateTitleAsync refreshes the thread title asynchronously.
func maybeGenerateTitleAsync(sessionID, userMessage, heuristic string) {
	sid := strings.TrimSpace(sessionID)
	prompt := strings.TrimSpace(userMessage)
	heuristic = strings.TrimSpace(heuristic)
	if sid == "" || prompt == "" || heuristic == "" {
		return
	}
	go func() {
		defer func() {
			_ = recover()
		}()
		_, _ = GenerateTitle(sid, prompt, heuristic)
	}()
}

// deriveChatTitle builds a clean single-line thread title from the first user prompt.
func deriveChatTitle(message string) string {
	lines := strings.Split(strings.TrimSpace(message), "\n")
	parts := make([]string, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		line = strings.TrimLeft(line, "#>*")
		if strings.HasPrefix(line, "- ") {
			line = strings.TrimPrefix(line, "- ")
		}
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	collapsed := strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	if collapsed == "" {
		return ""
	}
	for strings.HasPrefix(collapsed, "@") {
		idx := strings.IndexByte(collapsed, ' ')
		if idx == -1 {
			break
		}
		rest := strings.TrimSpace(collapsed[idx+1:])
		if rest == "" {
			break
		}
		collapsed = rest
	}
	if utf8.RuneCountInString(collapsed) <= maxDerivedChatTitleRunes {
		return collapsed
	}
	runes := []rune(collapsed)
	cut := maxDerivedChatTitleRunes
	for i := maxDerivedChatTitleRunes; i > maxDerivedChatTitleRunes/2; i-- {
		if runes[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimSpace(string(runes[:cut])) + "…"
}
