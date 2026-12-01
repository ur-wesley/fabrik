package launcher

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

//nolint:gochecknoglobals // process-wide editor table; immutable after init, safe for concurrent reads.
var editorPresetOrder = []struct {
	ID      string
	Label   string
	BinName string
}{
	{"cursor", "Cursor", "cursor"},
	{"vscode", "VS Code", "code"},
	{"zed", "Zed", "zed"},
	{"windsurf", "Windsurf", "windsurf"},
}

// DetectEditors reports known editor presets and whether their CLI is on PATH.
func DetectEditors() []EditorInfo {
	out := make([]EditorInfo, 0, len(editorPresetOrder)+3)
	out = append(out, EditorInfo{ID: "auto", Label: "Auto", Available: true})
	for _, preset := range editorPresetOrder {
		cmd, ok := LookupOnPath(preset.BinName)
		out = append(out, EditorInfo{
			ID:        preset.ID,
			Label:     preset.Label,
			Command:   cmd,
			Available: ok,
		})
	}
	out = append(out, EditorInfo{ID: "system", Label: "System default", Available: true})
	out = append(out, EditorInfo{ID: "custom", Label: "Custom command", Available: true})
	return out
}

// LaunchDetachedCommand starts bin with args detached from the parent process.
func LaunchDetachedCommand(bin string, args []string) error {
	if strings.TrimSpace(bin) == "" {
		return errors.New("binary not found")
	}
	cmd := exec.Command(bin, args...) //nolint:noctx,gosec // detached; caller-validated binary
	return proc.StartDetached(cmd)
}

// OpenDirectory opens the OS file manager at dir.
func OpenDirectory(dir string) error {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return errors.New("empty directory")
	}
	cleaned := repopath.CleanAbs(trimmed)
	if cleaned == "" {
		cleaned = filepath.Clean(repopath.ExpandHome(trimmed))
	}
	fi, err := os.Stat(cleaned)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errors.New("not a directory: " + trimmed)
	}
	switch runtime.GOOS {
	case "windows":
		return openDirInWindowsExplorer(cleaned)
	case "darwin":
		path, ok := LookupOnPath("open")
		if !ok {
			return errors.New("open not found")
		}
		return LaunchDetachedCommand(path, []string{cleaned})
	default:
		path, ok := LookupOnPath("xdg-open")
		if !ok {
			return errors.New("xdg-open not found")
		}
		return LaunchDetachedCommand(path, []string{cleaned})
	}
}

// RevealFile opens the OS file manager revealing/selecting absPath.
func RevealFile(absPath string) error {
	trimmed := strings.TrimSpace(absPath)
	if trimmed == "" {
		return errors.New("empty file path")
	}
	cleaned := repopath.CleanAbs(trimmed)
	if cleaned == "" {
		cleaned = filepath.Clean(repopath.ExpandHome(trimmed))
	}
	fi, err := os.Stat(cleaned)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return OpenDirectory(cleaned)
	}
	switch runtime.GOOS {
	case "windows":
		return revealFileInWindowsExplorer(cleaned)
	case "darwin":
		path, ok := LookupOnPath("open")
		if !ok {
			return errors.New("open not found")
		}
		return LaunchDetachedCommand(path, []string{"-R", cleaned})
	default:
		return OpenDirectory(filepath.Dir(cleaned))
	}
}

// OpenSystemDefault opens a file or URI using the host OS default handler.
func OpenSystemDefault(absPath string) error {
	trimmed := strings.TrimSpace(absPath)
	if trimmed == "" {
		return errors.New("empty path")
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return errors.New("invalid control characters in path")
	}
	target := ""
	if safeURL, urlErr := ValidateExternalURL(trimmed); urlErr == nil {
		target = safeURL
	} else {
		if _, statErr := os.Stat(trimmed); statErr != nil {
			return statErr
		}
		target = filepath.Clean(trimmed)
	}
	switch runtime.GOOS {
	case "windows":
		return openSystemDefaultWindows(target)
	case "darwin":
		path, ok := LookupOnPath("open")
		if !ok {
			return errors.New("open not found")
		}
		return LaunchDetachedCommand(path, []string{target})
	default:
		path, ok := LookupOnPath("xdg-open")
		if !ok {
			return errors.New("xdg-open not found")
		}
		return LaunchDetachedCommand(path, []string{target})
	}
}

