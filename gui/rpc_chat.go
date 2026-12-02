package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// CanvasChatSessionCreatedEvent announces a new chat session, so every window's chat list can show it, including
// windows that did not start it.
type CanvasChatSessionCreatedEvent struct {
	SessionID string `json:"session_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Provider  string `json:"provider"`
}

// ActiveChatSession is a chat with an in-flight turn. A window adopts these to show live chats it did not start.
type ActiveChatSession struct {
	SessionID string    `json:"session_id"`
	BoardID   string    `json:"board_id"`
	RepoPath  string    `json:"repo_path"`
	Title     string    `json:"title"`
	Provider  string    `json:"provider"`
	StartedAt time.Time `json:"started_at"`
}

// CanvasChatPatchEvent is one streamed step of an in-flight chat send.
type CanvasChatPatchEvent struct {
	SessionID string           `json:"session_id"`
	TurnID    string           `json:"turn_id"`
	BoardID   string           `json:"board_id,omitempty"`
	RepoPath  string           `json:"repo_path,omitempty"`
	Title     string           `json:"title,omitempty"`
	Event     CanvasPatchEvent `json:"event"`
	Index     int              `json:"index"`
}

// CanvasChatDoneEvent marks a completed streamed send.
type CanvasChatDoneEvent struct {
	SessionID string   `json:"session_id"`
	TurnID    string   `json:"turn_id"`
	BoardID   string   `json:"board_id,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Title     string   `json:"title,omitempty"`
	Replies   []string `json:"replies"`
}

// CanvasChatErrorEvent marks a failed streamed send.
type CanvasChatErrorEvent struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Error     string `json:"error"`
	// Rejected is set for an error before any patch of the send: the send never started a turn that a window could be
	// following. Such an error must not end the running turn in any window.
	Rejected bool `json:"rejected"`
}

// CanvasChatBoardChangedEvent marks a board refresh hint during streamed chat.
type CanvasChatBoardChangedEvent struct {
	SessionID string           `json:"session_id"`
	Event     CanvasPatchEvent `json:"event"`
}

// ChatService exposes ACP provider discovery, model listing, and Canvas chat turns over Wails RPC.
type ChatService struct {
	ctx  context.Context
	emit events.Emitter
}

func (s *ChatService) bgCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *ChatService) ACPDiscovery() ([]CanvasACPDiscovery, error) {
	return nonNilSlice(canvasapi.DiscoverACP()), nil
}

func (s *ChatService) ACPUsage(force, includeQuota bool) (*CanvasProviderUsageReport, error) {
	out, err := canvasapi.GetACPProviderUsage(force, includeQuota)
	if err != nil {
		return nil, err
	}
	if out.Providers == nil {
		out.Providers = []CanvasProviderUsage{}
	}
	return &out, nil
}

func (s *ChatService) CheckProviderVersions(force bool) ([]CanvasProviderVersion, error) {
	return sliceResult(canvasapi.CheckProviderVersions(force))
}

func (s *ChatService) InstallOrUpdateProvider(provider string) (*CanvasProviderActionResult, error) {
	return derefResult(canvasapi.InstallOrUpdateProvider(provider))
}

func (s *ChatService) UpdateAllProviders() ([]CanvasProviderActionResult, error) {
	return sliceResult(canvasapi.UpdateAllProviders())
}

func (s *ChatService) ListModels(provider string) ([]CanvasModel, error) {
	return sliceResult(canvasapi.ListModels(s.bgCtx(), provider))
}

func (s *ChatService) Start(boardID, provider, model, scopeJSON string) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChat(boardID, provider, model, scopeJSON)))
}

func (s *ChatService) StartWithOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode string,
) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChatWithOptions(boardID, provider, model, scopeJSON, canvasapi.StartChatOptions{
		Agent:         agent,
		ThinkingLevel: thinkingLevel,
		AccessMode:    accessMode,
	})))
}

func (s *ChatService) StartWithToolsOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode, toolsConfigJSON string,
) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChatWithOptions(boardID, provider, model, scopeJSON, canvasapi.StartChatOptions{
		Agent:           agent,
		ThinkingLevel:   thinkingLevel,
		AccessMode:      accessMode,
		ToolsConfigJSON: toolsConfigJSON,
	})))
}

// announceSession emits canvas-chat-session-created for a session a Start variant just created. A failed start
// emits nothing.
func (s *ChatService) announceSession(sess *CanvasACPSession, err error) (*CanvasACPSession, error) {
	if err != nil || sess == nil || s.emit == nil {
		return sess, err
	}
	boardID, repoPath, title := resolveChatSessionContext(sess.ID)
	s.emit.Emit(CanvasEventChatSessionCreated, CanvasChatSessionCreatedEvent{
		SessionID: sess.ID,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		Provider:  sess.Provider,
	})
	return sess, nil
}

