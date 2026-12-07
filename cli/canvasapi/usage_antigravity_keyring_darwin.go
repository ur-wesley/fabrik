//go:build darwin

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
		ctx, "security", "find-generic-password", "-s", "gemini:antigravity", "-a", "antigravity", "-w",
	)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// deleteSystemAntigravityKeyring removes the "gemini:antigravity" keychain
// item. A missing item is not an error.
func deleteSystemAntigravityKeyring(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, "security", "delete-generic-password", "-s", "gemini:antigravity", "-a", "antigravity",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.ToLower(strings.TrimSpace(string(out)) + " " + err.Error())
	if strings.Contains(msg, "could not be found") || strings.Contains(msg, "not found") ||
		strings.Contains(msg, "no such") || strings.Contains(msg, "does not exist") {
		return nil
	}
	return err
}
