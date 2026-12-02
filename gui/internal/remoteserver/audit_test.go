package remoteserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestAuditWritesJSONLine(t *testing.T) {
	dir := t.TempDir()
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	audit.Log("device_paired", map[string]any{"device_id": testDeviceID, "name": "laptop"})
	if err := audit.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("line is not JSON: %v", err)
	}
	if rec["event"] != "device_paired" || rec["name"] != "laptop" {
		t.Fatalf("record = %v", rec)
	}
	if at, ok := rec["at"].(string); !ok || at == "" {
		t.Fatalf("record has no at timestamp: %v", rec)
	}
}

func TestAuditNoSecrets(t *testing.T) {
	dir := t.TempDir()
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()

	audit.Log("secret_probe", map[string]any{
		"token":         "fbt_SECRETTOKENVALUE",
		"Device_Token":  "fbt_ANOTHERSECRETVALUE",
		"pairCode":      "fbk-SECRETCODEVALUE",
		"error_code":    "x",
		"Client_SECRET": "shh-secret-value",
		"password":      "hunter2-password-value",
		"name":          "laptop",
	})

	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"SECRETTOKENVALUE", "ANOTHERSECRETVALUE", "SECRETCODEVALUE", "shh-secret-value", "hunter2-password-value"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("audit.log leaked %q: %s", leak, raw)
		}
	}
	for _, key := range []string{"token", "Device_Token", "pairCode", "error_code", "Client_SECRET", "password"} {
		if strings.Contains(string(raw), `"`+key+`"`) {
			t.Fatalf("audit.log kept sensitive key %q: %s", key, raw)
		}
	}
	if !strings.Contains(string(raw), `"name":"laptop"`) {
		t.Fatalf("non-sensitive field dropped: %s", raw)
	}
}

func TestAuditReservedKeysNotOverridden(t *testing.T) {
	dir := t.TempDir()
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	audit.Log("real_event", map[string]any{"event": "forged", "at": "forged-time"})
	audit.Close()

	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["event"] != "real_event" || rec["at"] == "forged-time" {
		t.Fatalf("reserved keys overridden: %v", rec)
	}
}

func TestAuditConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			audit.Log("tick", map[string]any{"i": i})
		}(i)
	}
	wg.Wait()
	audit.Close()

	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != n {
		t.Fatalf("lines = %d, want %d", len(lines), n)
	}
	for _, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("interleaved or corrupt line %q: %v", line, err)
		}
	}
}

func TestAuditAppendsAcrossOpens(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		audit, err := OpenAudit(dir)
		if err != nil {
			t.Fatal(err)
		}
		audit.Log("open", map[string]any{"n": fmt.Sprint(i)})
		audit.Close()
	}
	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(raw), "\n"); got != 2 {
		t.Fatalf("lines = %d, want 2 (append, not truncate)", got)
	}
}

func TestAuditFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not meaningful on Windows")
	}
	dir := t.TempDir()
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	info, err := os.Stat(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("audit.log mode = %o, want 600", got)
	}
}
