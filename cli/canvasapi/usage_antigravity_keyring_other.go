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
