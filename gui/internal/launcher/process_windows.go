//go:build windows

package launcher

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

func isPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), fmt.Sprintf(`"%d"`, pid))
}

func terminatePIDTree(pid int) error {
	runKill := func(force bool) ([]byte, error) {
		args := []string{"/PID", strconv.Itoa(pid), "/T"}
		if force {
			args = append(args, "/F")
		}
		cmd := exec.Command("taskkill", args...)
		proc.HideWindow(cmd)
		return cmd.CombinedOutput()
	}
	if _, err := runKill(false); err == nil {
		return nil
	}
	out, err := runKill(true)
	if err != nil {
		trimmed := strings.TrimSpace(string(out))
		if trimmed != "" {
			return fmt.Errorf("taskkill failed: %s", trimmed)
		}
		return err
	}
	return nil
}
