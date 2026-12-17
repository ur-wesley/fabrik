package canvasacp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// claudeDefaultConfigDir resolves the Claude Code config directory from
// CLAUDE_CONFIG_DIR or the default ~/.claude location.
func claudeDefaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".claude")
	}
	return ""
}

// claudeConfigDirFrom resolves the Claude Code config directory from an
// adapter's env overrides, then CLAUDE_CONFIG_DIR / ~/.claude.
func claudeConfigDirFrom(opts AdapterOptions) string {
	if len(opts.Env) > 0 {
		if v := strings.TrimSpace(opts.Env["CLAUDE_CONFIG_DIR"]); v != "" {
			return v
		}
	}
	return claudeDefaultConfigDir()
}

func (a *ClaudeAdapter) claudeConfigDir() string {
	return claudeConfigDirFrom(a.optionsSnapshot())
}

// claudeProjectSlug encodes a working directory the way Claude Code names its
// per-project transcript folder: every non-alphanumeric rune becomes '-'.
func claudeProjectSlug(workDir string) string {
	workDir = strings.TrimSpace(workDir)
	if workDir == "" {
		return ""
	}
	var sb strings.Builder
	for _, r := range workDir {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
			continue
		}
		sb.WriteByte('-')
	}
	return sb.String()
}

// claudeTranscriptPath returns projects/<slug>/<sessionID>.jsonl under the
// Claude config dir. It returns "" when any path component is missing.
func claudeTranscriptPath(configDir, workDir, sessionID string) string {
	configDir = strings.TrimSpace(configDir)
	if configDir == "" {
		configDir = claudeDefaultConfigDir()
	}
	workDir = strings.TrimSpace(workDir)
	sessionID = strings.TrimSpace(sessionID)
	if configDir == "" || workDir == "" || sessionID == "" {
		return ""
	}
	slug := claudeProjectSlug(workDir)
	if slug == "" {
		return ""
	}
	return filepath.Join(configDir, "projects", slug, sessionID+".jsonl")
}

func claudeEntryType(e map[string]any) string {
	s, _ := e["type"].(string)
	return strings.ToLower(strings.TrimSpace(s))
}

func claudeEntryUUID(e map[string]any) string {
	s, _ := e["uuid"].(string)
	return strings.TrimSpace(s)
}

func claudeEntryIsSidechain(e map[string]any) bool {
	b, ok := e["isSidechain"].(bool)
	return ok && b
}

func claudeEntryChain(e map[string]any) bool {
	switch claudeEntryType(e) {
	case "user", "assistant", "attachment", "system":
		return true
	default:
		return false
	}
}

func claudeEntryMessage(e map[string]any) map[string]any {
	m, _ := e["message"].(map[string]any)
	return m
}

func claudeContentBlocks(e map[string]any) []any {
	msg := claudeEntryMessage(e)
	if msg == nil {
		return nil
	}
	blocks, _ := msg["content"].([]any)
	return blocks
}

func claudeEntryToolUses(e map[string]any) []string {
	var out []string
	for _, raw := range claudeContentBlocks(e) {
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := block["type"].(string)
		if !strings.EqualFold(strings.TrimSpace(typ), "tool_use") {
			continue
		}
		id, _ := block["id"].(string)
		out = append(out, strings.TrimSpace(id))
	}
	return out
}

func claudeEntryToolResults(e map[string]any) []string {
	var out []string
	for _, raw := range claudeContentBlocks(e) {
		block, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := block["type"].(string)
		if !strings.EqualFold(strings.TrimSpace(typ), "tool_result") {
			continue
		}
		id, _ := block["tool_use_id"].(string)
		out = append(out, strings.TrimSpace(id))
	}
	return out
}