// ListActiveSessions returns the chats with an in-flight turn, oldest turn first. It lets a window adopt a chat
// that another window started and show its live activity.
func (s *ChatService) ListActiveSessions() ([]ActiveChatSession, error) {
	starts := canvasapi.ActiveChatTurnStarts()
	out := make([]ActiveChatSession, 0, len(starts))
	for sid, started := range starts {
		sess, err := canvasapi.GetACPSession(sid)
		if err != nil {
			// Debug trace: the session may have been closed mid-turn. It is left out of the list.
			log.Printf("debug: chat: active session %s dropped from ListActiveSessions: %v", sid, err)
			continue
		}
		boardID, repoPath, title := resolveChatSessionContext(sid)
		out = append(out, ActiveChatSession{
			SessionID: sid,
			BoardID:   boardID,
			RepoPath:  repoPath,
			Title:     title,
			Provider:  sess.Provider,
			StartedAt: started,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out, nil
}

func (s *ChatService) GetSessionTools(sessionID, repoPath string) (*canvasapi.ChatSessionToolsState, error) {
	return derefResult(canvasapi.GetChatSessionTools(sessionID, repoPath))
}

// RecheckSessionMCP evicts cached MCP probes for serverName (all when empty) and re-probes session tools.
func (s *ChatService) RecheckSessionMCP(sessionID, repoPath, serverName string) (*canvasapi.ChatSessionToolsState, error) {
	return derefResult(canvasapi.RecheckChatSessionMCP(sessionID, repoPath, serverName))
}

func (s *ChatService) SetSessionTools(sessionID, repoPath, toolsConfigJSON string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatTools(sessionID, repoPath, toolsConfigJSON))
}

func (s *ChatService) Warmup(boardID, provider string) {
	canvasapi.WarmupChat(boardID, provider)
}

func (s *ChatService) Send(sessionID, message string) (*CanvasChatSend, error) {
	out, err := canvasapi.SendChat(sessionID, message)
	if err != nil {
		return nil, err
	}
	out.Events = nonNilSlice(out.Events)
	out.Replies = nonNilSlice(out.Replies)
	return &out, nil
}

func (s *ChatService) SendStream(sessionID, message string) (*CanvasChatSend, error) {
	return s.SendStreamWithAttachments(sessionID, message, "")
}

func isDelegationTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "subagent", "task", "execute", "delegate":
		return true
	default:
		return false
	}
}

func resolveChatSessionContext(sessionID string) (boardID, repoPath, title string) {
	sess, err := canvasapi.GetACPSession(sessionID)
	if err != nil {
		return "", "", ""
	}
	boardID = sess.BoardID
	title = strings.TrimSpace(sess.Title)
	if boardID == "" {
		return boardID, "", title
	}
	board, err := canvasapi.GetBoard(boardID)
	if err != nil || board.ProjectID == "" {
		return boardID, "", title
	}
	proj, err := canvasapi.GetProject(board.ProjectID)
	if err == nil && proj.RepoPath != nil {
		repoPath = strings.TrimSpace(*proj.RepoPath)
	}
	return boardID, repoPath, title
}

func (s *ChatService) SendStreamWithAttachments(sessionID, message, attachmentsJSON string) (*CanvasChatSend, error) {
	sid := strings.TrimSpace(sessionID)
	boardID, repoPath, title := resolveChatSessionContext(sid)
	var sawDelegation, sawBoardRefresh bool
	// turnID is the turn the stream belongs to. Every patch carries it, and done or error carry the last one seen.
	var turnID string
	out, err := canvasapi.StreamChatWithAttachments(sid, message, attachmentsJSON, func(ev CanvasPatchEvent, index int, tid string) {
		turnID = tid
		s.emit.Emit(CanvasEventChatPatch, CanvasChatPatchEvent{
			SessionID: sid,
			BoardID:   boardID,
			RepoPath:  repoPath,
			Title:     title,
			Index:     index,
			TurnID:    turnID,
			Event:     ev,
		})
		if isDelegationTool(ev.Tool) {
			sawDelegation = true
		}
		if isHomeExecTool(ev.Tool) && ev.Kind == homeToolEndKind {
			s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
		}
		if ev.BoardDirty || ev.Op != "" {
			sawBoardRefresh = true
			s.emit.Emit(CanvasEventChatBoardChanged, CanvasChatBoardChangedEvent{
				SessionID: sid,
				Event:     ev,
			})
		}
	})
	if err != nil {
		s.emit.Emit(CanvasEventChatError, chatErrorPayload(sid, boardID, repoPath, title, sendErrorTurnID(err, turnID), err.Error()))
		return nil, err
	}
	out.Events = nonNilSlice(out.Events)
	out.Replies = nonNilSlice(out.Replies)
	if sawDelegation && !sawBoardRefresh {
		s.emit.Emit(CanvasEventChatBoardChanged, CanvasChatBoardChangedEvent{
			SessionID: sid,
			Event:     CanvasPatchEvent{BoardDirty: true},
		})
	}
	s.emit.Emit(CanvasEventChatDone, CanvasChatDoneEvent{
		SessionID: sid,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		TurnID:    turnID,
		Replies:   nonNilSlice(out.Replies),
	})
	return &out, nil
}

func (s *ChatService) Interrupt(sessionID string) error {
	return canvasapi.InterruptChat(sessionID)
}

