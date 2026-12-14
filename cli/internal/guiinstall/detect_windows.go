//go:build windows

package guiinstall

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func platformCandidates() []string {
	var out []string
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		out = append(out, filepath.Join(local, "Programs", "Fabrik", "fabrik-gui.exe"))
	}
	programFilesDirs := []string{
		strings.TrimSpace(os.Getenv("ProgramFiles")),
		strings.TrimSpace(os.Getenv("ProgramFiles(x86)")),
	}
	for _, pf := range programFilesDirs {
		if pf == "" {
			continue
		}
		out = append(out, filepath.Join(pf, "Fabrik", "Fabrik", "fabrik-gui.exe"))
		out = append(out, filepath.Join(pf, "Fabrik", "fabrik-gui.exe"))
	}
	roots := []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE}
	for _, root := range roots {
		if exe := commandExeFromRegistry(root); exe != "" {
			out = append(out, exe)
		}
	}
	for _, root := range roots {
		out = append(out, uninstallCandidates(root)...)
	}
	return dedupeStrings(out)
}

func commandExeFromRegistry(root registry.Key) string {
	k, err := registry.OpenKey(root, `Software\Classes\fabrik\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() {
		_ = k.Close() //nolint:errcheck // best-effort registry close.
	}()
	val, _, err := k.GetStringValue("")
	if err != nil {
		return ""
	}
	return parseCommandExec(val)
}

func uninstallCandidates(root registry.Key) []string {
	parent, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer func() {
		_ = parent.Close() //nolint:errcheck // best-effort registry close.
	}()
	names, err := parent.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range names {
		if !strings.Contains(strings.ToLower(name), "fabrik") {
			continue
		}
		sub, err := registry.OpenKey(parent, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		loc, _, locErr := sub.GetStringValue("InstallLocation")
		_ = sub.Close() //nolint:errcheck // best-effort registry close.
		loc = strings.TrimSpace(loc)
		if locErr != nil || loc == "" {
			continue
		}
		out = append(out, filepath.Join(loc, "fabrik-gui.exe"))
	}
	return out
}

func parseCommandExec(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return ""
	}
	if cmd[0] == '"' {
		rest := cmd[1:]
		if i := strings.IndexByte(rest, '"'); i >= 0 {
			return strings.TrimSpace(rest[:i])
		}
		return strings.TrimSpace(rest)
	}
	lower := strings.ToLower(cmd)
	if i := strings.Index(lower, ".exe"); i >= 0 {
		return strings.TrimSpace(cmd[:i+len(".exe")])
	}
	if fields := strings.Fields(cmd); len(fields) > 0 {
		return fields[0]
	}
	return cmd
}
