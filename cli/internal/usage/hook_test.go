package usage

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHookQuestion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_USAGE", "off")

	in := bytes.NewBufferString(`{"prompt":"hello world"}`)
	require.NoError(t, Hook(context.Background(), "cursor", "beforeSubmitPrompt", in))
}

func TestHookSkipsFabrikMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_USAGE", "off")

	in := bytes.NewBufferString(`{"tool_name":"issue_ready","mcp_server":"fabrik"}`)
	require.NoError(t, Hook(context.Background(), "cursor", "postToolUse", in))
}

func TestHookInvalidHost(t *testing.T) {
	err := Hook(context.Background(), "unknown", "x", strings.NewReader("{}"))
	require.Error(t, err)
}

func TestHookRejectsOversizedPayload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_USAGE", "off")

	oversized := bytes.NewReader([]byte(`{"prompt":"` +
		strings.Repeat("a", maxHookPayloadBytes) + `"}`))
	err := Hook(context.Background(), "cursor", "beforeSubmitPrompt", oversized)
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds")
}

func TestHookAcceptsExactPayloadBoundary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_USAGE", "off")

	prefix := `{"prompt":"`
	suffix := `"}`
	payload := prefix + strings.Repeat("a", maxHookPayloadBytes-len(prefix)-len(suffix)) + suffix
	require.Len(t, payload, maxHookPayloadBytes)
	require.NoError(t, Hook(context.Background(), "cursor", "beforeSubmitPrompt", strings.NewReader(payload)))
}
