package canvasacp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func claudeTestLine(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func writeClaudeTestTranscript(t *testing.T, path string, lines ...string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600))
}

func readClaudeTestTranscript(t *testing.T, path string) []map[string]any {
	t.Helper()
	entries, err := readClaudeTranscript(path)
	require.NoError(t, err)
	return entries
}

func TestClaudeTranscriptPathSlug(t *testing.T) {
	cfg := t.TempDir()
	path := claudeTranscriptPath(cfg, `C:\Arbeit\fabrik`, "sess-1")
	assert.Equal(t, filepath.Join(cfg, "projects", "C--Arbeit-fabrik", "sess-1.jsonl"), path)
	assert.Equal(t, "-home-u-proj", claudeProjectSlug("/home/u/proj"))

	envCfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", envCfg)
	assert.Equal(t, filepath.Join(envCfg, "projects", "-repo", "s2.jsonl"),
		claudeTranscriptPath("", "/repo", "s2"))
	assert.Equal(t, "", claudeTranscriptPath(cfg, "", "s1"))
	assert.Equal(t, "", claudeTranscriptPath(cfg, "/repo", ""))
}

func TestFindClaudeCompactionCutBalanced(t *testing.T) {
	entries := []map[string]any{
		claudeTestLine(t, map[string]any{
			"type": "user", "uuid": "u1",
			"message": map[string]any{"role": "user", "content": "hello"},
		}),
		claudeTestLine(t, map[string]any{
			"type": "assistant", "uuid": "a1",
			"message": map[string]any{
				"role": "assistant", "stop_reason": "end_turn",
				"content": []any{map[string]any{"type": "text", "text": "hi"}},
			},
		}),
		claudeTestLine(t, map[string]any{
			"type": "assistant", "uuid": "a2",
			"message": map[string]any{
				"role": "assistant", "stop_reason": "tool_use",
				"content": []any{map[string]any{"type": "tool_use", "id": "t1", "name": "Bash"}},
			},
		}),
		claudeTestLine(t, map[string]any{
			"type": "user", "uuid": "u2",
			"message": map[string]any{
				"role":    "user",
				"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "t1"}},
			},
		}),
	}
	cut, idx, ok := findClaudeCompactionCut(entries)
	require.True(t, ok)
	assert.Equal(t, "u2", cut)
	assert.Equal(t, 3, idx)

	// An unmatched tool_use in the tail rejects every cut point.
	unbalanced := append(append([]map[string]any(nil), entries...), claudeTestLine(t, map[string]any{
		"type": "assistant", "uuid": "a3",
		"message": map[string]any{
			"role": "assistant", "stop_reason": "tool_use",
			"content": []any{map[string]any{"type": "tool_use", "id": "t2", "name": "Bash"}},
		},
	}))
	_, _, ok = findClaudeCompactionCut(unbalanced)
	assert.False(t, ok)

	// Sidechain entries are ignored when walking backward.
	withSidechain := append(append([]map[string]any(nil), entries[:2]...), claudeTestLine(t, map[string]any{
		"type": "assistant", "uuid": "side", "isSidechain": true,
		"message": map[string]any{
			"role": "assistant", "stop_reason": "end_turn",
			"content": []any{map[string]any{"type": "text", "text": "subagent"}},
		},
	}))
	cut, idx, ok = findClaudeCompactionCut(withSidechain)
	require.True(t, ok)
	assert.Equal(t, "a1", cut)
	assert.Equal(t, 1, idx)
}

