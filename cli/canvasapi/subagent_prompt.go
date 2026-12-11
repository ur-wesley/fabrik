// Subagent question forwarding: a child run of the `subagent_run` MCP tool is
// headless and cannot ask the user itself. Its questions go to the parent chat
// through the prompt bridge (SourceKind "subagent"), and unanswered questions
// get a safe default so nothing ever stops the chat.
package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// subagentPromptForwarder resolves one child question: the parent chat's
// answer, or an error when the host is unreachable so the caller falls back to
// defaultQuestionAnswer.
type subagentPromptForwarder func(ctx context.Context, q *canvasacp.QuestionRequest) (QuestionReply, error)

// subagentPromptHostTimeout bounds one forwarded question POST. The prompt
// bridge waits up to 10 minutes for the user's answer, so the client gives it
// a minute of headroom before falling back to the default answer.
const subagentPromptHostTimeout = 11 * time.Minute

// subagentDefaultAnswerText is the free-text assumption a child run proceeds
// with when the parent chat leaves its question unanswered.
const subagentDefaultAnswerText = "No answer from the user; proceed with your best judgment and state the assumption."

// subagentQuestionAutoAnsweredTitle narrates a defaulted answer on the run's
// event callback.
const subagentQuestionAutoAnsweredTitle = "Subagent question auto-answered"

// defaultQuestionAnswer is the safe answer for an unanswered child question:
// the option marked recommended, else the first option, else the free-text
// assumption. QuestionOption carries no recommended marker, so the first
// option wins.
func defaultQuestionAnswer(q *canvasacp.QuestionRequest) QuestionReply {
	answer := QuestionReply{}
	if q != nil {
		for _, field := range q.Fields {
			key := strings.TrimSpace(field.Key)
			if key == "" {
				continue
			}
			if len(field.Options) > 0 {
				answer[key] = firstQuestionOptionValue(field.Options[0])
				continue
			}
			answer[key] = subagentDefaultAnswerText
		}
	}
	if len(answer) == 0 {
		answer["answer"] = subagentDefaultAnswerText
	}
	return answer
}

// firstQuestionOptionValue renders one option's answer: its value, falling
// back to the human-readable label when the value is empty.
func firstQuestionOptionValue(opt canvasacp.QuestionOption) string {
	if v := strings.TrimSpace(opt.Value); v != "" {
		return v
	}
	return strings.TrimSpace(opt.Label)
}

// answerSubagentChildQuestion resolves one child question through the parent
// chat. It reports whether the safe default was used (forward failed or unset)
// so callers can narrate it on the run's event callback.
func answerSubagentChildQuestion(
	ctx context.Context,
	q *canvasacp.QuestionRequest,
	forward subagentPromptForwarder,
) (QuestionReply, bool) {
	if q != nil && forward != nil {
		if answer, err := forward(ctx, q); err == nil {
			if answer == nil {
				answer = QuestionReply{}
			}
			return answer, false
		}
	}
	return defaultQuestionAnswer(q), true
}

// replySubagentChildQuestion answers one child question with the parent chat's
// answer, or the safe default when the host is unreachable. It never rejects:
// an unanswered question must not fail the subagent run.
func replySubagentChildQuestion(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	q *canvasacp.QuestionRequest,
	forward subagentPromptForwarder,
) error {
	return replySubagentChildQuestionAndEmit(ctx, interactive, handle, q, forward, nil)
}

// replySubagentChildQuestionAndEmit answers one child question like
// replySubagentChildQuestion and additionally narrates a defaulted answer
// through onEvent (when set) so the parent chat sees what the child assumed.
func replySubagentChildQuestionAndEmit(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	q *canvasacp.QuestionRequest,
	forward subagentPromptForwarder,
	onEvent func(canvasacp.PatchEvent),
) error {
	if q == nil || strings.TrimSpace(q.ID) == "" {
		return fmt.Errorf("fabrik: subagent question has no id")
	}
	if interactive == nil {
		return fmt.Errorf("fabrik: interactive provider is required to answer a subagent question")
	}
	answer, defaulted := answerSubagentChildQuestion(ctx, q, forward)
	//nolint:errcheck,gosec // best-effort reply; a failed write surfaces as a provider stream error.
	interactive.ReplyQuestion(ctx, handle, strings.TrimSpace(q.ID), answer)
	if defaulted {
		emitSubagentQuestionAutoAnswered(onEvent, q, answer)
	}
	return nil
}