// OpenInEditor opens an absolute file path in the configured editor preset or custom command.
func OpenInEditor(absPath string, line, col int, editorPreset, customCmd string) error {
	cleaned := repopath.CleanAbs(absPath)
	if cleaned == "" {
		return errors.New("empty file path")
	}
	preset := strings.ToLower(strings.TrimSpace(editorPreset))
	if preset == "" {
		preset = "auto"
	}
	switch preset {
	case "auto":
		return openEditorAuto(cleaned, line, col)
	case "custom":
		bin, args, err := ExpandCustomArgs(customCmd, cleaned, line, col)
		if err != nil {
			return err
		}
		return LaunchDetachedCommand(bin, args)
	case "system":
		return OpenSystemDefault(cleaned)
	default:
		return openEditorPreset(preset, cleaned, line, col)
	}
}

func openEditorPreset(preset, absPath string, line, col int) error {
	preset = strings.ToLower(strings.TrimSpace(preset))
	switch preset {
	case "cursor", "vscode", "windsurf":
		bin := map[string]string{"cursor": "cursor", "vscode": "code", "windsurf": "windsurf"}[preset]
		path, ok := LookupOnPath(bin)
		if !ok {
			return fmt.Errorf("%s not found on PATH", bin)
		}
		gotoArg := absPath
		if line > 0 {
			gotoArg = fmt.Sprintf("%s:%d", absPath, line)
			if col > 0 {
				gotoArg = fmt.Sprintf("%s:%d:%d", absPath, line, col)
			}
		}
		return LaunchDetachedCommand(path, []string{"--goto", gotoArg})
	case "zed":
		path, ok := LookupOnPath("zed")
		if !ok {
			return errors.New("zed not found on PATH")
		}
		args := []string{absPath}
		if line > 0 {
			arg := fmt.Sprintf("%s:%d", absPath, line)
			if col > 0 {
				arg = fmt.Sprintf("%s:%d:%d", absPath, line, col)
			}
			args = []string{arg}
		}
		return LaunchDetachedCommand(path, args)
	case "system":
		return OpenSystemDefault(absPath)
	default:
		return fmt.Errorf("unknown editor preset %q", preset)
	}
}

func envEditorBin() string {
	for _, key := range []string{"VISUAL", "EDITOR"} {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			continue
		}
		if fields := strings.Fields(v); len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func openEditorAuto(absPath string, line, col int) error {
	if path, ok := editorFromEnv(); ok {
		args := []string{absPath}
		if line > 0 {
			args = append(args, fmt.Sprintf("+%d", line))
		}
		return LaunchDetachedCommand(path, args)
	}
	for _, preset := range editorPresetOrder {
		if _, ok := LookupOnPath(preset.BinName); ok {
			return openEditorPreset(preset.ID, absPath, line, col)
		}
	}
	return OpenSystemDefault(absPath)
}

// editorFromEnv resolves $EDITOR/$VISUAL to an executable path.
func editorFromEnv() (string, bool) {
	env := envEditorBin()
	if env == "" {
		return "", false
	}
	if path, ok := LookupOnPath(filepath.Base(env)); ok {
		return path, true
	}
	if filepath.IsAbs(env) {
		if _, err := os.Stat(env); err == nil {
			return env, true
		}
	}
	return "", false
}

// ValidateExternalURL validates that rawURL uses an allowlisted external scheme.
func ValidateExternalURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errors.New("empty URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		if strings.TrimSpace(parsed.Host) == "" {
			return "", errors.New("URL missing host")
		}
		return parsed.String(), nil
	case "mailto":
		if strings.TrimSpace(parsed.Opaque) == "" && strings.TrimSpace(parsed.Path) == "" {
			return "", errors.New("mailto URL missing address")
		}
		return parsed.String(), nil
	default:
		return "", fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
}

// OpenURL validates and opens an http(s) or mailto URL using browserOpen or OS fallback.
func OpenURL(rawURL string, browserOpen func(string) error) error {
	safeURL, err := ValidateExternalURL(rawURL)
	if err != nil {
		return err
	}
	if browserOpen != nil {
		if err := browserOpen(safeURL); err == nil {
			return nil
		}
	}
	if runtime.GOOS == "windows" {
		return LaunchDetachedCommand("rundll32", []string{"url.dll,FileProtocolHandler", safeURL})
	}
	return OpenSystemDefault(safeURL)
}