func TestClaudePrepareCompaction(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	opts := AdapterOptions{Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir}}
	fake := &exec.Fake{Path: map[string]bool{"claude": true}}
	a := NewClaudeAdapterWithOptions(fake, opts)
	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Model:             "sonnet",
		Agent:             "general",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "src-1",
	}
	a.sessions[h.ID] = h
	runtimeDir, _, _, err := a.runtimeFor(ctx, h)
	require.NoError(t, err)

	sourcePath := claudeTranscriptPath(cfgDir, repo, "src-1")
	writeClaudeTestTranscript(t, sourcePath,
		`{"type":"user","uuid":"u1","message":{"role":"user","content":"hello"}}`,
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn",`+
			`"content":[{"type":"text","text":"hi"}],`+
			`"usage":{"input_tokens":1000,"cache_read_input_tokens":50000,"cache_creation_input_tokens":10000}}}`,
	)
	streamOut := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"fork-1"}`,
		`{"type":"system","subtype":"compact_boundary","session_id":"fork-1",` +
			`"compact_metadata":{"trigger":"manual","pre_tokens":185000}}`,
		`{"type":"result","subtype":"success","session_id":"fork-1","is_error":false,"result":"",` +
			`"usage":{"input_tokens":1200,"output_tokens":10}}`,
	}, "\n") + "\n"
	args := claudePreparedCompactArgs(h, runtimeDir)
	fake.Outputs = map[string]string{fakeCmdKey("claude", args): streamOut}

	prepared, err := a.PrepareCompaction(ctx, h)
	require.NoError(t, err)
	require.NotNil(t, prepared)
	assert.Equal(t, "fork-1", prepared.NativeThreadID)
	assert.Equal(t, "src-1", prepared.SourceNativeThreadID)
	assert.Equal(t, "a1", prepared.CutPoint)
	assert.Equal(t, 185_000, prepared.TokensAtCut)
	assert.Equal(t, 1200, prepared.AfterTokenCount)
	require.NotEmpty(t, fake.Calls)
	assert.Contains(t, fake.Calls[0], "--resume src-1")
	assert.Contains(t, fake.Calls[0], "--fork-session")
	assert.Contains(t, fake.Calls[0], "-p /compact")
}

func TestClaudePrepareCompactionFallsBackOnMissingOrBadTranscript(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, AdapterOptions{
		Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir},
	})
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo, ProviderSessionID: "missing",
	}
	a.sessions[h.ID] = h
	prepared, err := a.PrepareCompaction(ctx, h)
	require.NoError(t, err)
	assert.Nil(t, prepared)

	badPath := claudeTranscriptPath(cfgDir, repo, "missing")
	writeClaudeTestTranscript(t, badPath, `{not json`)
	prepared, err = a.PrepareCompaction(ctx, h)
	require.NoError(t, err)
	assert.Nil(t, prepared)
}

func TestClaudeApplyPreparedCompactionReplaysCompletedTail(t *testing.T) {
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	opts := AdapterOptions{Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir}}
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, opts)
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo, ProviderSessionID: "src-1",
	}
	a.sessions[h.ID] = h

	sourcePath := claudeTranscriptPath(cfgDir, repo, "src-1")
	writeClaudeTestTranscript(t, sourcePath,
		`{"type":"user","uuid":"u1","message":{"role":"user","content":"earlier prompt"}}`,
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn",`+
			`"content":[{"type":"text","text":"done"}]}}`,
		`{"type":"assistant","uuid":"a2","message":{"role":"assistant","stop_reason":"tool_use",`+
			`"content":[{"type":"tool_use","id":"t9","name":"Bash"}]}}`,
		`{"type":"user","uuid":"u2","message":{"role":"user",`+
			`"content":[{"type":"tool_result","tool_use_id":"t9","content":"ok"}]}}`,
	)
	copyPath := claudeTranscriptPath(cfgDir, repo, "fork-1")
	writeClaudeTestTranscript(t, copyPath,
		`{"type":"summary","summary":"compacted"}`,
		`{"type":"assistant","uuid":"copy-head","sessionId":"fork-1","message":{"role":"assistant",`+
			`"stop_reason":"end_turn","content":[{"type":"text","text":"summary"}]}}`,
		`{"type":"last-prompt","sessionId":"fork-1","prompt":"old prompt"}`,
	)

	prepared := PreparedCompaction{
		NativeThreadID: "fork-1", SourceNativeThreadID: "src-1", CutPoint: "a1",
	}
	got, err := a.ApplyPreparedCompaction(ctx, h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "fork-1", got)

	a.mu.Lock()
	stored := a.sessions[h.ID]
	a.mu.Unlock()
	assert.Equal(t, "fork-1", stored.ProviderSessionID)

	entries := readClaudeTestTranscript(t, copyPath)
	require.Len(t, entries, 5)
	head := entries[1]
	assert.Equal(t, "copy-head", claudeEntryUUID(head))

	firstTail := entries[3]
	secondTail := entries[4]
	firstUUID := claudeEntryUUID(firstTail)
	secondUUID := claudeEntryUUID(secondTail)
	assert.NotEmpty(t, firstUUID)
	assert.NotEmpty(t, secondUUID)
	assert.NotEqual(t, firstUUID, secondUUID)
	assert.NotEqual(t, "a2", firstUUID)
	assert.NotEqual(t, "u2", secondUUID)
	assert.Equal(t, "copy-head", firstTail["parentUuid"])
	assert.Equal(t, firstUUID, secondTail["parentUuid"])
	assert.Equal(t, "fork-1", firstTail["sessionId"])
	assert.Equal(t, "fork-1", secondTail["sessionId"])
	forked, ok := firstTail["forkedFrom"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "src-1", forked["sessionId"])
	assert.Equal(t, "a2", forked["messageUuid"])
	forked2, ok := secondTail["forkedFrom"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "u2", forked2["messageUuid"])

	for _, e := range entries {
		if claudeEntryType(e) == "last-prompt" {
			assert.Equal(t, "earlier prompt", e["prompt"])
			assert.Equal(t, "fork-1", e["sessionId"])
		}
	}
}