func claudeEntryStopReason(e map[string]any) string {
	if msg := claudeEntryMessage(e); msg != nil {
		if s, ok := msg["stop_reason"].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if s, ok := e["stop_reason"].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// claudeEntryCompleted reports whether a chain entry is a finished boundary:
// a user tool_result entry or an assistant entry whose turn did not end waiting
// for a tool_use result.
func claudeEntryCompleted(e map[string]any) bool {
	switch claudeEntryType(e) {
	case "user":
		return len(claudeEntryToolResults(e)) > 0
	case "assistant":
		return !strings.EqualFold(claudeEntryStopReason(e), "tool_use")
	default:
		return false
	}
}

// claudeTailBalanced reports whether the tool_use ids and tool_result ids in
// entries are matched one-to-one.
func claudeTailBalanced(entries []map[string]any) bool {
	uses := map[string]int{}
	results := map[string]int{}
	for _, e := range entries {
		if !claudeEntryChain(e) || claudeEntryIsSidechain(e) {
			continue
		}
		for _, id := range claudeEntryToolUses(e) {
			if id == "" {
				return false
			}
			uses[id]++
		}
		for _, id := range claudeEntryToolResults(e) {
			if id == "" {
				return false
			}
			results[id]++
		}
	}
	if len(uses) != len(results) {
		return false
	}
	for id, n := range uses {
		if n != 1 || results[id] != 1 {
			return false
		}
	}
	return true
}

// findClaudeCompactionCut walks backward to the last completed, non-sidechain
// chain entry whose following tail has balanced tool_use/tool_result pairs.
func findClaudeCompactionCut(entries []map[string]any) (string, int, bool) {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if !claudeEntryChain(e) || claudeEntryIsSidechain(e) {
			continue
		}
		uuid := claudeEntryUUID(e)
		if uuid == "" || !claudeEntryCompleted(e) {
			continue
		}
		if !claudeTailBalanced(entries[i+1:]) {
			continue
		}
		return uuid, i, true
	}
	return "", -1, false
}

// readClaudeTranscript reads a Claude Code JSONL transcript. It returns an
// error on unreadable files or malformed lines so callers can fall back.
func readClaudeTranscript(path string) ([]map[string]any, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("empty transcript path")
	}
	//nolint:gosec // G304: path is resolved from the operator's Claude config dir.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []map[string]any
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry == nil {
			if err == nil {
				err = errors.New("null transcript entry")
			}
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func writeClaudeTranscript(path string, entries []map[string]any) error {
	var sb strings.Builder
	for _, e := range entries {
		raw, err := json.Marshal(e)
		if err != nil {
			return err
		}
		sb.Write(raw)
		sb.WriteByte('\n')
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".transcript-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		//nolint:errcheck,gosec // best-effort temp cleanup after a failed write.
		_ = os.Remove(tmpPath)
	}
	if _, werr := tmp.WriteString(sb.String()); werr != nil {
		//nolint:errcheck,gosec // best-effort close after a failed write.
		_ = tmp.Close()
		cleanup()
		return werr
	}
	if serr := tmp.Sync(); serr != nil {
		//nolint:errcheck,gosec // best-effort close after a failed sync.
		_ = tmp.Close()
		cleanup()
		return serr
	}
	if cerr := tmp.Close(); cerr != nil {
		cleanup()
		return cerr
	}
	if rerr := os.Rename(tmpPath, path); rerr != nil {
		cleanup()
		return rerr
	}
	return nil
}

// claudeLastUserPrompt extracts the last plain user text prompt from entries.
func claudeLastUserPrompt(entries []map[string]any) string {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if claudeEntryType(e) != "user" || claudeEntryIsSidechain(e) {
			continue
		}
		msg := claudeEntryMessage(e)
		if msg == nil {
			continue
		}
		if text, ok := msg["content"].(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
		for _, raw := range claudeContentBlocks(e) {
			block, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := block["type"].(string)
			if !strings.EqualFold(strings.TrimSpace(typ), "text") {
				continue
			}
			if text, _ := block["text"].(string); strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text)
			}
		}
	}
	return ""
}

// updateClaudeLastPrompt refreshes any last-prompt metadata entry present on
// the copy transcript. It reports whether anything changed.
func updateClaudeLastPrompt(entries []map[string]any, prompt, copyID string) bool {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return false
	}
	changed := false
	for _, e := range entries {
		typ := claudeEntryType(e)
		subtype, _ := e["subtype"].(string)
		if typ == "last-prompt" || typ == "last_prompt" || typ == "lastprompt" ||
			strings.EqualFold(strings.TrimSpace(subtype), "last-prompt") {
			updated := false
			for _, key := range []string{"prompt", "text", "lastPrompt", "last-prompt", "value", "content"} {
				if _, ok := e[key]; ok {
					e[key] = prompt
					updated = true
				}
			}
			if !updated {
				e["prompt"] = prompt
			}
			if _, ok := e["sessionId"]; ok {
				e["sessionId"] = copyID
			}
			if _, ok := e["session_id"]; ok {
				e["session_id"] = copyID
			}
			changed = true
			continue
		}
		for _, key := range []string{"last-prompt", "lastPrompt"} {
			if _, ok := e[key]; ok {
				e[key] = prompt
				changed = true
			}
		}
	}
	return changed
}

