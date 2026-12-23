package remoteserver

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	serviceName       = "fabrik-server"
	launchdLabel      = "io.w4y.fabrik.server"
	windowsTaskName   = "FabrikServer"
	systemdUnitRelDir = ".config/systemd/user"
)

// ServiceUnit returns where the per-user service definition lives on goos and
// its content. On windows the service is a scheduled task, so path is empty and
// content is the schtasks command line.
func ServiceUnit(goos, exePath string, args []string) (path string, content string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("home directory: %w", err)
	}
	switch goos {
	case "linux":
		path = filepath.Join(home, filepath.FromSlash(systemdUnitRelDir), serviceName+".service")
		return path, systemdUnit(exePath, args), nil
	case "darwin":
		path = filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
		return path, launchdPlist(home, exePath, args), nil
	case "windows":
		return "", windowsCommandLine(schtasksCreateArgs(exePath, args)), nil
	default:
		return "", "", fmt.Errorf("service install: unsupported OS %q", goos)
	}
}

// ServicePreInstallCommands lists commands to run before the install commands.
// Their failures are ignored, so a reinstall can replace a loaded service.
func ServicePreInstallCommands(goos, unitPath string) ([][]string, error) {
	switch goos {
	case "linux", "windows":
		return nil, nil
	case "darwin":
		return [][]string{{"launchctl", "unload", "-w", unitPath}}, nil
	default:
		return nil, fmt.Errorf("service install: unsupported OS %q", goos)
	}
}

// ServiceInstallCommands lists the activation commands to run after the unit
// file at unitPath is written. Each command is an argv slice.
func ServiceInstallCommands(goos, exePath, unitPath string) ([][]string, error) {
	switch goos {
	case "linux":
		return [][]string{
			{"systemctl", "--user", "daemon-reload"},
			{"systemctl", "--user", "enable", "--now", serviceName},
		}, nil
	case "darwin":
		return [][]string{{"launchctl", "load", "-w", unitPath}}, nil
	case "windows":
		return [][]string{schtasksCreateArgs(exePath, []string{"start"})}, nil
	default:
		return nil, fmt.Errorf("service install: unsupported OS %q", goos)
	}
}

// ServiceUninstallCommands lists the commands that stop and deregister the
// service on goos. The unit file itself is removed by the caller.
func ServiceUninstallCommands(goos, unitPath string) ([][]string, error) {
	switch goos {
	case "linux":
		return [][]string{{"systemctl", "--user", "disable", "--now", serviceName}}, nil
	case "darwin":
		return [][]string{{"launchctl", "unload", "-w", unitPath}}, nil
	case "windows":
		return [][]string{{"schtasks", "/Delete", "/TN", windowsTaskName, "/F"}}, nil
	default:
		return nil, fmt.Errorf("service uninstall: unsupported OS %q", goos)
	}
}

// windowsCommandLine renders argv as a display string, quoting elements that
// contain spaces or quotes the way the Windows command line parser expects.
func windowsCommandLine(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if strings.ContainsAny(a, " \"") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		parts[i] = a
	}
	return strings.Join(parts, " ")
}

// schtasksCreateArgs builds the argv for schtasks. Go quotes each argv element
// itself, so /TR carries plain quotes around the executable path.
func schtasksCreateArgs(exePath string, args []string) []string {
	run := strings.Join(append([]string{`"` + exePath + `"`}, args...), " ")
	return []string{"schtasks", "/Create", "/TN", windowsTaskName, "/SC", "ONLOGON", "/RL", "LIMITED",
		"/TR", run, "/F"}
}

// systemdQuote quotes one ExecStart word. It escapes % and $ (specifiers and variable expansion) and the
// characters systemd treats specially inside quotes: a backslash becomes \\ and a quote becomes \", because a
// lone backslash inside a quoted word is a C escape that systemd would eat or reject.
func systemdQuote(s string) string {
	r := strings.NewReplacer("%", "%%", "$", "$$", `\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

// systemdWord escapes one ExecStart argument, quoting it only when it has
// characters that would split it.
func systemdWord(s string) string {
	if strings.ContainsAny(s, " 	\"\\") {
		return systemdQuote(s)
	}
	return strings.NewReplacer("%", "%%", "$", "$$").Replace(s)
}

const systemdDefaultPath = "%h/.t3/bin:%h/.fabrik/tools/t3/bin:%h/.fabrik/bin:%h/.local/bin:/opt/fabrik/tools/bin:/opt/fabrik/providers/bin:/usr/local/bin:/usr/bin:/bin"

func systemdUnit(exePath string, args []string) string {
	words := []string{systemdQuote(exePath)}
	for _, a := range args {
		words = append(words, systemdWord(a))
	}
	execStart := strings.Join(words, " ")
	return fmt.Sprintf(`[Unit]
Description=Fabrik remote server
After=network-online.target

[Service]
Environment="PATH=%s"
ExecStart=%s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, systemdDefaultPath, execStart)
}

func launchdPathEnv(home string) string {
	h := filepath.ToSlash(strings.TrimSpace(home))
	return strings.Join([]string{
		path.Join(h, ".t3/bin"),
		path.Join(h, ".fabrik/tools/t3/bin"),
		path.Join(h, ".fabrik/bin"),
		path.Join(h, ".local/bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/bin",
	}, ":")
}

func launchdPlist(home, exePath string, args []string) string {
	var prog bytes.Buffer
	prog.WriteString("\t\t<string>" + xmlText(exePath) + "</string>\n")
	for _, a := range args {
		prog.WriteString("\t\t<string>" + xmlText(a) + "</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + launchdLabel + `</string>
	<key>ProgramArguments</key>
	<array>
` + prog.String() + `	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>PATH</key>
		<string>` + xmlText(launchdPathEnv(home)) + `</string>
	</dict>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
</dict>
</plist>
`
}

func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
