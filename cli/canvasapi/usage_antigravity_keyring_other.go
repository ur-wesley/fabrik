//go:build !windows && !darwin

package canvasapi

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func readSystemAntigravityKeyring(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, "secret-tool", "lookup", "service", "gemini:antigravity", "account", "antigravity",
	)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// deleteSystemAntigravityKeyring clears the "gemini:antigravity" secret-tool
// entry. An absent entry is not an error.
func deleteSystemAntigravityKeyring(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, "secret-tool", "clear", "service", "gemini:antigravity", "account", "antigravity",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.ToLower(strings.TrimSpace(string(out)) + " " + err.Error())
	if strings.Contains(msg, "not found") || strings.Contains(msg, "no such") ||
		strings.Contains(msg, "does not exist") || strings.Contains(msg, "executable file not found") {
		return nil
	}
	return err
}