// claudeCompletedTail extracts completed chain entries after cutIndex. It
// returns ok=false on duplicate or unbalanced tool calls or missing UUIDs.
func claudeCompletedTail(entries []map[string]any, cutIndex int) ([]map[string]any, bool) {
	var out []map[string]any
	seen := map[string]bool{}
	for i := cutIndex + 1; i < len(entries); i++ {
		e := entries[i]
		if !claudeEntryChain(e) || claudeEntryIsSidechain(e) {
			continue
		}
		uuid := claudeEntryUUID(e)
		if uuid == "" || seen[uuid] {
			return nil, false
		}
		seen[uuid] = true
		out = append(out, e)
	}
	if len(out) > 0 && !claudeEntryCompleted(out[len(out)-1]) {
		return nil, false
	}
	if !claudeTailBalanced(out) {
		return nil, false
	}
	return out, true
}

func newClaudeUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func freshClaudeUUID(used map[string]bool) (string, error) {
	for i := 0; i < 16; i++ {
		id, err := newClaudeUUID()
		if err != nil {
			return "", err
		}
		if !used[id] {
			used[id] = true
			return id, nil
		}
	}
	return "", errors.New("could not allocate a fresh uuid")
}

// estimateClaudeTranscriptTokens reads the last assistant usage entry's context
// size (input + cache read + cache write).
func estimateClaudeTranscriptTokens(entries []map[string]any) int {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if claudeEntryType(e) != "assistant" || claudeEntryIsSidechain(e) {
			continue
		}
		msg := claudeEntryMessage(e)
		if msg == nil {
			continue
		}
		rawUsage, ok := msg["usage"]
		if !ok || rawUsage == nil {
			continue
		}
		raw, err := json.Marshal(rawUsage)
		if err != nil {
			continue
		}
		tm, ok := parseTokenMetrics(raw)
		if !ok {
			continue
		}
		total := int(tm.in + tm.cacheRead + tm.cacheWrite)
		if total > 0 {
			return total
		}
	}
	return 0
}

func (a *ClaudeAdapter) claudeTranscriptWorkDir(ctx context.Context, h SessionHandle) (string, error) {
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		return rp, nil
	}
	a.mu.Lock()
	slot, ok := a.runtime[h.ID]
	a.mu.Unlock()
	if ok && strings.TrimSpace(slot.workspace) != "" {
		return slot.workspace, nil
	}
	_, ws, _, err := a.runtimeFor(ctx, h)
	if err != nil {
		return "", err
	}
	return ws, nil
}

func (a *ClaudeAdapter) claudeProviderSessionID(handle SessionHandle) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if psid := strings.TrimSpace(handle.ProviderSessionID); psid != "" {
		return psid
	}
	if stored, ok := a.sessions[handle.ID]; ok {
		return strings.TrimSpace(stored.ProviderSessionID)
	}
	return ""
}

// claudePreparedCompactArgs builds the headless fork-compaction command. The
// slash command opens the prompt so Claude executes /compact natively.
func claudePreparedCompactArgs(h SessionHandle, runtimeDir string) []string {
	var args []string
	if runtimeDir != "" {
		args = append(args,
			"--plugin-dir", runtimeDir,
			"--mcp-config", filepath.Join(runtimeDir, "mcp.json"),
		)
	}
	if model := strings.TrimSpace(h.Model); model != "" && !strings.EqualFold(model, "default") {
		args = append(args, "--model", model)
	}
	args = append(args,
		"--resume", strings.TrimSpace(h.ProviderSessionID),
		"--fork-session",
		"--output-format", "stream-json",
		"--verbose",
		"-p", "/compact",
	)
	return args
}

