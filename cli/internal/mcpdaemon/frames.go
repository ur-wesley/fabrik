package mcpdaemon

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
)

// The framing helpers mirror mcpserver/stdio.go: one JSON-RPC value per line,
// tolerating a final line without a trailing newline and CRLF line endings.

// readFrame reads one newline-terminated frame. It returns (nil, io.EOF) once
// the stream is exhausted.
func readFrame(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadBytes('\n')
	line = bytes.TrimSuffix(line, []byte{'\n'})
	line = bytes.TrimSuffix(line, []byte{'\r'})
	line = bytes.TrimSpace(line)
	if len(line) == 0 && err != nil {
		return nil, err
	}
	return line, err
}

func ensureNewline(line []byte) []byte {
	if len(line) > 0 && line[len(line)-1] == '\n' {
		return line
	}
	return append(append([]byte(nil), line...), '\n')
}

// frameRequests returns the normalized IDs of JSON-RPC requests (which carry
// both "id" and "method").
func frameRequests(line []byte) []string {
	var out []string
	eachValue(line, func(v map[string]any) {
		id, ok := v["id"]
		if !ok || id == nil {
			return
		}
		if _, ok := v["method"]; !ok {
			return
		}
		out = append(out, idKey(id))
	})
	return out
}

// frameResponses returns the normalized IDs of JSON-RPC responses (which carry
// "id" plus "result" or "error").
func frameResponses(line []byte) []string {
	var out []string
	eachValue(line, func(v map[string]any) {
		id, ok := v["id"]
		if !ok || id == nil {
			return
		}
		if _, ok := v["result"]; !ok {
			if _, ok := v["error"]; !ok {
				return
			}
		}
		out = append(out, idKey(id))
	})
	return out
}

func eachValue(line []byte, fn func(map[string]any)) {
	dec := json.NewDecoder(bytes.NewReader(line))
	for {
		var v map[string]any
		if err := dec.Decode(&v); err != nil {
			return
		}
		fn(v)
	}
}

// idKey normalizes a JSON-RPC id (number or string) for map comparison.
func idKey(id any) string {
	return fmt.Sprintf("%T:%v", id, id)
}

// pendingTracker records outstanding request IDs while stdin is drained. It
// closes drained once EOF has been seen and no ID remains.
type pendingTracker struct {
	pending map[string]bool
	ch      chan struct{}
	once    sync.Once
	mu      sync.Mutex
	eof     bool
}

func newPendingTracker() *pendingTracker {
	return &pendingTracker{pending: map[string]bool{}, ch: make(chan struct{})}
}

func (t *pendingTracker) add(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending[id] = true
}

func (t *pendingTracker) remove(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.pending, id)
	t.checkLocked()
}

func (t *pendingTracker) setEOF() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.eof = true
	t.checkLocked()
}

func (t *pendingTracker) checkLocked() {
	if t.eof && len(t.pending) == 0 {
		t.once.Do(func() { close(t.ch) })
	}
}

func (t *pendingTracker) drained() <-chan struct{} { return t.ch }
