package canvasacp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	execpkg "github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestCursorRunArgsTrustBeforePrompt(t *testing.T) {
	h := SessionHandle{BoardID: "b1", Model: "m1"}
	args := cursorRunArgs(h, "hi", `C:\plugin`, `C:\ws`)
	require.NotEmpty(t, args)
	assert.Equal(t, "--trust", args[0])
	idxP := indexOf(args, "-p")
	idxTrust := indexOf(args, "--trust")
	require.GreaterOrEqual(t, idxP, 0)
	require.GreaterOrEqual(t, idxTrust, 0)
	assert.Less(t, idxTrust, idxP)
}

func indexOf(ss []string, s string) int {
	for i, v := range ss {
		if v == s {
			return i
		}
	}
	return -1
}

func TestResolveCursorAgentFromVersionsDir(t *testing.T) {
	root := t.TempDir()
	ver := filepath.Join(root, "versions", "2026.11.13-eacade1")
	require.NoError(t, os.MkdirAll(ver, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(ver, "node.exe"), []byte("stub"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(ver, "index.js"), []byte("stub"), 0o644))
	shim := filepath.Join(root, "cursor-agent.cmd")
	require.NoError(t, os.WriteFile(shim, []byte("@echo off"), 0o644))

	node, index, ok := resolveCursorAgentNode(shim)
	require.True(t, ok)
	assert.Equal(t, filepath.Join(ver, "node.exe"), node)
	assert.Equal(t, filepath.Join(ver, "index.js"), index)
}

func TestCursorStreamExecUsesFakeRunnerName(t *testing.T) {
	name, prefix := cursorStreamExec(&execpkg.Fake{}, "cursor-agent")
	assert.Equal(t, "cursor-agent", name)
	assert.Nil(t, prefix)
}

func TestParseCursorVersionKeyHandlesSameDayBuildTimestamps(t *testing.T) {
	older, err := parseCursorVersionKey("2026.12.01-08-15-00-aaaa111")
	require.NoError(t, err)
	newer, err := parseCursorVersionKey("2026.12.01-14-30-05-bbbb222")
	require.NoError(t, err)
	legacy, err := parseCursorVersionKey("2026.11.22-e9042b2")
	require.NoError(t, err)
	assert.Greater(t, newer, older)
	assert.Greater(t, older, legacy)
}

func TestCursorAuthEnvBridgesGrokBuildToken(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	got := cursorAuthEnv([]string{"GROK_BUILD_AUTH_TOKEN=secret-123"})
	require.Contains(t, got, "GROK_BUILD_AUTH_TOKEN=secret-123")
	require.Contains(t, got, "CURSOR_AUTH_TOKEN=secret-123")
}

func TestCursorAuthEnvDoesNotOverrideExistingToken(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	got := cursorAuthEnv([]string{"GROK_BUILD_AUTH_TOKEN=secret-123", "CURSOR_AUTH_TOKEN=keep-me"})
	require.Contains(t, got, "CURSOR_AUTH_TOKEN=keep-me")
	count := 0
	for _, e := range got {
		if k, _, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "CURSOR_AUTH_TOKEN") {
			count++
		}
	}
	assert.Equal(t, 1, count)
}

func TestCursorAuthEnvRespectsOsEnvironToken(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "os-token")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	got := cursorAuthEnv([]string{"GROK_BUILD_AUTH_TOKEN=secret-123"})
	for _, e := range got {
		if k, _, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "CURSOR_AUTH_TOKEN") {
			t.Fatalf("must not append when os.Environ already has CURSOR_AUTH_TOKEN, got %v", got)
		}
	}
}

func TestCursorAuthEnvBridgesFromOsEnviron(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "os-grok-456")
	got := cursorAuthEnv(nil)
	require.Contains(t, got, "CURSOR_AUTH_TOKEN=os-grok-456")
}

func TestCursorAuthEnvNoTokenNoChange(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	got := cursorAuthEnv([]string{"FOO=bar"})
	assert.Equal(t, []string{"FOO=bar"}, got)
	assert.Nil(t, cursorAuthEnv(nil))
}

func TestCursorModelListArgsFiltersGlobalFlags(t *testing.T) {
	extra := []string{
		"--model", "foo",
		"--sandbox", "disabled",
		"--mode", "ask",
		"--trust",
		"--api-key", "k1",
		"--auth-token=tok2",
		"-e", "https://ep.example.com",
		"--endpoint=https://ep2.example.com",
		"-H", "X-A: 1",
		"--header=X-B: 2",
		"-k",
		"--insecure",
		"stray-positional",
	}
	got := cursorModelListArgs(extra, "models")
	want := []string{
		"--api-key", "k1",
		"--auth-token=tok2",
		"-e", "https://ep.example.com",
		"--endpoint=https://ep2.example.com",
		"-H", "X-A: 1",
		"--header=X-B: 2",
		"-k",
		"--insecure",
		"models",
	}
	assert.Equal(t, want, got)
}

func TestCursorModelListArgsEmpty(t *testing.T) {
	assert.Equal(t, []string{"models"}, cursorModelListArgs(nil, "models"))
	assert.Equal(t, []string{"--list-models"}, cursorModelListArgs([]string{"--model", "x"}, "--list-models"))
}