// PrepareCompaction forks the source Claude session, runs /compact on the
// fork, and returns the new thread id plus token estimates. Any unsupported or
// unrecognized transcript shape returns (nil, nil) so callers fall back to a
// blocking /compact.
//
//nolint:nilerr // prepared compaction is best-effort; errors fall back to no prepared state.
func (a *ClaudeAdapter) PrepareCompaction(
	ctx context.Context, handle SessionHandle,
) (*PreparedCompaction, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sourceID := a.claudeProviderSessionID(handle)
	if sourceID == "" {
		return nil, nil
	}
	runtimeDir, workspace, env, err := a.runtimeFor(ctx, handle)
	if err != nil {
		return nil, nil
	}
	ws := claudeWorkspace(handle, workspace)
	configDir := a.claudeConfigDir()
	sourcePath := claudeTranscriptPath(configDir, ws, sourceID)
	sourceEntries, err := readClaudeTranscript(sourcePath)
	if err != nil {
		return nil, nil
	}
	cutUUID, _, ok := findClaudeCompactionCut(sourceEntries)
	if !ok {
		return nil, nil
	}

	h := handle
	h.ProviderSessionID = sourceID
	opts := a.optionsSnapshot()
	args := claudePreparedCompactArgs(h, runtimeDir)
	mergedEnv := append(append([]string(nil), env...), opts.envSlice()...)
	if opts.AutoCompactWindow > 0 {
		mergedEnv = append(mergedEnv,
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW="+strconv.Itoa(opts.AutoCompactWindow))
	}
	var (
		forkID      string
		preTokens   int
		afterTokens int
	)
	runErr := parseACPStreamLive(streamExecRequest{
		runner: a.runner, ctx: ctx, dir: ws, bin: a.binName(),
		env: mergedEnv, args: args, provider: ProviderClaude,
	}, func(ev PatchEvent) error {
		if forkID == "" && strings.TrimSpace(ev.ProviderSessionID) != "" {
			forkID = strings.TrimSpace(ev.ProviderSessionID)
		}
		if ev.PreCompactTokens > 0 {
			preTokens = ev.PreCompactTokens
		}
		if ev.ContextTokens > 0 {
			afterTokens = ev.ContextTokens
		}
		return nil
	})
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, nil
	}
	if forkID == "" || forkID == sourceID {
		return nil, nil
	}
	if preTokens == 0 {
		preTokens = estimateClaudeTranscriptTokens(sourceEntries)
	}
	if afterTokens == 0 {
		if forkEntries, ferr := readClaudeTranscript(
			claudeTranscriptPath(configDir, ws, forkID)); ferr == nil {
			afterTokens = estimateClaudeTranscriptTokens(forkEntries)
		}
	}
	return &PreparedCompaction{
		NativeThreadID:       forkID,
		SourceNativeThreadID: sourceID,
		CutPoint:             cutUUID,
		TokensAtCut:          preTokens,
		AfterTokenCount:      afterTokens,
	}, nil
}

