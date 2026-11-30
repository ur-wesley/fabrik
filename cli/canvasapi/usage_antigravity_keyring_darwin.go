//go:build darwin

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
	out, err := exec.CommandContext(ctx, "security", "find-generic-password", "-s", "gemini:antigravity", "-a", "antigravity", "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
