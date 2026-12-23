//go:build !headless

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// desktopOpenChatEvent asks the frontend to open a chat board/session. The "desktop:" prefix keeps it host-local.
const desktopOpenChatEvent = "desktop:open-chat"

// OpenChatPayload is the desktop:open-chat event body and the PendingOpenChats() result row.
type OpenChatPayload struct {
	RepoPath      string `json:"repo_path"`
	BoardID       string `json:"board_id"`
	SessionID     string `json:"session_id,omitempty"`
	DraftPrompt   string `json:"draft_prompt,omitempty"`
	DraftProvider string `json:"draft_provider,omitempty"`
	DraftModel    string `json:"draft_model,omitempty"`
	DraftAgent    string `json:"draft_agent,omitempty"`
	Focus         bool   `json:"focus"`
}

// openChatQueue mirrors deepLinkQueue: before the frontend is ready requests are queued and read back through
// PendingOpenChats; after that they are only emitted live as desktop:open-chat. Nothing is both queued and emitted.
type openChatQueue struct {
	mu      sync.Mutex
	ready   bool
	pending []OpenChatPayload
	// focus shows and focuses the main window. Nil until the window is bound.
	focus func()
}

func newOpenChatQueue() *openChatQueue {
	return &openChatQueue{}
}

// accept records p and reports whether the caller must emit it live now.
func (q *openChatQueue) accept(p OpenChatPayload) (emitNow bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ready {
		return true
	}
	q.pending = append(q.pending, p)
	return false
}

// takeReady returns queued payloads in arrival order and clears the queue. The first call marks the frontend ready.
func (q *openChatQueue) takeReady() []OpenChatPayload {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ready = true
	out := q.pending
	q.pending = nil
	if out == nil {
		out = []OpenChatPayload{}
	}
	return out
}

func (q *openChatQueue) focusFn() func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.focus
}

func (q *openChatQueue) setFocus(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.focus = f
}

// handleOpenChat focuses the window when requested and delivers p to the frontend: queued before it is ready,
// emitted after. A nil queue has no ready state to wait for, so the payload is emitted directly.
func (a *App) handleOpenChat(p OpenChatPayload) {
	if a == nil {
		return
	}
	if p.Focus {
		a.showMainWindow()
	}
	emitNow := true
	if a.openChats != nil {
		emitNow = a.openChats.accept(p)
	}
	if emitNow && a.emit != nil {
		a.emit.Emit(desktopOpenChatEvent, p)
	}
}

// cliChatHostDeps wires the desktop App's callbacks into the loopback host IPC server.
func (a *App) cliChatHostDeps() *canvasapi.CLIChatHostDeps {
	if a == nil {
		return nil
	}
	return &canvasapi.CLIChatHostDeps{
		Open:   a.cliChatOpen,
		List:   a.cliChatList,
		Status: a.cliChatStatus,
		Cancel: a.cliChatCancel,
		Logs:   a.cliChatLogs,
		Models: a.cliChatModels,
		Stream: a.cliChatStream,
		Window: a.cliChatWindow,
	}
}

// cliChatStreamActiveWait bounds how long stream waits for a just-starting turn to appear before falling back to
// chat history. Tests may shorten it.
//
//nolint:gochecknoglobals // test-overridable wait bound for CLI stream startup.
var cliChatStreamActiveWait = 2 * time.Second

func (a *App) cliCtx() context.Context {
	if a != nil && a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func decodeCLIChatBody(body []byte, dst any) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	return json.Unmarshal(body, dst)
}

func cliChatErr(status int, err error) (int, any) {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	return status, map[string]any{"ok": false, "error": msg}
}

func cliChatErrMsg(status int, msg string) (int, any) {
	return status, map[string]any{"ok": false, "error": msg}
}

