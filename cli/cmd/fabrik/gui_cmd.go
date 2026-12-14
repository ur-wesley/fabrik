package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/guiinstall"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// Injectable seams (tests swap these for a fake GUI / launch recorder).
//
//nolint:gochecknoglobals // CLI test seams for GUI detection, launch and host IPC.
var (
	detectGUI              = guiinstall.Detect
	ensureGUIRunning       = guiinstall.EnsureRunning
	loadHostClient         = hostipc.LoadClient
	listChatCatalog        = canvasapi.ListCLIChatCatalog
	checkEngineConflict    = guiinstall.CheckEngineConflict
	notifyInterruptContext = signal.NotifyContext
)

const guiRequiredMessage = "fabrik: GUI chat requires the Fabrik Desktop GUI to be installed (install it or check FABRIK_GUI_BIN)"

// cliGUIWindowRequest is the body of POST /v1/cli/gui/window.
type cliGUIWindowRequest struct {
	Action   string `json:"action"`
	RepoPath string `json:"repo_path"`
}

// cliGUIWindowResponse is the response of POST /v1/cli/gui/window.
type cliGUIWindowResponse struct {
	OK             bool   `json:"ok"`
	Visible        bool   `json:"visible"`
	Focused        bool   `json:"focused"`
	BackgroundMode bool   `json:"background_mode"`
	Version        string `json:"version"`
	PID            int    `json:"pid"`
	Error          string `json:"error"`
}

func guiError(msg string) error {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		msg = "GUI request failed"
	}
	if strings.HasPrefix(msg, "fabrik:") {
		return errors.New(msg)
	}
	return errors.New("fabrik: " + msg)
}

// postGUIJSON sends an admin-authenticated JSON POST to the desktop GUI host
// and decodes the response into out. ok:false responses become errors.
func postGUIJSON(ctx context.Context, client *hostipc.Client, path string, req, out any) ([]byte, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("fabrik: encode request for %s: %w", path, err)
	}
	raw, status, err := client.Post(ctx, path, body)
	if err != nil {
		return nil, fmt.Errorf("fabrik: GUI request %s failed: %w", path, err)
	}
	var env struct {
		OK    *bool  `json:"ok"`
		Error string `json:"error"`
	}
	if len(raw) > 0 {
		if jerr := json.Unmarshal(raw, &env); jerr != nil {
			if status >= 200 && status < 300 {
				return raw, fmt.Errorf("fabrik: invalid JSON from GUI %s: %w", path, jerr)
			}
			return raw, fmt.Errorf("fabrik: GUI %s failed (HTTP %d)", path, status)
		}
	}
	if status < 200 || status >= 300 {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = http.StatusText(status)
			if msg == "" {
				msg = fmt.Sprintf("HTTP %d", status)
			}
		}
		return raw, guiError(msg)
	}
	if env.OK != nil && !*env.OK {
		return raw, guiError(env.Error)
	}
	if out != nil {
		if len(raw) == 0 {
			return raw, fmt.Errorf("fabrik: empty response from GUI %s", path)
		}
		if jerr := json.Unmarshal(raw, out); jerr != nil {
			return raw, fmt.Errorf("fabrik: decode GUI %s response: %w", path, jerr)
		}
	}
	return raw, nil
}

func encodeJSONOut(cmd *cobra.Command, v any) error {
	return json.NewEncoder(cmd.OutOrStdout()).Encode(v)
}

func requireGUIClient(ctx context.Context, opts guiinstall.LaunchOptions) (*hostipc.Client, guiinstall.InstallInfo, error) {
	client, info, err := ensureGUIRunning(ctx, opts)
	if err != nil {
		if errors.Is(err, guiinstall.ErrGUINotInstalled) {
			return nil, info, errors.New(guiRequiredMessage)
		}
		return nil, info, err
	}
	if client == nil {
		return nil, info, errors.New("fabrik: GUI did not return a host client")
	}
	return client, info, nil
}

func newGUICmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "gui",
		Short: "Manage the Fabrik Desktop GUI",
	}
	cmd.AddCommand(newGUIStatusCmd(), newGUIOpenCmd(), newGUIStartCmd())
	return cmd
}