// ApplyPreparedCompaction replays completed source entries that happened past
// the cut into the forked copy and switches the session to the forked thread.
// Any anomaly returns ("", nil) so callers fall back to a blocking /compact.
//
//nolint:nilerr // applying prepared compaction is best-effort; errors fall back to live compaction.
func (a *ClaudeAdapter) ApplyPreparedCompaction(
	ctx context.Context, handle SessionHandle, prepared PreparedCompaction,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	sourceID := strings.TrimSpace(prepared.SourceNativeThreadID)
	copyID := strings.TrimSpace(prepared.NativeThreadID)
	cutPoint := strings.TrimSpace(prepared.CutPoint)
	if sourceID == "" || copyID == "" || cutPoint == "" {
		return "", nil
	}
	a.mu.Lock()
	_, sessionExists := a.sessions[handle.ID]
	a.mu.Unlock()
	if !sessionExists {
		return "", nil
	}
	workDir, err := a.claudeTranscriptWorkDir(ctx, handle)
	if err != nil || strings.TrimSpace(workDir) == "" {
		return "", nil
	}
	configDir := a.claudeConfigDir()
	sourcePath := claudeTranscriptPath(configDir, workDir, sourceID)
	copyPath := claudeTranscriptPath(configDir, workDir, copyID)
	if sourcePath == "" || copyPath == "" {
		return "", nil
	}
	sourceEntries, err := readClaudeTranscript(sourcePath)
	if err != nil {
		return "", nil
	}
	copyEntries, err := readClaudeTranscript(copyPath)
	if err != nil || len(copyEntries) == 0 {
		return "", nil
	}

	cutIndex := -1
	for i, e := range sourceEntries {
		if claudeEntryUUID(e) == cutPoint {
			cutIndex = i
			break
		}
	}
	if cutIndex < 0 {
		return "", nil
	}
	tail, ok := claudeCompletedTail(sourceEntries, cutIndex)
	if !ok {
		return "", nil
	}

	usedUUIDs := map[string]bool{}
	for _, e := range copyEntries {
		if id := claudeEntryUUID(e); id != "" {
			usedUUIDs[id] = true
		}
	}
	for _, e := range tail {
		if usedUUIDs[claudeEntryUUID(e)] {
			return "", nil
		}
	}
	parent := ""
	for i := len(copyEntries) - 1; i >= 0; i-- {
		e := copyEntries[i]
		if !claudeEntryChain(e) || claudeEntryIsSidechain(e) {
			continue
		}
		if id := claudeEntryUUID(e); id != "" {
			parent = id
			break
		}
	}
	if parent == "" {
		return "", nil
	}
	rewritten := make([]map[string]any, 0, len(tail))
	for _, e := range tail {
		sourceUUID := claudeEntryUUID(e)
		fresh, uerr := freshClaudeUUID(usedUUIDs)
		if uerr != nil {
			return "", nil
		}
		clone := make(map[string]any, len(e)+4)
		for k, v := range e {
			clone[k] = v
		}
		clone["uuid"] = fresh
		clone["parentUuid"] = parent
		clone["sessionId"] = copyID
		clone["forkedFrom"] = map[string]any{
			"sessionId":   sourceID,
			"messageUuid": sourceUUID,
		}
		rewritten = append(rewritten, clone)
		parent = fresh
	}

	lastPrompt := claudeLastUserPrompt(sourceEntries)
	if lastPrompt == "" {
		lastPrompt = claudeLastUserPrompt(tail)
	}
	promptUpdated := updateClaudeLastPrompt(copyEntries, lastPrompt, copyID)
	finalEntries := make([]map[string]any, 0, len(copyEntries)+len(rewritten))
	finalEntries = append(finalEntries, copyEntries...)
	finalEntries = append(finalEntries, rewritten...)
	if len(rewritten) > 0 || promptUpdated {
		if werr := writeClaudeTranscript(copyPath, finalEntries); werr != nil {
			return "", nil
		}
	}

	a.mu.Lock()
	stored, exists := a.sessions[handle.ID]
	if !exists {
		a.mu.Unlock()
		return "", nil
	}
	stored.ProviderSessionID = copyID
	a.sessions[handle.ID] = stored
	a.mu.Unlock()
	return copyID, nil
}

// DiscardPreparedCompaction removes the forked copy transcript best-effort.
//
//nolint:nilerr // discard is best-effort cleanup.
func (a *ClaudeAdapter) DiscardPreparedCompaction(
	ctx context.Context, handle SessionHandle, prepared PreparedCompaction,
) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	copyID := strings.TrimSpace(prepared.NativeThreadID)
	if copyID == "" {
		return nil
	}
	workDir, err := a.claudeTranscriptWorkDir(ctx, handle)
	if err != nil || strings.TrimSpace(workDir) == "" {
		return nil
	}
	path := claudeTranscriptPath(a.claudeConfigDir(), workDir, copyID)
	if path == "" {
		return nil
	}
	if rerr := os.Remove(path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return nil
	}
	return nil
}

// CompactionThreshold returns the auto-compact threshold for this session.
func (a *ClaudeAdapter) CompactionThreshold(handle SessionHandle) int {
	model := strings.TrimSpace(handle.Model)
	if model == "" {
		a.mu.Lock()
		if stored, ok := a.sessions[handle.ID]; ok {
			model = strings.TrimSpace(stored.Model)
		}
		a.mu.Unlock()
	}
	return claudeAutoCompactThreshold(model, a.optionsSnapshot().AutoCompactWindow)
}
