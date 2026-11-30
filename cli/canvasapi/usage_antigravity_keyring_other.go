//go:build !windows && !darwin

package canvasapi

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func readSystemAntigravityKeyring() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "secret-tool", "lookup", "service", "gemini:antigravity", "account", "antigravity").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