// emitSubagentQuestionAutoAnswered narrates a defaulted answer on the run's
// event callback. It is a no-op without a callback.
func emitSubagentQuestionAutoAnswered(
	onEvent func(canvasacp.PatchEvent),
	q *canvasacp.QuestionRequest,
	answer QuestionReply,
) {
	if onEvent == nil {
		return
	}
	onEvent(canvasacp.PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Status: "done",
		Title:  subagentQuestionAutoAnsweredTitle,
		Detail: subagentAutoAnswerDetail(q, answer),
		TS:     time.Now().UnixMilli(),
	})
}

// subagentAutoAnswerDetail renders the chosen answer for the auto-answer
// narration.
func subagentAutoAnswerDetail(q *canvasacp.QuestionRequest, answer QuestionReply) string {
	raw, err := json.Marshal(answer)
	if err != nil {
		return strings.TrimSpace(q.Title)
	}
	return string(raw)
}

// hostSubagentPromptForwarder builds the production forwarder for one child
// run: it POSTs the question to the live host's /v1/subagent/prompt (which
// blocks on the prompt bridge) and returns the parent chat's answer. Any
// failure — no token, no host, timeout, rejection — is an error so the caller
// falls back to the safe default.
func hostSubagentPromptForwarder(runID string) subagentPromptForwarder {
	return func(ctx context.Context, q *canvasacp.QuestionRequest) (QuestionReply, error) {
		token := strings.TrimSpace(os.Getenv("FABRIK_HOST_TOKEN"))
		if token == "" {
			return nil, fmt.Errorf("fabrik: FABRIK_HOST_TOKEN is not set (host unreachable)")
		}
		sessionID := strings.TrimSpace(os.Getenv("FABRIK_SESSION_ID"))
		if sessionID == "" {
			return nil, fmt.Errorf("fabrik: FABRIK_SESSION_ID is not set (host unreachable)")
		}
		if q == nil || strings.TrimSpace(q.ID) == "" {
			return nil, fmt.Errorf("fabrik: subagent question has no id")
		}
		c, err := hostipc.LoadClient("")
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(map[string]any{
			"session_id": sessionID,
			"turn_id":    strings.TrimSpace(os.Getenv("FABRIK_TURN_ID")),
			"run_id":     strings.TrimSpace(runID),
			"question":   q,
		})
		if err != nil {
			return nil, err
		}
		call, cancel := context.WithTimeout(context.WithoutCancel(ctx), subagentPromptHostTimeout)
		defer cancel()
		respRaw, status, err := c.WithToken(token).Post(call, "/v1/subagent/prompt", raw)
		if err != nil {
			return nil, err
		}
		var decoded struct {
			Answer QuestionReply `json:"answer"`
			Error  string        `json:"error"`
			OK     bool          `json:"ok"`
		}
		if err := json.Unmarshal(respRaw, &decoded); err != nil {
			return nil, fmt.Errorf("fabrik: host returned non-JSON (status %d)", status)
		}
		if !decoded.OK || status < 200 || status >= 300 {
			msg := strings.TrimSpace(decoded.Error)
			if msg == "" {
				msg = fmt.Sprintf("host dispatch failed (status %d)", status)
			}
			return nil, fmt.Errorf("fabrik: %s", msg)
		}
		if decoded.Answer == nil {
			decoded.Answer = QuestionReply{}
		}
		return decoded.Answer, nil
	}
}

// handleSubagentStreamControlEvent answers the control events of a subagent
// stream. Permission handling and cancelled-activity handling stay exactly the
// headless ones; only the question branch changes: the question goes to the
// parent chat (or the safe default), never through the headless reject path.
func handleSubagentStreamControlEvent(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ev canvasacp.PatchEvent,
	forward subagentPromptForwarder,
	onEvent func(canvasacp.PatchEvent),
) (bool, error) {
	if ev.Kind == canvasacp.EventKindQuestion && interactive != nil && ev.Question != nil {
		return true, replySubagentChildQuestionAndEmit(ctx, interactive, handle, ev.Question, forward, onEvent)
	}
	return handleHeadlessQueueControlEvent(ctx, interactive, handle, ev, canvasstore.QueueJob{})
}
