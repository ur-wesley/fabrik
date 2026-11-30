// Package ui holds lipgloss styles and interactive confirms.
package ui

import (
	"flag"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
)

var (
	// Step renders "==> ..." section headers.
	//nolint:gochecknoglobals // shared lipgloss style, intentionally package-level and read-only.
	Step = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	// OK renders success lines.
	//nolint:gochecknoglobals // shared lipgloss style, intentionally package-level and read-only.
	OK = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("2"))
	// Warn renders advisory lines.
	//nolint:gochecknoglobals // shared lipgloss style, intentionally package-level and read-only.
	Warn = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	// Err renders failure lines.
	//nolint:gochecknoglobals // shared lipgloss style, intentionally package-level and read-only.
	Err = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
	// Dim renders hints.
	//nolint:gochecknoglobals // shared lipgloss style, intentionally package-level and read-only.
	Dim = lipgloss.NewStyle().Faint(true)
)

// Confirm asks a yes/no question via huh. yes=true (from --yes/--non-interactive)
// skips the prompt. Non-TTY stdin defaults to yes so pipes never hang.
// Running under `go test` or CI automatically defaults to yes to avoid interactive hangs.
func Confirm(question string, yes bool) bool {
	if yes {
		return true
	}
	if flag.Lookup("test.v") != nil || os.Getenv("CI") != "" {
		return true
	}
	if f, err := os.Stdin.Stat(); err == nil && (f.Mode()&os.ModeCharDevice) == 0 {
		return true
	}
	confirm := true
	form := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title(question).Value(&confirm)))
	if err := form.Run(); err != nil {
		return false
	}
	return confirm
}

// defaultApps returns the canonical app list for non-interactive selection.
func defaultApps() []string { return append([]string(nil), apps.All...) }

// SelectApps prompts the user to select which apps should be supported.
// If yes=true or non-interactive/CI/test/piped stdin, it returns defaults or all apps.
func SelectApps(defaults []string, yes bool) ([]string, error) {
	if yes || flag.Lookup("test.v") != nil || os.Getenv("CI") != "" {
		if len(defaults) > 0 {
			return defaults, nil
		}
		return defaultApps(), nil
	}
	if f, err := os.Stdin.Stat(); err == nil && (f.Mode()&os.ModeCharDevice) == 0 {
		if len(defaults) > 0 {
			return defaults, nil
		}
		return defaultApps(), nil
	}

	selected := defaults
	if len(selected) == 0 {
		selected = defaultApps()
	}

	options := make([]huh.Option[string], 0, len(apps.All))
	for _, a := range apps.All {
		options = append(options, huh.NewOption(apps.DisplayName(a), a))
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title("Which apps should Fabrik support?").
				Options(options...).
				Value(&selected),
		),
	)
	if err := form.Run(); err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("at least one app must be selected")
	}
	return selected, nil
}

// Header prints a blank line plus "==> text".
func Header(out *os.File, text string) {
	//nolint:errcheck // best-effort CLI output; write failures have no handler.
	fmt.Fprintln(out, "")
	//nolint:errcheck // best-effort CLI output; write failures have no handler.
	fmt.Fprintln(out, Step.Render("==> "+text))
}

// Line prints a plain line.
func Line(out *os.File, text string) {
	//nolint:errcheck // best-effort CLI output; write failures have no handler.
	fmt.Fprintln(out, text)
}