func TestClaudeApplyPreparedCompactionFailsSafeOnAnomalies(t *testing.T) {
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	opts := AdapterOptions{Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir}}
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, opts)
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo, ProviderSessionID: "src-1",
	}
	a.sessions[h.ID] = h
	prepared := PreparedCompaction{
		NativeThreadID: "fork-1", SourceNativeThreadID: "src-1", CutPoint: "a1",
	}

	// Missing source returns "", nil.
	got, err := a.ApplyPreparedCompaction(ctx, h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "", got)

	sourcePath := claudeTranscriptPath(cfgDir, repo, "src-1")
	copyPath := claudeTranscriptPath(cfgDir, repo, "fork-1")
	writeClaudeTestTranscript(t, copyPath,
		`{"type":"assistant","uuid":"copy-head","sessionId":"fork-1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	// Unbalanced tail (tool_use without tool_result) fails safe.
	writeClaudeTestTranscript(t, sourcePath,
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
		`{"type":"assistant","uuid":"a2","message":{"role":"assistant","stop_reason":"tool_use",`+
			`"content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}`,
	)
	before, err := os.ReadFile(copyPath)
	require.NoError(t, err)
	got, err = a.ApplyPreparedCompaction(ctx, h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "", got)
	after, err := os.ReadFile(copyPath)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "failed apply must not touch copy")

	// A tail UUID that already exists in the copy is a duplicate anomaly.
	writeClaudeTestTranscript(t, sourcePath,
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
		`{"type":"assistant","uuid":"dup-1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	writeClaudeTestTranscript(t, copyPath,
		`{"type":"assistant","uuid":"dup-1","sessionId":"fork-1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	got, err = a.ApplyPreparedCompaction(ctx, h, prepared)
	require.NoError(t, err)
	assert.Equal(t, "", got)

	a.mu.Lock()
	stored := a.sessions[h.ID]
	a.mu.Unlock()
	assert.Equal(t, "src-1", stored.ProviderSessionID, "failed apply must not switch sessions")
}

func TestClaudeApplyPreparedCompactionEmptyTailSwitchesSession(t *testing.T) {
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, AdapterOptions{
		Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir},
	})
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo, ProviderSessionID: "src-1",
	}
	a.sessions[h.ID] = h
	writeClaudeTestTranscript(t, claudeTranscriptPath(cfgDir, repo, "src-1"),
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	writeClaudeTestTranscript(t, claudeTranscriptPath(cfgDir, repo, "fork-1"),
		`{"type":"assistant","uuid":"copy-head","sessionId":"fork-1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	got, err := a.ApplyPreparedCompaction(ctx, h, PreparedCompaction{
		NativeThreadID: "fork-1", SourceNativeThreadID: "src-1", CutPoint: "a1",
	})
	require.NoError(t, err)
	assert.Equal(t, "fork-1", got)
	a.mu.Lock()
	assert.Equal(t, "fork-1", a.sessions[h.ID].ProviderSessionID)
	a.mu.Unlock()
}

func TestClaudeDiscardPreparedCompaction(t *testing.T) {
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, AdapterOptions{
		Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir},
	})
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo,
	}
	copyPath := claudeTranscriptPath(cfgDir, repo, "fork-1")
	writeClaudeTestTranscript(t, copyPath, `{"type":"summary","summary":"x"}`)
	require.NoError(t, a.DiscardPreparedCompaction(ctx, h, PreparedCompaction{NativeThreadID: "fork-1"}))
	_, err := os.Stat(copyPath)
	assert.True(t, os.IsNotExist(err))
	// Discarding again is a best-effort no-op.
	require.NoError(t, a.DiscardPreparedCompaction(ctx, h, PreparedCompaction{NativeThreadID: "fork-1"}))
}

func TestWriteClaudeTranscriptReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	require.NoError(t, writeClaudeTranscript(path, []map[string]any{
		{"type": "summary", "summary": "first"},
	}))
	require.NoError(t, writeClaudeTranscript(path, []map[string]any{
		{"type": "summary", "summary": "second"},
		{"type": "assistant", "uuid": "a1"},
	}))
	entries := readClaudeTestTranscript(t, path)
	require.Len(t, entries, 2)
	assert.Equal(t, "second", entries[0]["summary"])
	leftovers, err := filepath.Glob(filepath.Join(dir, ".transcript-*.tmp"))
	require.NoError(t, err)
	assert.Empty(t, leftovers, "no temp file left after a successful write")

	// A target that cannot be replaced fails and cleans up its temp file.
	targetDir := filepath.Join(dir, "blocked.jsonl")
	require.NoError(t, os.Mkdir(targetDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, "keep"), []byte("x"), 0o600))
	werr := writeClaudeTranscript(targetDir, []map[string]any{
		{"type": "summary", "summary": "x"},
	})
	require.Error(t, werr)
	leftovers, err = filepath.Glob(filepath.Join(dir, ".transcript-*.tmp"))
	require.NoError(t, err)
	assert.Empty(t, leftovers, "no temp file left after a failed write")
}

func TestClaudeApplyPreparedCompactionSkipsSidechainAndMetadataParent(t *testing.T) {
	ctx := context.Background()
	cfgDir := t.TempDir()
	repo := t.TempDir()
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, AdapterOptions{
		Env: map[string]string{"CLAUDE_CONFIG_DIR": cfgDir},
	})
	h := SessionHandle{
		ID: "claude-1", Provider: ProviderClaude, BoardID: "b", Model: "sonnet",
		RepoPath: repo, ProviderSessionID: "src-1",
	}
	a.sessions[h.ID] = h

	writeClaudeTestTranscript(t, claudeTranscriptPath(cfgDir, repo, "src-1"),
		`{"type":"assistant","uuid":"a1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
		`{"type":"assistant","uuid":"a2","message":{"role":"assistant","stop_reason":"end_turn"}}`,
	)
	writeClaudeTestTranscript(t, claudeTranscriptPath(cfgDir, repo, "fork-1"),
		`{"type":"assistant","uuid":"copy-head","sessionId":"fork-1","message":{"role":"assistant","stop_reason":"end_turn"}}`,
		`{"type":"assistant","uuid":"side-1","isSidechain":true,"sessionId":"fork-1",`+
			`"message":{"role":"assistant","stop_reason":"end_turn"}}`,
		`{"type":"summary","uuid":"meta-1","summary":"metadata","sessionId":"fork-1"}`,
	)
	got, err := a.ApplyPreparedCompaction(ctx, h, PreparedCompaction{
		NativeThreadID: "fork-1", SourceNativeThreadID: "src-1", CutPoint: "a1",
	})
	require.NoError(t, err)
	require.Equal(t, "fork-1", got)

	entries := readClaudeTestTranscript(t, claudeTranscriptPath(cfgDir, repo, "fork-1"))
	var rewritten map[string]any
	for _, e := range entries {
		id := claudeEntryUUID(e)
		if id == "" || id == "copy-head" || id == "side-1" || id == "meta-1" {
			continue
		}
		rewritten = e
		break
	}
	require.NotNil(t, rewritten)
	assert.Equal(t, "copy-head", rewritten["parentUuid"],
		"rewritten tail must attach to the last chain entry, not sidechain or metadata")
}

func TestClaudeCompactionThreshold(t *testing.T) {
	a := NewClaudeAdapterWithOptions(&exec.Fake{}, AdapterOptions{AutoCompactWindow: 500_000})
	h := SessionHandle{ID: "s1", Provider: ProviderClaude, Model: "claude-sonnet-4-6[1m]"}
	assert.Equal(t, 467_000, a.CompactionThreshold(h))

	a.SetOptions(AdapterOptions{})
	assert.Equal(t, 967_000, a.CompactionThreshold(h))
	a.sessions["s2"] = SessionHandle{ID: "s2", Provider: ProviderClaude, Model: "sonnet"}
	assert.Equal(t, 167_000, a.CompactionThreshold(SessionHandle{ID: "s2", Provider: ProviderClaude}))
}