type guiStatusResult struct {
	Installed      bool   `json:"installed"`
	Running        bool   `json:"running"`
	ExePath        string `json:"exe_path,omitempty"`
	Source         string `json:"source,omitempty"`
	PID            int    `json:"pid,omitempty"`
	HostKind       string `json:"host_kind,omitempty"`
	AppVersion     string `json:"app_version,omitempty"`
	HealthOK       bool   `json:"health_ok"`
	EngineConflict string `json:"engine_conflict,omitempty"`
}

func newGUIStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show desktop GUI installation and running status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			res := guiStatusResult{}
			info, err := detectGUI(ctx)
			switch {
			case err == nil:
				res.Installed = info.Installed
				res.Running = info.Running
				res.ExePath = info.ExePath
				res.Source = info.Source
				res.PID = info.PID
				res.HostKind = info.HostKind
				res.AppVersion = info.AppVersion
			case errors.Is(err, guiinstall.ErrGUINotInstalled):
				res.Installed = false
			default:
				return err
			}
			if client, lerr := loadHostClient(""); lerr == nil {
				if health, herr := client.Health(ctx); herr == nil && health.Kind == "gui" {
					res.HealthOK = true
					res.Running = true
					res.HostKind = health.Kind
					if res.PID == 0 {
						res.PID = health.PID
					}
					if res.ExePath == "" {
						res.ExePath = health.ExePath
					}
				}
			}
			if cerr := checkEngineConflict(""); cerr != nil {
				res.EngineConflict = cerr.Error()
			}
			if asJSON {
				return encodeJSONOut(cmd, res)
			}
			if res.Installed {
				writeOutLn(cmd, "GUI: installed")
				if res.ExePath != "" {
					writeOut(cmd, "Exe: %s\n", res.ExePath)
				}
				if res.Source != "" {
					writeOut(cmd, "Source: %s\n", res.Source)
				}
				if res.AppVersion != "" {
					writeOut(cmd, "Version: %s\n", res.AppVersion)
				}
			} else {
				writeOutLn(cmd, "GUI: not installed")
			}
			if res.Running {
				if res.PID > 0 {
					writeOut(cmd, "Running: yes (pid %d)\n", res.PID)
				} else {
					writeOutLn(cmd, "Running: yes")
				}
			} else {
				writeOutLn(cmd, "Running: no")
			}
			if res.EngineConflict != "" {
				writeOut(cmd, "Engine conflict: %s\n", res.EngineConflict)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable JSON output")
	return cmd
}

func newGUIOpenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "open",
		Short: "Open or focus the Fabrik Desktop GUI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, _, err := requireGUIClient(cmd.Context(), guiinstall.LaunchOptions{
				Background: false,
				Timeout:    15 * time.Second,
			})
			if err != nil {
				return err
			}
			repoPath, err := resolveTargetProjectDir(false)
			if err != nil {
				return err
			}
			var resp cliGUIWindowResponse
			if _, err := postGUIJSON(cmd.Context(), client, "/v1/cli/gui/window",
				cliGUIWindowRequest{Action: "focus", RepoPath: repoPath}, &resp); err != nil {
				return err
			}
			if resp.Focused {
				writeOutLn(cmd, "Focused Fabrik GUI")
			} else {
				writeOutLn(cmd, "Opened Fabrik GUI")
			}
			return nil
		},
	}
	return cmd
}

func newGUIStartCmd() *cobra.Command {
	var background bool
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start the Fabrik Desktop GUI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, info, err := ensureGUIRunning(cmd.Context(), guiinstall.LaunchOptions{
				Background: background,
				Timeout:    timeout,
			})
			if err != nil {
				if errors.Is(err, guiinstall.ErrGUINotInstalled) {
					return errors.New(guiRequiredMessage)
				}
				return err
			}
			mode := "started"
			if background {
				mode = "started in background"
			}
			if info.PID > 0 {
				writeOut(cmd, "Fabrik GUI %s (pid %d)\n", mode, info.PID)
			} else {
				writeOut(cmd, "Fabrik GUI %s\n", mode)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&background, "background", false, "start without showing a window")
	cmd.Flags().DurationVar(&timeout, "timeout", 15*time.Second, "how long to wait for the GUI to become ready")
	return cmd
}