func (s *ChatService) ActiveTurn(sessionID string) (*canvasapi.ActiveChatTurn, error) {
	out := canvasapi.GetActiveChatTurn(sessionID)
	return &out, nil
}

func (s *ChatService) Cancel(sessionID string) error {
	return canvasapi.CancelChat(sessionID)
}

func (s *ChatService) ReplyQuestion(sessionID, formID, answerJSON string) error {
	var answer map[string]any
	if strings.TrimSpace(answerJSON) != "" {
		if err := json.Unmarshal([]byte(answerJSON), &answer); err != nil {
			return fmt.Errorf("fabrik: invalid answer json: %w", err)
		}
	}
	if answer == nil {
		answer = map[string]any{}
	}
	return canvasapi.ReplyChatQuestion(sessionID, formID, answer)
}

func (s *ChatService) RejectQuestion(sessionID, formID string) error {
	return canvasapi.RejectChatQuestion(sessionID, formID)
}

func (s *ChatService) ReplyPermission(sessionID, requestID, decision, message string) error {
	return canvasapi.ReplyChatPermission(sessionID, requestID, decision, message)
}

func (s *ChatService) RecommendQuestion(sessionID, questionJSON string) (*canvasapi.QuestionRecommendation, error) {
	rec, err := canvasapi.RecommendChatQuestionJSON(sessionID, questionJSON)
	if err != nil {
		return nil, err
	}
	if rec.Fields == nil {
		rec.Fields = map[string]canvasapi.FieldRecommendation{}
	}
	return &rec, nil
}

func (s *ChatService) History(sessionID string, limit int) ([]CanvasChatMessage, error) {
	return sliceResult(canvasapi.ChatHistory(sessionID, limit))
}

func (s *ChatService) Close(sessionID string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.CloseChat(sessionID))
}

func (s *ChatService) ListSessions(boardID string) ([]CanvasACPSession, error) {
	return sliceResult(canvasapi.ListACPSessions(boardID))
}

func (s *ChatService) GetSession(id string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.GetACPSession(id))
}

func (s *ChatService) SetThinking(sessionID, thinkingLevel string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatThinking(sessionID, thinkingLevel))
}

func (s *ChatService) SetAgent(sessionID, agent string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatAgent(sessionID, agent))
}

func (s *ChatService) SetAccessMode(sessionID, accessMode string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatAccessMode(sessionID, accessMode))
}

func (s *ChatService) Archive(sessionID string, archived bool) (*CanvasACPSession, error) {
	return derefResult(canvasapi.ArchiveChat(sessionID, archived))
}

func (s *ChatService) Rename(sessionID, title string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.RenameChat(sessionID, title))
}

func (s *ChatService) SetScope(sessionID, scopeJSON string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatScope(sessionID, scopeJSON))
}

func (s *ChatService) GetFlow(sessionID string) (string, error) {
	return canvasapi.GetChatFlow(sessionID)
}

func (s *ChatService) SetFlow(sessionID, flowJSON string) (string, error) {
	return canvasapi.SetChatFlow(sessionID, flowJSON)
}

func (s *ChatService) FlowEvaluateGate(in canvasapi.FlowGateInput) (*canvasapi.FlowVerdict, error) {
	return derefResult(canvasapi.FlowEvaluateGate(in))
}

func (s *ChatService) GenerateTitle(sessionID, userMessageOverride, heuristicTitle string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	prompt := strings.TrimSpace(userMessageOverride)
	heuristic := strings.TrimSpace(heuristicTitle)
	if prompt == "" {
		if hist, err := canvasapi.ChatHistory(sid, -1); err == nil {
			for _, m := range hist {
				if strings.ToLower(strings.TrimSpace(m.Role)) == "user" && strings.TrimSpace(m.Body) != "" {
					prompt = strings.TrimSpace(m.Body)
					break
				}
			}
		}
	}
	if heuristic == "" {
		if sess, err := canvasapi.GetACPSession(sid); err == nil {
			heuristic = strings.TrimSpace(sess.Title)
		}
	}
	return canvasapi.GenerateTitle(s.bgCtx(), sid, prompt, heuristic)
}

// sendErrorTurnID is the turn a failed streamed send belongs to. An error after the send began its turn names that
// turn, even when no patch was emitted. Otherwise it is streamedTurnID, the turn of the last patch, which is empty
// when the send never began one (a send that finds the session busy, for example).
func sendErrorTurnID(err error, streamedTurnID string) string {
	var turnErr *canvasapi.TurnError
	if errors.As(err, &turnErr) {
		return turnErr.TurnID
	}
	return streamedTurnID
}

// chatErrorPayload builds canvas-chat-error. turnID names the turn an error happened in. With no turn id, the send
// failed before its turn began (a send that begin() rejected, for example), so the error is marked rejected and
// ends no running turn. An error with a turn id ends that turn in every window.
func chatErrorPayload(sid, boardID, repoPath, title, turnID, msg string) CanvasChatErrorEvent {
	return CanvasChatErrorEvent{
		SessionID: sid,
		TurnID:    turnID,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		Error:     msg,
		Rejected:  turnID == "",
	}
}
