package trimproxy

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// multiTurnToolPayload builds a realistic agent conversation: several turns of
// tool results (large log blobs) plus text, and the same query on every turn so
// the compression cache is exercisable.
func multiTurnToolPayload(turns int, query string) []byte {
	doc := map[string]any{
		"model":  "claude-sonnet-4",
		"system": "You are a coding agent.",
	}
	msgs := make([]any, 0, turns*2+1)
	for t := 0; t < turns; t++ {
		body := strings.Builder{}
		for i := 0; i < 120; i++ {
			if i == 77 {
				body.WriteString("ERROR: database connection refused on port 5432 in internal/store/db.go\n")
				continue
			}
			fmt.Fprintf(&body, "2026-11-30T10:%02d:%02dZ INFO worker heartbeat ok processed=%d queue=0\n", i%60, t%60, i)
		}
		msgs = append(msgs,
			map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "text", "text": fmt.Sprintf("running step %d", t)},
			}},
			map[string]any{"role": "user", "content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": fmt.Sprintf("toolu_%d", t), "content": body.String()},
			}},
		)
	}
	msgs = append(msgs, map[string]any{"role": "user", "content": []any{
		map[string]any{"type": "text", "text": query},
	}})
	doc["messages"] = msgs
	out, err := json.Marshal(doc)
	if err != nil {
		//nolint:forbidigo // benchmark payload builder fails fast if marshal breaks.
		panic(err)
	}
	return out
}

func TestBlockCacheReusesCompressedHistory(t *testing.T) {
	m := NewManager()
	cfg := Config{InEnabled: true, OutEnabled: true, InMode: "balanced", OutMode: "full"}
	query := "why did the database connection get refused?"
	body := multiTurnToolPayload(4, query)

	first, changed := m.rewriteJSONBody("/v1/messages", body, cfg)
	require.True(t, changed, "first pass must trim tool results")
	require.NotEmpty(t, first)
	cachedAfterFirst := m.cache.len()
	require.Greater(t, cachedAfterFirst, 0)

	hitsBefore := m.cache.hits.Load()
	second, changed := m.rewriteJSONBody("/v1/messages", body, cfg)
	require.True(t, changed)
	assert.Equal(t, string(first), string(second), "a cached rewrite must be byte-identical")
	assert.Equal(t, hitsBefore+4, m.cache.hits.Load(), "every resent tool result must hit the cache")
	assert.Equal(t, cachedAfterFirst, m.cache.len())

	// A different query is a different compression and must re-run trim2.
	hitsBeforeThird := m.cache.hits.Load()
	third, changed := m.rewriteJSONBody("/v1/messages", multiTurnToolPayload(4, "which port is broken?"), cfg)
	require.True(t, changed)
	assert.NotEqual(t, string(first), string(third))
	assert.Equal(t, hitsBeforeThird, m.cache.hits.Load(), "a new query must not reuse cached output")
}

func TestRewriteJSONBodySkipsParseWithoutWork(t *testing.T) {
	m := NewManager()

	// No compression and no directive: nothing to parse.
	noTools := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hello"}]}`)
	if out, ok := m.rewriteJSONBody("/v1/chat/completions", noTools, Config{}); ok || out != nil {
		t.Fatalf("disabled config must not rewrite")
	}

	// Compression on, but no tool result anywhere: skip the map round-trip.
	if out, ok := m.rewriteJSONBody("/v1/chat/completions", noTools,
		Config{InEnabled: true, InMode: "balanced"}); ok || out != nil {
		t.Fatalf("request without tool results must not be rewritten")
	}

	// Output directive only, already injected: skip the map round-trip too.
	withDirective := []byte(`{"model":"gpt-4o","messages":[{"role":"system","content":"` +
		cavemanMarker + `full] be terse"}]}`)
	if out, ok := m.rewriteJSONBody("/v1/chat/completions", withDirective,
		Config{OutEnabled: true, OutMode: "full"}); ok || out != nil {
		t.Fatalf("already-injected directive must not be rewritten")
	}
}

func BenchmarkRewriteMultiTurnAnthropicInOut(b *testing.B) {
	m := NewManager()
	cfg := Config{InEnabled: true, OutEnabled: true, InMode: "balanced", OutMode: "full"}
	body := multiTurnToolPayload(6, "why did the database connection get refused?")
	// Prime the cache so the benchmark measures the steady-state multi-turn hit.
	m.rewriteJSONBody("/v1/messages", body, cfg)
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for range b.N {
		m.rewriteJSONBody("/v1/messages", body, cfg)
	}
}

func BenchmarkRewriteMultiTurnAnthropicTrimOnly(b *testing.B) {
	m := NewManager()
	cfg := Config{InEnabled: true, InMode: "balanced"}
	body := multiTurnToolPayload(6, "why did the database connection get refused?")
	m.rewriteJSONBody("/v1/messages", body, cfg)
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for range b.N {
		m.rewriteJSONBody("/v1/messages", body, cfg)
	}
}

func BenchmarkRewriteMultiTurnOutputOnlyInjected(b *testing.B) {
	m := NewManager()
	cfg := Config{OutEnabled: true, OutMode: "full"}
	body := multiTurnToolPayload(6, "why did the database connection get refused?")
	first, ok := m.rewriteJSONBody("/v1/messages", body, cfg)
	if !ok {
		b.Fatal("first pass must inject the directive")
	}
	b.SetBytes(int64(len(first)))
	b.ResetTimer()
	for range b.N {
		m.rewriteJSONBody("/v1/messages", first, cfg)
	}
}

func BenchmarkRewriteMultiTurnCacheMiss(b *testing.B) {
	m := NewManager()
	// Two ways only: every block lookup below misses, so trim2 runs each time.
	m.cache = newBlockCache(2, defaultBlockCacheBytes)
	cfg := Config{InEnabled: true, OutEnabled: true, InMode: "balanced", OutMode: "full"}
	const variants = 8
	bodies := make([][]byte, variants)
	for i := range bodies {
		bodies[i] = multiTurnToolPayload(6, fmt.Sprintf("why did attempt %d fail with a refused connection?", i))
	}
	b.SetBytes(int64(len(bodies[0])))
	b.ResetTimer()
	for i := range b.N {
		m.rewriteJSONBody("/v1/messages", bodies[i%variants], cfg)
	}
}

func BenchmarkRewriteInEnabledNoToolResults(b *testing.B) {
	m := NewManager()
	cfg := Config{InEnabled: true, InMode: "balanced"}
	body := []byte(`{"model":"gpt-4o","messages":[{"role":"user","content":"hello there"}]}`)
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for range b.N {
		m.rewriteJSONBody("/v1/chat/completions", body, cfg)
	}
}
