package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

func decodeProtocolResult(wire *streamProtocolWire, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	tokRaw := pickFirstNonEmptyRaw(wire.Usage, wire.Tokens)
	var usageEv PatchEvent
	applyUsageToPatchEvent(&usageEv, tokRaw, wire.Cost)
	tokDetail := formatTokensDetail(tokRaw)
	if wire.IsError {
		detail := firstNonEmpty(wire.Result)
		if detail == "" {
			detail = "agent run failed"
		}
		return []PatchEvent{withSession(PatchEvent{
			Kind: EventKindError, Status: "error", Title: "Agent error",
			Detail: detail, TokensIn: usageEv.TokensIn, TokensOut: usageEv.TokensOut,
			ContextTokens: usageEv.ContextTokens, ReasoningTokens: usageEv.ReasoningTokens,
			CacheReadTokens: usageEv.CacheReadTokens, CacheWriteTokens: usageEv.CacheWriteTokens,
			CostUSD: usageEv.CostUSD,
		})}
	}
	if r := strings.TrimSpace(wire.Result); r != "" {
		return []PatchEvent{withSession(PatchEvent{
			Kind: EventKindText, Reply: r, TokensIn: usageEv.TokensIn, TokensOut: usageEv.TokensOut,
			ContextTokens: usageEv.ContextTokens, ReasoningTokens: usageEv.ReasoningTokens,
			CacheReadTokens: usageEv.CacheReadTokens, CacheWriteTokens: usageEv.CacheWriteTokens,
			CostUSD: usageEv.CostUSD,
		})}
	}
	if usageEv.TokensIn > 0 || usageEv.TokensOut > 0 || usageEv.CostUSD > 0 {
		return []PatchEvent{withSession(PatchEvent{
			Kind: EventKindActivity, Status: "finish", Title: "Step finished",
			Detail: tokDetail, TokensIn: usageEv.TokensIn, TokensOut: usageEv.TokensOut,
			ContextTokens: usageEv.ContextTokens, ReasoningTokens: usageEv.ReasoningTokens,
			CacheReadTokens: usageEv.CacheReadTokens, CacheWriteTokens: usageEv.CacheWriteTokens,
			CostUSD: usageEv.CostUSD,
		})}
	}
	return nil
}

func decodeProtocolStepFinish(wire *streamProtocolWire, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	if r := strings.TrimSpace(wire.Result); r != "" {
		return []PatchEvent{withSession(PatchEvent{Kind: EventKindText, Reply: r})}
	}
	reason := firstNonEmpty(
		wire.Reason, wire.StopReason, wire.StopReasonCamel,
		wire.Part.Reason, wire.Part.StopReason, wire.Part.ReasonAlt,
	)
	if reason == "" {
		sub := strings.TrimSpace(wire.Subtype)
		switch strings.ToLower(sub) {
		case "", "completed", "complete", "done", "success", "finished", "stop", "end":
		default:
			reason = sub
		}
	}
	title := "Step finished"
	if reason != "" {
		title = fmt.Sprintf("Step finished · %s", truncateRunes(reason, 120))
	}
	tokRaw := pickFirstNonEmptyRaw(wire.Part.Tokens, wire.Tokens, wire.Usage)
	var usageEv PatchEvent
	applyUsageToPatchEvent(&usageEv, tokRaw, max(wire.Part.Cost, wire.Cost))
	return []PatchEvent{withSession(PatchEvent{
		Kind: EventKindActivity, Status: "finish", TaskID: wire.partOrTopTaskID(),
		Title: title, Detail: formatTokensDetail(tokRaw), TokensIn: usageEv.TokensIn, TokensOut: usageEv.TokensOut,
		ContextTokens: usageEv.ContextTokens, ReasoningTokens: usageEv.ReasoningTokens,
		CacheReadTokens: usageEv.CacheReadTokens, CacheWriteTokens: usageEv.CacheWriteTokens,
		CostUSD: usageEv.CostUSD,
	})}
}

// decodeAssistantContent extracts thinking/reasoning blocks alongside text blocks.
func decodeAssistantContent(raw []byte, withSession func(PatchEvent) PatchEvent) []PatchEvent {
	var wire struct {
		Message struct {
			Content []assistantContentBlock `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	var textParts, thinkParts []string
	for _, block := range wire.Message.Content {
		t := strings.ToLower(strings.TrimSpace(block.Type))
		switch {
		case t == "thinking" || t == "reasoning":
			if s := assistantBlockThinkingText(block); s != "" {
				thinkParts = append(thinkParts, s)
			}
		case t == "text":
			if s := strings.TrimSpace(block.Text); s != "" {
				textParts = append(textParts, s)
			}
		case t == "delta" || strings.Contains(t, "think") || strings.Contains(t, "reason"):
			if s := assistantBlockThinkingText(block); s != "" {
				thinkParts = append(thinkParts, s)
			}
		}
	}
	if len(thinkParts) == 0 && len(textParts) == 0 {
		return nil
	}
	var out []PatchEvent
	if len(thinkParts) > 0 {
		out = append(out, withSession(PatchEvent{Kind: EventKindThinking, Detail: strings.Join(thinkParts, "\n")}))
	}
	if len(textParts) > 0 {
		out = append(out, withSession(PatchEvent{Kind: EventKindText, Reply: strings.Join(textParts, "\n")}))
	}
	return out
}

func assistantBlockThinkingText(block assistantContentBlock) string {
	s := block.Text
	if strings.TrimSpace(s) == "" {
		for _, r := range []json.RawMessage{block.Thinking, block.Reasoning, block.Delta} {
			if v := rawToDisplayString(r); strings.TrimSpace(v) != "" {
				s = v
				break
			}
		}
	}
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

func extractThinkingDetail(raw []byte, partText, topText string, raws ...json.RawMessage) string {
	if strings.TrimSpace(partText) != "" {
		return partText
	}
	if strings.TrimSpace(topText) != "" {
		return topText
	}
	for _, r := range raws {
		if len(r) == 0 {
			continue
		}
		if s := rawToDisplayString(r); strings.TrimSpace(s) != "" {
			return s
		}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	for _, k := range []string{"delta", "reasoning", "thinking", "content", "message"} {
		if rv, ok := obj[k]; ok {
			if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return displayPartText(raw, partText)
}

// displayPartText renders the nested part object's preferred keys, skipping
// a text part when the caller already has part text.
func displayPartText(raw json.RawMessage, partText string) string {
	var partObj struct {
		Part map[string]json.RawMessage `json:"part"`
	}
	if err := json.Unmarshal(raw, &partObj); err != nil {
		return ""
	}
	for _, k := range []string{"delta", "reasoning", "thinking", "content", "text"} {
		if rv, ok := partObj.Part[k]; ok {
			if s := rawToDisplayString(rv); strings.TrimSpace(s) != "" {
				if k == "text" && strings.TrimSpace(partText) != "" {
					continue
				}
				return s
			}
		}
	}
	return ""
}
