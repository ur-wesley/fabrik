package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// Best-effort CLI output helpers.
//
// Human-readable stdout/stderr writes cannot meaningfully fail: when the
// output stream is broken the command is already unable to report anything
// useful. These helpers centralize the single //nolint:errcheck allowance so
// call sites stay errcheck-clean (cli/.golangci.yml sets check-blank: true,
// so even `_ = fmt.Fprintf(...)` is flagged).
func writeOut(cmd *cobra.Command, format string, args ...any) {
	//nolint:errcheck // best-effort CLI stdout write
	fmt.Fprintf(cmd.OutOrStdout(), format, args...)
}

func writeOutLn(cmd *cobra.Command, args ...any) {
	//nolint:errcheck // best-effort CLI stdout write
	fmt.Fprintln(cmd.OutOrStdout(), args...)
}

func writeErr(cmd *cobra.Command, format string, args ...any) {
	//nolint:errcheck // best-effort CLI stderr write
	fmt.Fprintf(cmd.ErrOrStderr(), format, args...)
}

func writeOutTo(w io.Writer, format string, args ...any) {
	//nolint:errcheck // best-effort CLI stdout write
	fmt.Fprintf(w, format, args...)
}

func writeOutLnTo(w io.Writer, args ...any) {
	//nolint:errcheck // best-effort CLI stdout write
	fmt.Fprintln(w, args...)
}

// closeQuiet best-effort closes a resource during defer/cleanup.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	//nolint:errcheck,gosec // best-effort close during cleanup
	c.Close()
}

// writeJSONBestEffort encodes v when a prior error is already being returned.
func writeJSONBestEffort(w io.Writer, v any) {
	//nolint:errcheck,gosec // best-effort JSON encode while handling another error
	json.NewEncoder(w).Encode(v)
}

// getBoolFlag returns the flag value or false when lookup fails.
func getBoolFlag(cmd *cobra.Command, name string) bool {
	v, err := cmd.Flags().GetBool(name)
	if err != nil {
		return false
	}
	return v
}

// getIntFlag returns the flag value or 0 when lookup fails.
func getIntFlag(cmd *cobra.Command, name string) int {
	v, err := cmd.Flags().GetInt(name)
	if err != nil {
		return 0
	}
	return v
}

// mustMarkRequired marks a flag required; exits on programming error.
func mustMarkRequired(cmd *cobra.Command, name string) {
	if err := cmd.MarkFlagRequired(name); err != nil {
		log.Fatalf("fabrik: MarkFlagRequired %s: %v", name, err)
	}
}

// stringField safely extracts a string field from a generic map.
func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, ok := m[key].(string)
	if !ok {
		return ""
	}
	return s
}

// openBrowserBestEffort opens a URL in the system browser; failures are ignored.
func openBrowserBestEffort(rawURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		//nolint:gosec // G204: opens local URL in system default browser
		cmd = exec.CommandContext(context.Background(), "rundll32", "url.dll,FileProtocolHandler", rawURL)
		iexec.HideWindow(cmd)
	case "darwin":
		//nolint:gosec // G204: opens local URL in system default browser
		cmd = exec.CommandContext(context.Background(), "open", rawURL)
	default:
		//nolint:gosec // G204: opens local URL in system default browser
		cmd = exec.CommandContext(context.Background(), "xdg-open", rawURL)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("fabrik: open browser: %v", err)
		return
	}
	go func() {
		//nolint:errcheck,gosec // best-effort reap of detached browser launcher process
		cmd.Wait()
	}()
}