// POST /v1/cli/chat/open
type cliChatOpenRequest struct {
	RepoPath      string `json:"repo_path"`
	Prompt        string `json:"prompt"`
	SessionID     string `json:"session_id"`
	ContinueLast  bool   `json:"continue_last"`
	Draft         bool   `json:"draft"`
	Background    bool   `json:"background"`
	Steer         bool   `json:"steer"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	Agent         string `json:"agent"`
	ThinkingLevel string `json:"thinking_level"`
	AccessMode    string `json:"access_mode"`
	Worktree      bool   `json:"worktree"`
	BranchSlug    string `json:"branch_slug"`
	Title         string `json:"title"`
}

func resolveCLIT3ProviderModel(
	ctx context.Context,
	b *t3engine.Backend,
	provider, model string,
	allowUnresolvedDraft bool,
) (string, string, error) {
	prov := strings.TrimSpace(provider)
	mod := strings.TrimSpace(model)
	if allowUnresolvedDraft && prov != "" && mod != "" {
		return prov, mod, nil
	}
	cards, err := b.ACPDiscovery(ctx)
	if err != nil {
		if allowUnresolvedDraft {
			return prov, mod, nil
		}
		return "", "", err
	}
	if prov == "" {
		if settings, serr := b.GetServerSettings(ctx); serr == nil && settings.DefaultModelSelection != nil {
			if dp := t3engine.NormalizeToFabrikProvider(settings.DefaultModelSelection.InstanceID); dp != "" {
				prov = dp
				if mod == "" {
					mod = strings.TrimSpace(settings.DefaultModelSelection.Model)
				}
			}
		}
	}
	if prov == "" {
		for _, c := range cards {
			if c.Enabled && c.Installed {
				prov = c.Provider
				break
			}
		}
		if prov == "" && len(cards) > 0 {
			prov = cards[0].Provider
		}
	}
	if mod == "" && prov != "" {
		for _, c := range cards {
			if strings.EqualFold(c.Provider, prov) {
				mod = strings.TrimSpace(c.DefaultModel)
				if mod == "" && len(c.AvailableModels) > 0 {
					mod = strings.TrimSpace(c.AvailableModels[0].ID)
				}
				break
			}
		}
	}
	return prov, mod, nil
}

func (a *App) cliChatOpen(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatOpenRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	ctx := a.cliCtx()
	req.RepoPath = strings.TrimSpace(req.RepoPath)
	if req.RepoPath == "" {
		return cliChatErrMsg(http.StatusBadRequest, "repo_path is required")
	}
	proj, board, err := canvasapi.EnsureProjectBoardForRepo(ctx, req.RepoPath)
	if err != nil {
		return cliChatErr(http.StatusBadRequest, err)
	}

	resolvedProvider, resolvedModel, err := resolveCLIT3ProviderModel(ctx, b, req.Provider, req.Model, req.Draft)
	if err != nil {
		return cliChatErr(http.StatusBadRequest, err)
	}

	targetProject := proj
	targetBoard := board
	targetRepo := req.RepoPath
	if proj.RepoPath != nil && strings.TrimSpace(*proj.RepoPath) != "" {
		targetRepo = strings.TrimSpace(*proj.RepoPath)
	}

	var sess canvasapi.ACPSession
	hasSess := false
	sidIn := strings.TrimSpace(req.SessionID)
	switch {
	case sidIn != "":
		loaded, lerr := b.GetSession(ctx, sidIn)
		if lerr != nil {
			return cliChatErr(http.StatusNotFound, lerr)
		}
		if loaded == nil {
			return cliChatErrMsg(http.StatusNotFound, "session not found")
		}
		sess = *loaded
		hasSess = true
		if bd, berr := canvasapi.GetBoard(sess.BoardID); berr == nil {
			targetBoard = bd
			if p, perr := canvasapi.GetProject(bd.ProjectID); perr == nil {
				targetProject = p
				if p.RepoPath != nil && strings.TrimSpace(*p.RepoPath) != "" {
					targetRepo = strings.TrimSpace(*p.RepoPath)
				}
			}
		}
	case req.ContinueLast:
		if bd, s, ok := latestT3SessionOnProject(ctx, b, targetRepo); ok {
			sess = s
			hasSess = true
			if bd.ID != "" {
				targetBoard = bd
			}
		}
	}

	provider := resolvedProvider
	model := resolvedModel
	agent := strings.TrimSpace(req.Agent)
	if hasSess {
		if p := strings.TrimSpace(sess.Provider); p != "" {
			provider = p
		}
		if m := strings.TrimSpace(sess.Model); m != "" {
			model = m
		}
		if ag := strings.TrimSpace(sess.Agent); ag != "" {
			agent = ag
		}
	}

	started := false
	queued := false
	draft := req.Draft
	var sessionID, title, wtPath, wtBranch string
	var draftPrompt, draftProvider, draftModel, draftAgent string
	if draft {
		draftPrompt = req.Prompt
		draftProvider = strings.TrimSpace(req.Provider)
		draftModel = strings.TrimSpace(req.Model)
		draftAgent = strings.TrimSpace(req.Agent)
	}

	if !hasSess && draft {
		// Draft opens the board composer without creating a blank session row.
	} else {
		if !hasSess {
			created, serr := a.Chat.StartWithOptions(
				targetBoard.ID, resolvedProvider, resolvedModel, "{}",
				req.Agent, req.ThinkingLevel, req.AccessMode,
			)
			if serr != nil {
				return cliChatErr(http.StatusInternalServerError, serr)
			}
			sess = *created
			hasSess = true
			if p := strings.TrimSpace(sess.Provider); p != "" {
				provider = p
			}
			if m := strings.TrimSpace(sess.Model); m != "" {
				model = m
			}
			if ag := strings.TrimSpace(sess.Agent); ag != "" {
				agent = ag
			}
		}
		sessionID = sess.ID
		title = strings.TrimSpace(sess.Title)
		if t := strings.TrimSpace(req.Title); t != "" {
			if renamed, rerr := a.Chat.Rename(sess.ID, t); rerr == nil && renamed != nil {
				sess = *renamed
				title = strings.TrimSpace(sess.Title)
			}
		}
		if req.Worktree {
			info, werr := a.Chat.CreateWorktree(targetBoard.ID, sess.ID, req.BranchSlug)
			if werr != nil {
				return cliChatErr(http.StatusInternalServerError, werr)
			}
			if info != nil {
				wtPath = info.Path
				wtBranch = info.Branch
			}
		}
		if wtPath == "" {
			wtPath = strings.TrimSpace(sess.WorktreePath)
		}
		if wtBranch == "" {
			wtBranch = strings.TrimSpace(sess.WorktreeBranch)
		}

		prompt := strings.TrimSpace(req.Prompt)
		if !draft && prompt != "" {
			hadTitle := title != ""
			if b.ActiveTurn(sess.ID).Active || cliChatTurnPending(sess.ID) {
				if req.Steer {
					out, serr := a.Chat.SteerDirect(ctx, sess.ID, req.Prompt, "")
					if serr != nil {
						return cliChatErr(http.StatusInternalServerError, serr)
					}
					if out != nil {
						started = out.Mode == "live_injected" || out.Mode == "deferred" || out.Mode == "started"
						queued = !started
					}
				} else {
					if _, qerr := a.Chat.Enqueue(ctx, sess.ID, req.Prompt, ""); qerr != nil {
						return cliChatErr(http.StatusInternalServerError, qerr)
					}
					queued = true
				}
			} else {
				a.startCLIChatTurn(sess.ID, req.Prompt)
				started = true
				if !hadTitle && strings.TrimSpace(req.Title) == "" {
					a.startCLIChatTitle(sess.ID, req.Prompt)
				}
			}
		}
	}

	focused := !req.Background
	payload := OpenChatPayload{
		RepoPath:      targetRepo,
		BoardID:       targetBoard.ID,
		SessionID:     sessionID,
		DraftPrompt:   draftPrompt,
		DraftProvider: draftProvider,
		DraftModel:    draftModel,
		DraftAgent:    draftAgent,
		Focus:         focused,
	}
	if focused {
		a.handleOpenChat(payload)
	}

	return http.StatusOK, map[string]any{
		"ok":              true,
		"session_id":      sessionID,
		"board_id":        targetBoard.ID,
		"project_id":      targetProject.ID,
		"repo_path":       targetRepo,
		"title":           title,
		"provider":        provider,
		"model":           model,
		"agent":           agent,
		"worktree_path":   wtPath,
		"worktree_branch": wtBranch,
		"started":         started,
		"queued":          queued,
		"draft":           draft,
		"focused":         focused,
	}
}

// cliChatPendingStarts counts CLI-dispatched turns whose goroutine has started but may not have
// registered the active turn yet. cliChatStream checks it alongside GetActiveChatTurn so a stream
// that attaches immediately after /v1/cli/chat/open cannot miss a just-started turn.
//
//nolint:gochecknoglobals // process-wide pending-turn tracking shared by CLI host handlers.
var cliChatPendingStarts = struct {
	mu     sync.Mutex
	counts map[string]int
}{counts: map[string]int{}}

func markCLIChatTurnPending(sessionID string) {
	cliChatPendingStarts.mu.Lock()
	cliChatPendingStarts.counts[sessionID]++
	cliChatPendingStarts.mu.Unlock()
}

func clearCLIChatTurnPending(sessionID string) {
	cliChatPendingStarts.mu.Lock()
	if n := cliChatPendingStarts.counts[sessionID]; n <= 1 {
		delete(cliChatPendingStarts.counts, sessionID)
	} else {
		cliChatPendingStarts.counts[sessionID] = n - 1
	}
	cliChatPendingStarts.mu.Unlock()
}

func cliChatTurnPending(sessionID string) bool {
	cliChatPendingStarts.mu.Lock()
	defer cliChatPendingStarts.mu.Unlock()
	return cliChatPendingStarts.counts[sessionID] > 0
}

// cliChatSendStream runs one CLI-dispatched turn; tests may replace it to inject failures or panics.
//
//nolint:gochecknoglobals // test seam for CLI chat turn goroutines.
var cliChatSendStream = func(ctx context.Context, chat *ChatService, sessionID, prompt string) (*CanvasChatSend, error) {
	return chat.SendStream(ctx, sessionID, prompt)
}

func (a *App) emitCLIChatTurnError(sessionID, msg string) {
	if a == nil || a.emit == nil {
		return
	}
	var boardID, repoPath, title string
	if a.Chat != nil {
		if b, err := a.Chat.requireT3(); err == nil {
			boardID, repoPath, title = a.Chat.t3SessionContext(b, sessionID)
		}
	}
	a.emit.Emit(CanvasEventChatError, CanvasChatErrorEvent{
		SessionID: sessionID,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		Error:     msg,
		Rejected:  true,
	})
}

// startCLIChatTurn runs a CLI-dispatched prompt in a tracked goroutine.
func (a *App) startCLIChatTurn(sessionID, prompt string) {
	if a == nil || a.Chat == nil {
		return
	}
	markCLIChatTurnPending(sessionID)
	a.cliChatWG.Add(1)
	go func() {
		defer a.cliChatWG.Done()
		defer clearCLIChatTurnPending(sessionID)
		defer func() {
			if r := recover(); r != nil {
				msg := fmt.Sprintf("chat turn panicked: %v", r)
				log.Printf("fabrik: cli chat turn %s: %s", sessionID, msg)
				a.emitCLIChatTurnError(sessionID, msg)
			}
		}()
		// ChatService.sendStream emits canvas-chat-patch/done/error through the hub.
		if _, err := cliChatSendStream(a.cliCtx(), a.Chat, sessionID, prompt); err != nil {
			log.Printf("fabrik: cli chat turn %s failed: %v", sessionID, err)
			a.emitCLIChatTurnError(sessionID, err.Error())
		}
	}()
}

// startCLIChatTitle asks the provider for a title for a brand-new untitled CLI session.
func (a *App) startCLIChatTitle(sessionID, prompt string) {
	if a == nil || a.Chat == nil {
		return
	}
	a.cliChatWG.Add(1)
	go func() {
		defer a.cliChatWG.Done()
		defer func() { _ = recover() }()
		_, _ = a.Chat.GenerateTitle(sessionID, prompt, "")
	}()
}

// waitCLIChatTurns waits for CLI-started chat goroutines; tests call it before tearing down the canvas store.
func (a *App) waitCLIChatTurns() {
	if a != nil {
		a.cliChatWG.Wait()
	}
}

func latestT3SessionOnProject(ctx context.Context, b *t3engine.Backend, repoPath string) (canvasapi.Board, canvasapi.ACPSession, bool) {
	sessions, err := b.ListSessions(ctx, "", repoPath)
	if err != nil {
		return canvasapi.Board{}, canvasapi.ACPSession{}, false
	}
	var bestSess canvasapi.ACPSession
	found := false
	for _, s := range sessions {
		if strings.TrimSpace(s.ArchivedAt) != "" {
			continue
		}
		if !found || sessionNewer(s, bestSess) {
			bestSess = s
			found = true
		}
	}
	if !found {
		return canvasapi.Board{}, canvasapi.ACPSession{}, false
	}
	var best canvasapi.Board
	if strings.TrimSpace(bestSess.BoardID) != "" {
		if bd, berr := canvasapi.GetBoard(bestSess.BoardID); berr == nil {
			best = bd
		}
	}
	return best, bestSess, true
}

func sessionNewer(a, b canvasapi.ACPSession) bool {
	at, okA := parseSessionTime(cliSessionUpdatedAt(a))
	bt, okB := parseSessionTime(cliSessionUpdatedAt(b))
	if okA && okB && !at.Equal(bt) {
		return at.After(bt)
	}
	ac, _ := parseSessionTime(a.CreatedAt)
	bc, _ := parseSessionTime(b.CreatedAt)
	if !ac.Equal(bc) {
		return ac.After(bc)
	}
	return a.ID > b.ID
}

func parseSessionTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000000000Z"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func cliSessionUpdatedAt(s canvasapi.ACPSession) string {
	best := ""
	var bestTime time.Time
	have := false
	for _, c := range []string{s.LastTurnAt, s.LastMessageAt, s.CreatedAt} {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		t, ok := parseSessionTime(c)
		if !ok {
			if best == "" {
				best = c
			}
			continue
		}
		if !have || t.After(bestTime) {
			best = c
			bestTime = t
			have = true
		}
	}
	return best
}

func normalizeCLIRepoPath(p string) string {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return ""
	}
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	clean = filepath.Clean(clean)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && strings.TrimSpace(resolved) != "" {
		clean = filepath.Clean(resolved)
	}
	key := filepath.ToSlash(clean)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

type cliChatSessionEntry struct {
	project canvasapi.Project
	board   canvasapi.Board
	session canvasapi.ACPSession
}

func (e cliChatSessionEntry) repoPath() string {
	if e.project.RepoPath != nil {
		return strings.TrimSpace(*e.project.RepoPath)
	}
	return ""
}

func collectCLIChatSessions(ctx context.Context, b *t3engine.Backend, all bool, repoPath string) ([]cliChatSessionEntry, error) {
	projects, err := canvasapi.ListProjects()
	if err != nil {
		return nil, err
	}
	projByID := make(map[string]canvasapi.Project, len(projects))
	projByRepo := make(map[string]canvasapi.Project, len(projects))
	for _, p := range projects {
		projByID[p.ID] = p
		if p.RepoPath != nil && strings.TrimSpace(*p.RepoPath) != "" {
			projByRepo[normalizeCLIRepoPath(*p.RepoPath)] = p
		}
	}

	var queryRepos []string
	if !all {
		want := normalizeCLIRepoPath(repoPath)
		if want == "" {
			return []cliChatSessionEntry{}, nil
		}
		queryRepos = []string{strings.TrimSpace(repoPath)}
	} else {
		seenRepo := map[string]bool{}
		for _, p := range projects {
			if p.RepoPath == nil || strings.TrimSpace(*p.RepoPath) == "" {
				continue
			}
			k := normalizeCLIRepoPath(*p.RepoPath)
			if !seenRepo[k] {
				seenRepo[k] = true
				queryRepos = append(queryRepos, strings.TrimSpace(*p.RepoPath))
			}
		}
		queryRepos = append(queryRepos, "")
	}

	seenSess := map[string]bool{}
	var out []cliChatSessionEntry
	for _, repo := range queryRepos {
		sessions, serr := b.ListSessions(ctx, "", repo)
		if serr != nil {
			if !all {
				return nil, serr
			}
			continue
		}
		for _, s := range sessions {
			if strings.TrimSpace(s.ArchivedAt) != "" || seenSess[s.ID] {
				continue
			}
			seenSess[s.ID] = true
			entry := sessionEntryFor(b, s, projByID, projByRepo)
			if entry.repoPath() == "" && repo != "" {
				r := repo
				entry.project.RepoPath = &r
			}
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := out[i].session, out[j].session
		at, okA := parseSessionTime(cliSessionUpdatedAt(ai))
		bt, okB := parseSessionTime(cliSessionUpdatedAt(aj))
		if okA && okB && !at.Equal(bt) {
			return at.After(bt)
		}
		if ai.CreatedAt != aj.CreatedAt {
			return ai.CreatedAt > aj.CreatedAt
		}
		return ai.ID > aj.ID
	})
	return out, nil
}

func pendingFromActiveTurn(turn canvasapi.ActiveChatTurn) (questions []any, permissions []any) {
	questions = []any{}
	permissions = []any{}
	if !turn.Active {
		return questions, permissions
	}
	qByID := map[string]any{}
	qOrder := []string{}
	pByID := map[string]any{}
	pOrder := []string{}
	for _, ev := range turn.Events {
		switch ev.Kind {
		case "question":
			id := strings.TrimSpace(ev.TaskID)
			if id == "" && ev.Question != nil {
				id = strings.TrimSpace(ev.Question.ID)
			}
			if ev.Status == "pending" && ev.Question != nil {
				if _, ok := qByID[id]; !ok {
					qOrder = append(qOrder, id)
				}
				qByID[id] = ev.Question
			} else if id != "" && (ev.Status == "replied" || ev.Status == "cancelled") {
				delete(qByID, id)
			}
		case "permission":
			id := strings.TrimSpace(ev.TaskID)
			if id == "" && ev.Permission != nil {
				id = strings.TrimSpace(ev.Permission.ID)
			}
			if ev.Status == "pending" && ev.Permission != nil {
				if _, ok := pByID[id]; !ok {
					pOrder = append(pOrder, id)
				}
				pByID[id] = ev.Permission
			} else if id != "" && ev.Status != "pending" {
				delete(pByID, id)
			}
		}
	}
	for _, id := range qOrder {
		if q, ok := qByID[id]; ok {
			questions = append(questions, q)
		}
	}
	for _, id := range pOrder {
		if p, ok := pByID[id]; ok {
			permissions = append(permissions, p)
		}
	}
	return questions, permissions
}

type cliChatSessionInfo struct {
	SessionID      string `json:"session_id"`
	BoardID        string `json:"board_id"`
	ProjectID      string `json:"project_id"`
	RepoPath       string `json:"repo_path"`
	Title          string `json:"title"`
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	Agent          string `json:"agent"`
	Status         string `json:"status"`
	Active         bool   `json:"active"`
	TurnID         string `json:"turn_id"`
	QueuedCount    int    `json:"queued_count"`
	QueuePaused    bool   `json:"queue_paused"`
	WaitingInput   bool   `json:"waiting_input"`
	WorktreeBranch string `json:"worktree_branch"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

func buildCLIChatSessionInfo(ctx context.Context, b *t3engine.Backend, e cliChatSessionEntry) cliChatSessionInfo {
	s := e.session
	turn := b.ActiveTurn(s.ID)
	questions, permissions := pendingFromActiveTurn(turn)
	queued := 0
	if items, err := b.ListQueue(ctx, s.ID); err == nil {
		queued = len(items)
	}
	status := "idle"
	if turn.Active {
		status = "active"
	}
	turnID := ""
	if turn.Active {
		turnID = turn.TurnID
	}
	return cliChatSessionInfo{
		SessionID:      s.ID,
		BoardID:        e.board.ID,
		ProjectID:      e.project.ID,
		RepoPath:       e.repoPath(),
		Title:          strings.TrimSpace(s.Title),
		Provider:       strings.TrimSpace(s.Provider),
		Model:          strings.TrimSpace(s.Model),
		Agent:          strings.TrimSpace(s.Agent),
		Status:         status,
		Active:         turn.Active,
		TurnID:         turnID,
		QueuedCount:    queued,
		QueuePaused:    s.QueuePaused,
		WaitingInput:   len(questions) > 0 || len(permissions) > 0,
		WorktreeBranch: strings.TrimSpace(s.WorktreeBranch),
		CreatedAt:      strings.TrimSpace(s.CreatedAt),
		UpdatedAt:      cliSessionUpdatedAt(s),
	}
}

// POST /v1/cli/chat/list
type cliChatListRequest struct {
	RepoPath   string `json:"repo_path"`
	All        bool   `json:"all"`
	ActiveOnly bool   `json:"active_only"`
	Limit      int    `json:"limit"`
}

func (a *App) cliChatList(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatListRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	if !req.All && strings.TrimSpace(req.RepoPath) == "" {
		return cliChatErrMsg(http.StatusBadRequest, "repo_path is required unless all is true")
	}
	ctx := a.cliCtx()
	entries, err := collectCLIChatSessions(ctx, b, req.All, req.RepoPath)
	if err != nil {
		return cliChatErr(http.StatusInternalServerError, err)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	out := make([]cliChatSessionInfo, 0, len(entries))
	for _, e := range entries {
		info := buildCLIChatSessionInfo(ctx, b, e)
		if req.ActiveOnly && !info.Active {
			continue
		}
		out = append(out, info)
		if len(out) >= limit {
			break
		}
	}
	return http.StatusOK, map[string]any{"ok": true, "sessions": out}
}

// POST /v1/cli/chat/status
type cliChatStatusRequest struct {
	SessionID string `json:"session_id"`
	RepoPath  string `json:"repo_path"`
}

type cliChatSessionStatus struct {
	cliChatSessionInfo
	LastMessageRole    string `json:"last_message_role"`
	LastMessagePreview string `json:"last_message_preview"`
	PendingQuestions   []any  `json:"pending_questions"`
	PendingPermissions []any  `json:"pending_permissions"`
}

type cliChatStatusResponse struct {
	OK      bool                 `json:"ok"`
	Session cliChatSessionStatus `json:"session"`
}

func (a *App) cliChatStatus(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatStatusRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	ctx := a.cliCtx()
	sid := strings.TrimSpace(req.SessionID)
	var entry cliChatSessionEntry
	if sid != "" {
		sess, err := b.GetSession(ctx, sid)
		if err != nil {
			return cliChatErr(http.StatusNotFound, err)
		}
		if sess == nil {
			return cliChatErrMsg(http.StatusNotFound, "session not found")
		}
		entry = sessionEntryFor(b, *sess, nil, nil)
	} else {
		if strings.TrimSpace(req.RepoPath) == "" {
			return cliChatErrMsg(http.StatusBadRequest, "session_id or repo_path is required")
		}
		entries, err := collectCLIChatSessions(ctx, b, false, req.RepoPath)
		if err != nil {
			return cliChatErr(http.StatusInternalServerError, err)
		}
		if len(entries) == 0 {
			return cliChatErrMsg(http.StatusNotFound, "no chat sessions found for repo_path")
		}
		entry = entries[0]
	}
	info := buildCLIChatSessionInfo(ctx, b, entry)
	turn := b.ActiveTurn(entry.session.ID)
	questions, permissions := pendingFromActiveTurn(turn)
	role, preview := lastCLIChatMessage(ctx, b, entry.session.ID)
	return http.StatusOK, cliChatStatusResponse{
		OK: true,
		Session: cliChatSessionStatus{
			cliChatSessionInfo: info,
			LastMessageRole:    role,
			LastMessagePreview: preview,
			PendingQuestions:   questions,
			PendingPermissions: permissions,
		},
	}
}

func sessionEntryFor(
	b *t3engine.Backend,
	sess canvasapi.ACPSession,
	projByID map[string]canvasapi.Project,
	projByRepo map[string]canvasapi.Project,
) cliChatSessionEntry {
	entry := cliChatSessionEntry{session: sess}
	if strings.TrimSpace(sess.BoardID) != "" {
		if bd, err := canvasapi.GetBoard(sess.BoardID); err == nil {
			entry.board = bd
			if projByID != nil {
				if p, ok := projByID[bd.ProjectID]; ok {
					entry.project = p
					return entry
				}
			}
			if p, perr := canvasapi.GetProject(bd.ProjectID); perr == nil {
				entry.project = p
				return entry
			}
		}
	}
	if b != nil {
		if store := b.MetaStore(); store != nil {
			if meta, merr := store.Get(sess.ID); merr == nil && strings.TrimSpace(meta.RepoPath) != "" {
				repo := strings.TrimSpace(meta.RepoPath)
				if projByRepo != nil {
					if p, ok := projByRepo[normalizeCLIRepoPath(repo)]; ok {
						entry.project = p
						return entry
					}
				}
				entry.project = canvasapi.Project{RepoPath: &repo}
			}
		}
	}
	return entry
}

func lastCLIChatMessage(ctx context.Context, b *t3engine.Backend, sessionID string) (role, preview string) {
	msgs, err := b.History(ctx, sessionID, -1)
	if err != nil || len(msgs) == 0 {
		return "", ""
	}
	last := msgs[len(msgs)-1]
	role = strings.TrimSpace(last.Role)
	body := strings.TrimSpace(last.Body)
	runes := []rune(body)
	if len(runes) > 200 {
		body = string(runes[:200]) + "…"
	}
	return role, body
}

// POST /v1/cli/chat/cancel
type cliChatCancelRequest struct {
	SessionID string `json:"session_id"`
	Hard      bool   `json:"hard"`
}

func (a *App) cliChatCancel(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	if _, berr := a.Chat.requireT3(); berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatCancelRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	sid := strings.TrimSpace(req.SessionID)
	if sid == "" {
		return cliChatErrMsg(http.StatusBadRequest, "session_id is required")
	}
	var err error
	if req.Hard {
		err = a.Chat.Cancel(sid)
	} else {
		err = a.Chat.Interrupt(sid)
	}
	if err != nil {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "unknown session") || strings.Contains(err.Error(), "not found") {
			status = http.StatusNotFound
		}
		return cliChatErr(status, err)
	}
	return http.StatusOK, map[string]any{"ok": true, "session_id": sid, "hard": req.Hard}
}

// POST /v1/cli/chat/logs
type cliChatLogsRequest struct {
	SessionID string `json:"session_id"`
	RepoPath  string `json:"repo_path"`
	Limit     int    `json:"limit"`
}

func (a *App) cliChatLogs(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatLogsRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	ctx := a.cliCtx()
	sid := strings.TrimSpace(req.SessionID)
	if sid == "" {
		if strings.TrimSpace(req.RepoPath) == "" {
			return cliChatErrMsg(http.StatusBadRequest, "session_id or repo_path is required")
		}
		entries, err := collectCLIChatSessions(ctx, b, false, req.RepoPath)
		if err != nil {
			return cliChatErr(http.StatusInternalServerError, err)
		}
		if len(entries) == 0 {
			return cliChatErrMsg(http.StatusNotFound, "no chat sessions found for repo_path")
		}
		sid = entries[0].session.ID
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	msgs, err := b.History(ctx, sid, limit)
	if err != nil {
		return cliChatErr(http.StatusNotFound, err)
	}
	msgs = nonNilSlice(msgs)
	return http.StatusOK, map[string]any{
		"ok":         true,
		"session_id": sid,
		"messages":   msgs,
		"logs":       msgs,
	}
}

// POST /v1/cli/chat/models
type cliChatModelsRequest struct {
	Provider string `json:"provider"`
}

func (a *App) cliChatModels(body []byte) (int, any) {
	if a == nil || a.Chat == nil {
		return cliChatErrMsg(http.StatusServiceUnavailable, "chat service is unavailable")
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		return cliChatErr(http.StatusServiceUnavailable, berr)
	}
	var req cliChatModelsRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	ctx := a.cliCtx()
	cards, err := b.ACPDiscovery(ctx)
	if err != nil {
		return cliChatErr(http.StatusInternalServerError, err)
	}
	catalog := canvasapi.CLIChatCatalog{Providers: []canvasapi.CLIChatProviderOption{}}
	if settings, serr := b.GetServerSettings(ctx); serr == nil && settings.DefaultModelSelection != nil {
		if dp := t3engine.NormalizeToFabrikProvider(settings.DefaultModelSelection.InstanceID); dp != "" {
			catalog.DefaultProvider = dp
			catalog.DefaultModel = strings.TrimSpace(settings.DefaultModelSelection.Model)
		}
	}
	if catalog.DefaultProvider == "" {
		for _, card := range cards {
			if card.Enabled && card.Installed {
				catalog.DefaultProvider = card.Provider
				catalog.DefaultModel = strings.TrimSpace(card.DefaultModel)
				break
			}
		}
		if catalog.DefaultProvider == "" && len(cards) > 0 {
			catalog.DefaultProvider = cards[0].Provider
			catalog.DefaultModel = strings.TrimSpace(cards[0].DefaultModel)
		}
	}
	filter := strings.ToLower(strings.TrimSpace(req.Provider))
	for _, card := range cards {
		if filter != "" && strings.ToLower(strings.TrimSpace(card.Provider)) != filter {
			continue
		}
		models := make([]canvasapi.CLIChatModelOption, 0, len(card.AvailableModels))
		for _, m := range card.AvailableModels {
			id := strings.TrimSpace(m.ID)
			if id == "" {
				continue
			}
			name := strings.TrimSpace(m.Label)
			if name == "" {
				name = id
			}
			models = append(models, canvasapi.CLIChatModelOption{ID: id, Name: name})
		}
		isDefault := catalog.DefaultProvider != "" && strings.EqualFold(catalog.DefaultProvider, card.Provider)
		if catalog.DefaultProvider == "" {
			isDefault = card.IsDefault
		}
		catalog.Providers = append(catalog.Providers, canvasapi.CLIChatProviderOption{
			ID:           card.Provider,
			Name:         card.Provider,
			Enabled:      card.Enabled,
			IsDefault:    isDefault,
			DefaultModel: strings.TrimSpace(card.DefaultModel),
			Models:       models,
		})
	}
	catalog.Providers = nonNilSlice(catalog.Providers)
	return http.StatusOK, map[string]any{
		"ok":               true,
		"default_provider": catalog.DefaultProvider,
		"default_model":    catalog.DefaultModel,
		"providers":        catalog.Providers,
		"catalog":          catalog,
	}
}

// POST /v1/cli/chat/stream
type cliChatStreamRequest struct {
	SessionID string `json:"session_id"`
	Follow    bool   `json:"follow"`
}

type cliChatStreamEvent struct {
	kind  string
	patch *CanvasChatPatchEvent
	done  *CanvasChatDoneEvent
	err   *CanvasChatErrorEvent
}

type cliChatStreamPatchLine struct {
	Type      string               `json:"type"`
	SessionID string               `json:"session_id"`
	TurnID    string               `json:"turn_id"`
	BoardID   string               `json:"board_id,omitempty"`
	RepoPath  string               `json:"repo_path,omitempty"`
	Title     string               `json:"title,omitempty"`
	Event     canvasapi.PatchEvent `json:"event"`
	Index     int                  `json:"index"`
}

type cliChatStreamDoneLine struct {
	Type      string   `json:"type"`
	SessionID string   `json:"session_id"`
	TurnID    string   `json:"turn_id,omitempty"`
	BoardID   string   `json:"board_id,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Title     string   `json:"title,omitempty"`
	Replies   []string `json:"replies"`
}

type cliChatStreamErrorLine struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id,omitempty"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Error     string `json:"error"`
	Rejected  bool   `json:"rejected,omitempty"`
}

type cliChatStreamStatusLine struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	Status    string `json:"status"`
	Active    bool   `json:"active,omitempty"`
}

func cliChatStreamEventFor(name string, data any, sid string) (cliChatStreamEvent, bool) {
	switch name {
	case CanvasEventChatPatch:
		switch p := data.(type) {
		case CanvasChatPatchEvent:
			if p.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			cp := p
			return cliChatStreamEvent{kind: "patch", patch: &cp}, true
		case *CanvasChatPatchEvent:
			if p == nil || p.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			cp := *p
			return cliChatStreamEvent{kind: "patch", patch: &cp}, true
		}
	case CanvasEventChatDone:
		switch d := data.(type) {
		case CanvasChatDoneEvent:
			if d.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			cd := d
			return cliChatStreamEvent{kind: "done", done: &cd}, true
		case *CanvasChatDoneEvent:
			if d == nil || d.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			cd := *d
			return cliChatStreamEvent{kind: "done", done: &cd}, true
		}
	case CanvasEventChatError:
		switch e := data.(type) {
		case CanvasChatErrorEvent:
			if e.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			ce := e
			return cliChatStreamEvent{kind: "error", err: &ce}, true
		case *CanvasChatErrorEvent:
			if e == nil || e.SessionID != sid {
				return cliChatStreamEvent{}, false
			}
			ce := *e
			return cliChatStreamEvent{kind: "error", err: &ce}, true
		}
	}
	return cliChatStreamEvent{}, false
}

func (a *App) subscribeCLIChat(emit events.Emitter) (remove func()) {
	if a != nil && a.fan != nil {
		return a.fan.Add(emit)
	}
	return func() {}
}

func writeCLIChatStreamError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
}

func patchDedupeKey(turnID string, index int) string {
	return turnID + "#" + fmt.Sprintf("%d", index)
}

func (a *App) cliChatStream(w http.ResponseWriter, r *http.Request, body []byte) {
	if a == nil || a.Chat == nil {
		writeCLIChatStreamError(w, http.StatusServiceUnavailable, "chat service is unavailable")
		return
	}
	b, berr := a.Chat.requireT3()
	if berr != nil {
		writeCLIChatStreamError(w, http.StatusServiceUnavailable, berr.Error())
		return
	}
	var req cliChatStreamRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		writeCLIChatStreamError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	sid := strings.TrimSpace(req.SessionID)
	if sid == "" {
		writeCLIChatStreamError(w, http.StatusBadRequest, "session_id is required")
		return
	}
	if _, err := b.GetSession(r.Context(), sid); err != nil {
		writeCLIChatStreamError(w, http.StatusNotFound, err.Error())
		return
	}
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	writeLine := func(v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := w.Write(append(raw, '\n')); err != nil {
			return err
		}
		flush()
		return nil
	}

	ctx := r.Context()
	evCh := make(chan cliChatStreamEvent, 256)
	done := make(chan struct{})
	defer close(done)
	emit := events.Func(func(name string, data any) {
		ev, ok := cliChatStreamEventFor(name, data, sid)
		if !ok {
			return
		}
		select {
		case evCh <- ev:
		case <-done:
		case <-ctx.Done():
		}
	})
	remove := a.subscribeCLIChat(emit)
	defer remove()

	// Subscribe first, then snapshot: any event between the two shows up in both and is deduped below.
	turn := b.ActiveTurn(sid)
	seen := map[string]bool{}
	cutoffTurn := ""
	cutoffIndex := -1
	active := turn.Active
	if active {
		cutoffTurn = turn.TurnID
		cutoffIndex = turn.LastIndex
		for i, ev := range turn.Events {
			key := patchDedupeKey(turn.TurnID, i)
			if seen[key] {
				continue
			}
			seen[key] = true
			line := cliChatStreamPatchLine{
				Type:      "patch",
				SessionID: sid,
				TurnID:    turn.TurnID,
				Event:     ev,
				Index:     i,
			}
			if err := writeLine(line); err != nil {
				return
			}
		}
	}

	handleEvent := func(ev cliChatStreamEvent) (stop bool, err error) {
		switch ev.kind {
		case "patch":
			p := ev.patch
			if cutoffTurn != "" && p.TurnID == cutoffTurn && p.Index <= cutoffIndex {
				return false, nil
			}
			key := patchDedupeKey(p.TurnID, p.Index)
			if seen[key] {
				return false, nil
			}
			seen[key] = true
			line := cliChatStreamPatchLine{
				Type:      "patch",
				SessionID: sid,
				TurnID:    p.TurnID,
				BoardID:   p.BoardID,
				RepoPath:  p.RepoPath,
				Title:     p.Title,
				Event:     p.Event,
				Index:     p.Index,
			}
			return false, writeLine(line)
		case "done":
			d := ev.done
			line := cliChatStreamDoneLine{
				Type:      "done",
				SessionID: sid,
				TurnID:    d.TurnID,
				BoardID:   d.BoardID,
				RepoPath:  d.RepoPath,
				Title:     d.Title,
				Replies:   nonNilSlice(d.Replies),
			}
			if werr := writeLine(line); werr != nil {
				return true, werr
			}
			return !req.Follow, nil
		case "error":
			e := ev.err
			line := cliChatStreamErrorLine{
				Type:      "error",
				SessionID: sid,
				TurnID:    e.TurnID,
				BoardID:   e.BoardID,
				RepoPath:  e.RepoPath,
				Title:     e.Title,
				Error:     e.Error,
				Rejected:  e.Rejected,
			}
			if werr := writeLine(line); werr != nil {
				return true, werr
			}
			return !req.Follow, nil
		}
		return false, nil
	}

	waitEvents := func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-evCh:
				stop, err := handleEvent(ev)
				if err != nil || stop {
					return
				}
			}
		}
	}

	if active {
		waitEvents()
		return
	}

	wait := cliChatStreamActiveWait
	if wait <= 0 {
		wait = 2 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	liveMode := false
	for !liveMode {
		select {
		case <-ctx.Done():
			return
		case ev := <-evCh:
			stop, err := handleEvent(ev)
			if err != nil || stop {
				return
			}
			liveMode = true
		case <-ticker.C:
			if b.ActiveTurn(sid).Active || cliChatTurnPending(sid) {
				liveMode = true
			}
		case <-timer.C:
			// Drain events that were already queued before deciding there is nothing to follow.
			for drained := false; !drained; {
				select {
				case ev := <-evCh:
					stop, err := handleEvent(ev)
					if err != nil || stop {
						return
					}
					liveMode = true
				default:
					drained = true
				}
			}
			if liveMode {
				break
			}
			if req.Follow {
				liveMode = true
				break
			}
			if b.ActiveTurn(sid).Active || cliChatTurnPending(sid) {
				liveMode = true
				break
			}
			if lastBody, ok := lastAssistantBody(ctx, b, sid); ok {
				_ = writeLine(cliChatStreamDoneLine{
					Type:      "done",
					SessionID: sid,
					Replies:   []string{lastBody},
				})
				return
			}
			_ = writeLine(cliChatStreamStatusLine{Type: "status", SessionID: sid, Status: "idle"})
			return
		}
	}
	waitEvents()
}

func lastAssistantBody(ctx context.Context, b *t3engine.Backend, sessionID string) (string, bool) {
	msgs, err := b.History(ctx, sessionID, 5)
	if err != nil {
		return "", false
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if strings.EqualFold(strings.TrimSpace(msgs[i].Role), "assistant") {
			if body := strings.TrimSpace(msgs[i].Body); body != "" {
				return body, true
			}
		}
	}
	return "", false
}

// POST /v1/cli/gui/window
type cliGUIWindowRequest struct {
	Action   string `json:"action"`
	RepoPath string `json:"repo_path"`
}

func (a *App) cliChatWindow(body []byte) (int, any) {
	var req cliGUIWindowRequest
	if err := decodeCLIChatBody(body, &req); err != nil {
		return cliChatErr(http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "status"
	}
	switch action {
	case "focus", "show":
		if repo := strings.TrimSpace(req.RepoPath); repo != "" {
			proj, board, err := canvasapi.EnsureProjectBoardForRepo(a.cliCtx(), repo)
			if err != nil {
				return cliChatErr(http.StatusBadRequest, err)
			}
			repoPath := repo
			if proj.RepoPath != nil && strings.TrimSpace(*proj.RepoPath) != "" {
				repoPath = strings.TrimSpace(*proj.RepoPath)
			}
			a.handleOpenChat(OpenChatPayload{RepoPath: repoPath, BoardID: board.ID, Focus: true})
		} else {
			a.showMainWindow()
		}
	case "hide":
		if a != nil && a.windowHide != nil {
			a.windowHide()
		}
	case "status":
	default:
		return cliChatErrMsg(http.StatusBadRequest, fmt.Sprintf("unknown window action %q", req.Action))
	}
	visible := false
	if a != nil && a.windowVisible != nil {
		visible = a.windowVisible()
	}
	focused := false
	if a != nil && a.Desktop != nil {
		focused = a.Desktop.IsWindowFocused()
	}
	background := false
	if a != nil {
		background = a.backgroundMode.Load()
	}
	return http.StatusOK, map[string]any{
		"ok":              true,
		"action":          action,
		"focused":         focused,
		"visible":         visible,
		"background_mode": background,
		"version":         GetAppVersion(),
		"pid":             os.Getpid(),
	}
}
