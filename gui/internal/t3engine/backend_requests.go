package t3engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

func normalizeApprovalDecision(decision string) string {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "accept", "allow", "approve", "approved", "once", "yes", "true":
		return "accept"
	case "acceptforsession", "accept_for_session", "accept-session", "session":
		return "acceptForSession"
	case "acceptalways", "accept_always", "always":
		return "acceptAlways"
	case "decline", "reject", "deny", "no", "false":
		return "decline"
	case "cancel", "dismiss":
		return "cancel"
	default:
		d := strings.TrimSpace(decision)
		if d == "" {
			return "accept"
		}
		return d
	}
}

// ReplyQuestion answers a pending user_input runtime request.
func (b *Backend) ReplyQuestion(
	ctx context.Context,
	threadID, requestID, answerJSON string,
) error {
	tid := strings.TrimSpace(threadID)
	rid := strings.TrimSpace(requestID)
	if tid == "" || rid == "" {
		return errors.New("t3engine: thread id and request id are required")
	}
	var answers any
	trimmed := strings.TrimSpace(answerJSON)
	if trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &answers); err != nil {
			return fmt.Errorf("t3engine: invalid answer json: %w", err)
		}
	}
	if answers == nil {
		answers = map[string]any{}
	}
	return b.dispatch(ctx, map[string]any{
		"type":           "runtime-request.respond",
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"requestId":      rid,
		"answers":        answers,
		"createdBy":      "user",
		"creationSource": "web",
	})
}

// RejectQuestion dismisses a pending user_input runtime request.
func (b *Backend) RejectQuestion(ctx context.Context, threadID, requestID string) error {
	tid := strings.TrimSpace(threadID)
	rid := strings.TrimSpace(requestID)
	if tid == "" || rid == "" {
		return errors.New("t3engine: thread id and request id are required")
	}
	return b.dispatch(ctx, map[string]any{
		"type":      "thread.user-input.dismiss",
		"commandId": uuid.NewString(),
		"threadId":  tid,
		"requestId": rid,
	})
}

// ReplyPermission responds to a pending approval runtime request.
func (b *Backend) ReplyPermission(
	ctx context.Context,
	threadID, requestID, decision, message string,
) error {
	tid := strings.TrimSpace(threadID)
	rid := strings.TrimSpace(requestID)
	if tid == "" || rid == "" {
		return errors.New("t3engine: thread id and request id are required")
	}
	cmd := map[string]any{
		"type":           "runtime-request.respond",
		"commandId":      uuid.NewString(),
		"threadId":       tid,
		"requestId":      rid,
		"decision":       normalizeApprovalDecision(decision),
		"createdBy":      "user",
		"creationSource": "web",
	}
	if strings.TrimSpace(message) != "" {
		cmd["feedback"] = message
	}
	return b.dispatch(ctx, cmd)
}

func isPendingRuntimeRequest(req RuntimeRequest) bool {
	if strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.ResolvedAt) != "" {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	return status == "" || status == "pending"
}

func findTurnItemForRuntimeRequest(proj extendedProjection, reqID string) (ProjectionTurnItem, bool) {
	for _, item := range proj.TurnItems {
		if item.RequestID == reqID || item.ID == reqID {
			return item, true
		}
	}
	for _, visible := range proj.VisibleTurnItems {
		if visible.Item.RequestID == reqID || visible.Item.ID == reqID {
			return visible.Item, true
		}
	}
	return ProjectionTurnItem{}, false
}

// ListPendingRuntimeRequests inspects child threads in threadID's family and
// returns any pending runtimeRequests mapped to canvasapi.ForwardedPrompt.
func (b *Backend) ListPendingRuntimeRequests(
	ctx context.Context,
	threadID string,
) ([]canvasapi.ForwardedPrompt, error) {
	tid := strings.TrimSpace(threadID)
	if tid == "" {
		return nil, errors.New("t3engine: thread id is required")
	}
	family, err := b.getThreadFamily(ctx, tid)
	if err != nil {
		return nil, err
	}
	parentMeta, _ := b.getMeta(tid)
	out := make([]canvasapi.ForwardedPrompt, 0)

	seenChild := map[string]bool{}
	children := make([]ThreadShell, 0, len(family.Threads)+len(family.ArchivedThreads))
	for _, t := range family.Threads {
		id := strings.TrimSpace(t.ID)
		if id == "" || id == tid || seenChild[id] {
			continue
		}
		seenChild[id] = true
		children = append(children, t)
	}
	for _, t := range family.ArchivedThreads {
		id := strings.TrimSpace(t.ID)
		if id == "" || id == tid || seenChild[id] {
			continue
		}
		seenChild[id] = true
		children = append(children, t)
	}

	for _, child := range children {
		childID := strings.TrimSpace(child.ID)
		proj, perr := b.getExtendedProjection(ctx, childID)
		if perr != nil {
			continue
		}
		childMeta, _ := b.getMeta(childID)
		boardID := mapFirstNonEmpty(sessionBoardOf(childMeta), sessionBoardOf(parentMeta))

		for _, req := range proj.RuntimeRequests {
			if !isPendingRuntimeRequest(req) {
				continue
			}
			reqID := strings.TrimSpace(req.ID)
			lowerKind := strings.ToLower(strings.TrimSpace(req.Kind))
			isQuestion := strings.Contains(lowerKind, "user_input") || strings.Contains(lowerKind, "question")
			kind := "permission"
			if isQuestion {
				kind = "question"
			}
			fp := canvasapi.ForwardedPrompt{
				ForwardedPromptRequest: canvasapi.ForwardedPromptRequest{
					BoardID:         boardID,
					OriginSessionID: tid,
					SourceKind:      "subagent",
					SourceID:        childID,
					Kind:            kind,
					RequestID:       reqID,
				},
				CreatedAt: mapFirstNonEmpty(req.CreatedAt, proj.Thread.UpdatedAt, proj.Thread.CreatedAt),
			}

			item, hasItem := findTurnItemForRuntimeRequest(proj, reqID)
			if !hasItem {
				item = ProjectionTurnItem{
					ID:          reqID,
					ThreadID:    childID,
					RequestID:   reqID,
					RequestKind: req.Kind,
				}
			} else {
				item.RequestID = mapFirstNonEmpty(item.RequestID, reqID)
				item.ThreadID = mapFirstNonEmpty(item.ThreadID, childID)
			}

			if isQuestion {
				_, qMap := buildQuestionRequestMap(item, childID)
				fp = mapApplyJSONFields(fp, map[string]any{"question": qMap})
			} else {
				_, pMap := buildPermissionRequestMap(item, childID)
				fp = mapApplyJSONFields(fp, map[string]any{"permission": pMap})
			}
			out = append(out, fp)
		}
	}
	return out, nil
}
