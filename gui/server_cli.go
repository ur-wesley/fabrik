//go:build headless

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/mdp/qrterminal/v3"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

const (
	allowedNetsHint = "allowed networks: loopback, Tailscale 100.64.0.0/10 (fd7a:115c:a1e0::/48), " +
		"10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, fc00::/7"
)

// cliOut and cliErr receive CLI output. Tests replace them. cliIn is the
// terminal input the headless server reads approval lines from;
// isInteractiveStdin reports whether stdin is a character device (a TTY).
//
//nolint:gochecknoglobals // process-wide CLI streams, swapped by tests.
var (
	cliOut io.Writer = os.Stdout
	cliErr io.Writer = os.Stderr
	cliIn  io.Reader = os.Stdin
)

//nolint:gochecknoglobals // test hook for TTY detection.
var isInteractiveStdin = stdinIsTerminal

// stdinIsTerminal reports whether os.Stdin is a character device (a terminal),
// without pulling in a platform-specific dependency.
func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Provider commands and the address-detection seams are variables so tests can substitute them.
//
//nolint:gochecknoglobals // test hooks.
var (
	detectTailscaleIP            = remoteserver.DetectTailscaleIP
	detectAutoListenIP           = detectPrimaryPrivateIPv4
	runProviderLogin             = runProviderLoginCommand
	sandboxDetected              = inSandbox
	checkProvidersForFirstStart  = canvasapi.CheckProviderVersions
	installProviderForFirstStart = canvasapi.InstallOrUpdateProvider
	installProvider              = canvasapi.InstallOrUpdateProvider
	installT3Engine              = func(ctx context.Context) (t3engine.InstallResult, error) {
		return t3engine.New(t3engine.Config{}).InstallOrUpdate(ctx)
	}
)

// providerNames are the ACP provider CLIs the sandbox installs and logs in.
//
//nolint:gochecknoglobals // fixed provider order shared by providers and doctor.
var providerNames = []string{"claude", "opencode", "cursor", "antigravity"}

// providerAliases maps the executable names the sandbox scripts also accept onto the provider ids.
//
//nolint:gochecknoglobals // fixed alias table shared by providers install and login.
var providerAliases = map[string]string{"cursor-agent": "cursor", "agy": "antigravity"}

// doctorTools are the dev/test tools doctor reports, in probe order.
//
//nolint:gochecknoglobals // fixed probe order.
var doctorTools = []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "playwright-mcp", "chromium", "Xvfb", "t3", "rex", "docker"}

const serverUsage = `usage: fabrik-server <command> [flags]

commands:
  start [--addr ip[:port]|auto] [--advertise-addr ip[:port]] [--root dir]...
        [--default-root dir]... [--no-terminal] [--no-ports] [--no-qr]
        run the remote server in the foreground; without a port, a random
        free port is chosen at first start and saved (see status). --addr auto
        picks the Tailscale address, then the primary private IPv4.
  pair [--preset full|work|view]
        create a pair code and a linked 6-digit short code, printing the link,
        short code and QR; the default preset is work, or full inside a
        sandbox container
  approve [--list] [--preset full|work|view] [sas-code]
        allow a pending pair request by its 6-digit SAS code (or the only
        pending request); --list shows pending requests
  deny [sas-code]
        refuse a pending pair request by its 6-digit SAS code
  devices list         list paired devices
  devices permissions <id|name> [--preset full|work|view] [--allow cap,...]
        [--deny cap,...] [--projects all|<abs path>,...]
        change a paired device's permissions and print them
  devices revoke <id>  revoke a paired device
  cert rotate          replace the server certificate (devices must re-pair)
  providers status     show installed vs latest ACP provider versions
  providers install [all|claude|opencode|cursor|antigravity]
        install or update ACP provider CLIs; without a name, all
  providers login [claude|opencode|cursor|antigravity]
        run the provider's interactive sign-in command; without a name, each
        provider in turn
  t3 status [--json]   show T3 Code binary path, install state and engine status
  t3 install           install or update the T3 Code engine binary
  doctor               print a sandbox and environment diagnostic report
  status               show config, fingerprint, engine state and device count
  service install      install a per-user service that runs "start" at login
  service uninstall    remove that service
  version              print the Fabrik version
`

// runServerCLI runs one fabrik-server subcommand and returns the process exit code.
func runServerCLI(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(cliErr, serverUsage)
		return 2
	}
	rest := args[1:]
	switch args[0] {
	case "start":
		return runStart(context.Background(), rest)
	case "pair":
		return cmdPair(rest)
	case "approve":
		return cmdApprove(rest)
	case "deny":
		return cmdDeny(rest)
	case "devices":
		return cmdDevices(rest)
	case "cert":
		return cmdCert(rest)
	case "providers":
		return cmdProviders(rest)
	case "t3":
		return cmdT3(rest)
	case "doctor":
		return cmdDoctor()
	case "status":
		return cmdStatus()
	case "service":
		return cmdService(rest)
	case "version":
		fmt.Fprintln(cliOut, GetAppVersion())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(cliOut, serverUsage)
		return 0
	default:
		fmt.Fprintf(cliErr, "fabrik-server: unknown command %q\n", args[0])
		fmt.Fprint(cliErr, serverUsage)
		return 2
	}
}

// stringList collects a repeatable string flag.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// runStart runs the server in the foreground until parent is done or SIGINT/SIGTERM arrives.
func runStart(parent context.Context, args []string) int {
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	addrFlag := fs.String("addr", "", "ip, ip:port or auto to listen on (loopback, Tailscale or private LAN); "+
		"without a port a random one is chosen at first start")
	advertiseFlag := fs.String("advertise-addr", "", "ip or ip:port advertised in certs, pair links and discovery; "+
		"defaults to FABRIK_SERVER_ADVERTISE_ADDR")
	var roots stringList
	var defaultRoots stringList
	fs.Var(&roots, "root", "folder remote paths must stay inside (repeatable)")
	fs.Var(&defaultRoots, "default-root", "folder remote paths must stay inside when no roots are configured yet (repeatable)")
	noTerminal := fs.Bool("no-terminal", false, "disable the terminal service for remote clients")
	terminal := fs.Bool("terminal", false, "enable the terminal service for remote clients (overrides config)")
	noPorts := fs.Bool("no-ports", false, "disable the port-forwarding service for remote clients")
	ports := fs.Bool("ports", false, "enable the port-forwarding service for remote clients (overrides config)")
	noQR := fs.Bool("no-qr", false, "do not print a QR code for pair requests")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *terminal && *noTerminal {
		fmt.Fprintln(cliErr, "fabrik-server: --terminal and --no-terminal are mutually exclusive")
		return 2
	}
	if *ports && *noPorts {
		fmt.Fprintln(cliErr, "fabrik-server: --ports and --no-ports are mutually exclusive")
		return 2
	}

	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return fail(err)
	}
	hasConfig := configFileExists(dir)
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return fail(err)
	}
	addrIn := *addrFlag
	if addrIn == "" && cfg.Addr == "" {
		addrIn = os.Getenv("FABRIK_SERVER_ADDR")
	}
	switch {
	case addrIn == "auto":
		ip, err := detectAutoAddr(parent)
		if err != nil {
			return fail(fmt.Errorf("--addr auto: %w; pass --addr <LAN-or-Tailscale-IP>", err))
		}
		cfg.Addr = autoListenAddr(cfg.Addr, ip)
	case addrIn != "":
		if err := remoteserver.ValidateListenAddr(addrIn); err != nil {
			return fail(fmt.Errorf("%w; %s", err, allowedNetsHint))
		}
		cfg.Addr = remoteserver.KeepSavedPort(cfg.Addr, addrIn)
	}
	advertise := *advertiseFlag
	if advertise == "" {
		advertise = os.Getenv("FABRIK_SERVER_ADVERTISE_ADDR")
	}
	if advertise != "" {
		if err := remoteserver.ValidateListenAddr(advertise); err != nil {
			return fail(fmt.Errorf("advertise address: %w; %s", err, allowedNetsHint))
		}
		cfg.AdvertiseAddr = advertise
	}
	switch {
	case len(roots) > 0:
		cfg.Roots = roots
	case len(defaultRoots) > 0 && (!hasConfig || len(cfg.Roots) == 0):
		cfg.Roots = defaultRoots
	}
	for i, r := range cfg.Roots {
		abs, err := filepath.Abs(r)
		if err != nil {
			return fail(fmt.Errorf("root %q: %w", r, err))
		}
		cfg.Roots[i] = abs
	}
	if *terminal {
		cfg.Terminal = true
	}
	if *noTerminal {
		cfg.Terminal = false
	}
	if *ports {
		on := true
		cfg.PortForward = &on
	}
	if *noPorts {
		off := false
		cfg.PortForward = &off
	}
	if cfg.Addr == "" {
		detectCtx, cancel := context.WithTimeout(parent, 5*time.Second)
		ip, err := detectTailscaleIP(detectCtx)
		cancel()
		if err != nil {
			return fail(errors.New("no --addr given and Tailscale not found; pass --addr <LAN-or-Tailscale-IP>"))
		}
		cfg.Addr = ip // a bare IP: the port is chosen and saved at first start
	}
	if err := remoteserver.ValidateListenAddr(cfg.Addr); err != nil {
		return fail(fmt.Errorf("%w; %s", err, allowedNetsHint))
	}
	if len(cfg.Roots) == 0 {
		return fail(errors.New("no roots configured; pass --root <dir>"))
	}
	if err := validateSharedRoots(cfg.Roots); err != nil {
		return fail(err)
	}
	release, holder, err := remoteserver.AcquireEngineLock(dir, "server")
	if errors.Is(err, remoteserver.ErrEngineLocked) {
		fmt.Fprintf(cliErr, "another Fabrik engine is running (kind=%s pid=%d since %s); stop it first\n",
			holder.Kind, holder.PID, holder.Since.Local().Format(time.DateTime))
		return 1
	}
	if err != nil {
		return fail(err)
	}
	defer release()
	// Saved only while this process holds the engine lock, so a refused second start leaves config.yaml alone.
	if err := remoteserver.SaveConfig(dir, cfg); err != nil {
		return fail(err)
	}

	root := cfg.Roots[0]
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fail(fmt.Errorf("create root: %w", err))
	}
	if err := os.Chdir(root); err != nil {
		return fail(fmt.Errorf("enter root: %w", err))
	}

	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	hub := events.NewHub(nil)
	fan := events.NewMulti()
	hub.Set(fan)
	core := newCoreServicesWithOptions(ctx, hub, GetAppVersion(), coreServicesOptions{HostKind: "server"})

	if n, err := canvasapi.SchedulerRecoverOrphans(); err != nil {
		log.Printf("recover orphaned runs: %v", err)
	} else if n > 0 {
		log.Printf("recovered %d orphaned run(s)", n)
	}
	canvasapi.SetFlowNotifyHandler(func(ev canvasapi.WorkflowNotifyEvent) {
		hub.Emit(CanvasEventFlowNotify, ev)
		log.Printf("flow: %s: %s", ev.Title, ev.Message)
	})
	if err := canvasapi.CanvasStartFlowTriggerManager(ctx, "server", 0); err != nil {
		log.Printf("flow trigger manager: %v", err)
	}

	preset := consolePairPreset()
	approver := newHeadlessConsoleApprover(cliOut, preset, !*noQR && !qrDisabledByEnv())
	srv, cleanup, err := startRemoteServer(ctx, core, fan, GetAppVersion(), dir, approver, cfg,
		consolePairOption(cliOut, preset),
		headlessPairOption(preset))
	if err != nil {
		shutdownEngine(core, release)
		return fail(fmt.Errorf("start remote server: %w", err))
	}
	if _, _, persist, err := remoteserver.ResolveListenAddr(cfg.Addr); err == nil && persist {
		// The server picked a random port; save it so the next start reuses it.
		cfg.Addr = srv.Addr()
		if err := remoteserver.SaveConfig(dir, cfg); err != nil {
			cleanup()
			shutdownEngine(core, release)
			return fail(fmt.Errorf("save chosen port: %w", err))
		}
	}
	fmt.Fprintf(cliOut, "Fabrik server listening on %s\n", srv.URL())
	fmt.Fprintf(cliOut, "Fingerprint: %s\n", srv.Fingerprint())
	fmt.Fprintln(cliOut, "Pair requests print an SAS code here: press y to approve or n to deny "+
		"(or run `fabrik-server approve <sas>`); on the phone enter the 6-digit short code or scan the QR, "+
		"and `fabrik-server pair` also works.")
	if t3engine.DiscoverBinary("") == "" {
		fmt.Fprintln(cliErr, "hint: t3 binary not found; install T3 Code with `fabrik-server t3 install` to enable AI chat")
	}

	if isInteractiveStdin() {
		go runApprovalLoop(ctx, cliIn, cliOut, dir, preset)
	}

	var initDone chan struct{}
	if shouldInitProvidersFirstStart(dir) {
		initDone = make(chan struct{})
		go func() {
			defer close(initDone)
			initProvidersFirstStart(ctx, dir)
		}()
	}

	<-ctx.Done()
	fmt.Fprintln(cliOut, "shutting down")
	cleanup()
	shutdownEngine(core, release)
	if initDone != nil {
		select {
		case <-initDone:
		case <-time.After(2 * time.Second):
		}
	}
	return 0
}

const (
	providersInitializedMarker = ".providers-initialized"
	envFirstStartProviders     = "FABRIK_FIRST_START_UPDATE_PROVIDERS"
)

// configFileExists reports whether dir/config.yaml already exists on disk.
func configFileExists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "config.yaml"))
	return err == nil
}

// firstStartProviderUpdateEnabled reports whether first-start ACP provider updates should run.
// Explicit FABRIK_FIRST_START_UPDATE_PROVIDERS=0/false disables it even in a sandbox; 1/true enables it
// outside a sandbox; otherwise it follows sandbox detection.
func firstStartProviderUpdateEnabled() bool {
	v := strings.TrimSpace(os.Getenv(envFirstStartProviders))
	if v == "0" || strings.EqualFold(v, "false") {
		return false
	}
	if v == "1" || strings.EqualFold(v, "true") {
		return true
	}
	return sandboxDetected()
}

// shouldInitProvidersFirstStart reports whether first-start provider initialization should run for dir.
func shouldInitProvidersFirstStart(dir string) bool {
	if !firstStartProviderUpdateEnabled() {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, providersInitializedMarker))
	return os.IsNotExist(err)
}

// initProvidersFirstStart checks managed ACP providers and installs/updates any that are missing or outdated.
// When every required update succeeds, it atomically writes dir/.providers-initialized so subsequent starts
// leave user-managed provider versions alone.
func initProvidersFirstStart(ctx context.Context, dir string) {
	if ctx.Err() != nil {
		return
	}
	infos, err := checkProvidersForFirstStart(true)
	if err != nil {
		log.Printf("first-start provider check: %v", err)
		return
	}
	allOK := true
	for _, info := range infos {
		if ctx.Err() != nil {
			return
		}
		if !slices.Contains(providerNames, info.Provider) {
			continue
		}
		if info.Installed && !info.UpdateAvailable {
			continue
		}
		res, err := installProviderForFirstStart(info.Provider)
		switch {
		case err != nil:
			log.Printf("first-start provider %s: %v", info.Provider, err)
			allOK = false
		case !res.Success:
			msg := res.Error
			if msg == "" {
				msg = "install failed"
			}
			log.Printf("first-start provider %s: %s", info.Provider, msg)
			allOK = false
		default:
			log.Printf("first-start provider %s: %s %s -> %s", info.Provider, res.Action,
				valueOr(res.PreviousVersion, "(none)"), valueOr(res.CurrentVersion, "(unknown)"))
		}
	}
	if !allOK || ctx.Err() != nil {
		return
	}
	if err := writeMarkerAtomic(filepath.Join(dir, providersInitializedMarker), []byte(time.Now().UTC().Format(time.RFC3339)+"\n")); err != nil {
		log.Printf("write %s: %v", providersInitializedMarker, err)
	}
}

// writeMarkerAtomic writes data to path via a temp file in the same directory and renames it into place.
func writeMarkerAtomic(path string, data []byte) error {
	base := filepath.Base(path)
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", base, err)
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", base, err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", base, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", base, err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("chmod %s: %w", base, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", base, err)
	}
	done = true
	return nil
}

// consolePairPreset returns the preset a headless console pair grants. A sandbox container takes full so the
// pairing device unlocks terminal and port forwarding automatically; elsewhere the work preset is enough.
func consolePairPreset() string {
	if sandboxDetected() {
		return "full"
	}
	return "work"
}

// consolePairOption wires a headless server's pair requests to out. The server generates the code; this only
// prints it, so it never travels back over HTTP or into the audit log.
func consolePairOption(out io.Writer, preset string) remoteServerOption {
	return func(deps *remoteserver.Deps) {
		deps.ConsolePair = func(n remoteserver.ConsolePairNotice) {
			fmt.Fprintf(out, "[pair] %s (%s) requested pairing:\n", n.DeviceName, n.IP)
			fmt.Fprintf(out, "[pair] Code:    %s\n", n.Code)
			fmt.Fprintf(out, "[pair] Expires: %s (single use, preset: %s)\n",
				n.ExpiresAt.Local().Format(time.DateTime), n.Preset)
		}
		deps.ConsolePairPreset = preset
	}
}

// headlessPairOption turns on the headless pairing features: SAS approval requests that
// carry a linked fbk- pair code and 6-digit PAKE short code, and the loopback control
// IPC used by `fabrik-server approve`/`deny`.
func headlessPairOption(preset string) remoteServerOption {
	return func(deps *remoteserver.Deps) {
		deps.HeadlessPairWithCode = true
		deps.EnableControlIPC = true
		deps.ConsolePairPreset = preset
	}
}

// headlessConsoleApprover prints each pair request to the console: the SAS code to
// approve interactively, the 6-digit short code, the pair link and (unless disabled) a
// terminal QR code. It implements remoteserver.Approver.
type headlessConsoleApprover struct {
	out    io.Writer
	preset string
	showQR bool
	mu     sync.Mutex
}

// newHeadlessConsoleApprover returns an approver that writes to out.
func newHeadlessConsoleApprover(out io.Writer, preset string, showQR bool) *headlessConsoleApprover {
	return &headlessConsoleApprover{out: out, preset: preset, showQR: showQR}
}

// PairRequested prints the approval prompt for req.
func (a *headlessConsoleApprover) PairRequested(req remoteserver.PairApprovalRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fmt.Fprintf(a.out, "[pair] %s (%s) requested pairing\n", req.DeviceName, req.IP)
	fmt.Fprintf(a.out, "[pair] SAS code:   %s  (press y to allow, n to deny, or run: fabrik-server approve %s)\n",
		req.Code, strings.ReplaceAll(req.Code, " ", ""))
	fmt.Fprintf(a.out, "[pair] Short code: %s  (enter on phone if console is read-only)\n", req.ShortCode)
	fmt.Fprintf(a.out, "[pair] Pair link:  %s\n", req.PairLink)
	fmt.Fprintf(a.out, "[pair] Expires:    %s (preset: %s)\n",
		req.ExpiresAt.Local().Format(time.DateTime), a.preset)
	if a.showQR && req.PairLink != "" {
		qrterminal.GenerateHalfBlock(req.PairLink, qrterminal.L, a.out)
	}
}

// PairRequestClosed is called when a request is decided or expires. Nothing is printed.
func (a *headlessConsoleApprover) PairRequestClosed(string) {}

// qrDisabledByEnv reports whether FABRIK_SERVER_NO_QR=1/true disables terminal QR output.
func qrDisabledByEnv() bool {
	v := strings.TrimSpace(os.Getenv("FABRIK_SERVER_NO_QR"))
	return v == "1" || strings.EqualFold(v, "true")
}

// runApprovalLoop reads approval lines from in until ctx ends or in reaches EOF. Each
// line is handled by handleApprovalLine. A line consumed while no request is pending
// is ignored.
func runApprovalLoop(ctx context.Context, in io.Reader, out io.Writer, dir, preset string) {
	lines := make(chan string)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case line, ok := <-lines:
			if !ok {
				return
			}
			handleApprovalLine(ctx, line, out, dir, preset)
		}
	}
}

// handleApprovalLine applies one interactive approval line:
//
//	y|yes [digits]        approve the pending request
//	approve [digits]      approve the pending request
//	n|no [digits]         deny the pending request
//	deny [digits]         deny the pending request
//
// With digits (a 6-digit SAS code) the matching request is decided. Without digits
// the only pending request is decided; with several pending the server asks for the
// code. Lines that are not one of these, or arrive while nothing is pending, are
// ignored.
func handleApprovalLine(ctx context.Context, line string, out io.Writer, dir, preset string) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return
	}
	var allow bool
	switch strings.ToLower(fields[0]) {
	case "y", "yes", "approve":
		allow = true
	case "n", "no", "deny":
		allow = false
	default:
		return
	}
	target := ""
	if len(fields) > 1 {
		target = strings.Join(fields[1:], " ")
	}
	pending, err := remoteserver.ListPendingViaControl(ctx, dir)
	if err != nil {
		fmt.Fprintf(out, "[pair] cannot list pending pair requests: %v\n", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	if target == "" {
		// Prefer the latest pending request; ListPendingViaControl sorts by expiry,
		// so the last entry was admitted most recently.
		target = pending[len(pending)-1].ID
	}
	decided, err := remoteserver.DecideViaControl(ctx, dir, target, allow, preset)
	if err != nil {
		fmt.Fprintf(out, "[pair] decision failed: %v\n", err)
		return
	}
	if decided.Allow {
		fmt.Fprintf(out, "[pair] Approved %s (%s) with preset %s\n",
			decided.DeviceName, decided.Code, decided.Preset)
	} else {
		fmt.Fprintf(out, "[pair] Denied %s (%s)\n", decided.DeviceName, decided.Code)
	}
}

// shutdownEngine stops the core services, flow triggers and scheduler, then releases the engine lock.
func shutdownEngine(core *coreServices, release func()) {
	core.shutdown()
	canvasapi.CanvasStopFlowTriggerManager()
	canvasapi.Shutdown()
	release()
}

func fail(err error) int {
	fmt.Fprintf(cliErr, "fabrik-server: %v\n", err)
	return 1
}

// cmdPair creates a pair code and prints the link, a plain block and a QR code. The device that redeems the
// code gets the chosen preset: full inside a sandbox container, work elsewhere.
func cmdPair(args []string) int {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	preset := fs.String("preset", consolePairPreset(), "permissions the device gets: full, work or view")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	perms, err := remoteserver.PresetPermissions(*preset)
	if err != nil {
		return fail(err)
	}
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return fail(err)
	}
	if cfg.Addr == "" {
		return fail(errors.New("no address configured; run fabrik-server start --addr ... first"))
	}
	// Refuse before any cert or pair code is written: a bare address has no port to put in the link.
	if _, _, persist, err := remoteserver.ResolveListenAddr(cfg.Addr); err != nil {
		return fail(err)
	} else if persist {
		return fail(errors.New("no port chosen yet; run fabrik-server start first"))
	}
	wssAddr := cfg.Addr
	if cfg.AdvertiseAddr != "" {
		adv, err := advertisePairAddr(cfg.AdvertiseAddr, cfg.Addr)
		if err != nil {
			return fail(err)
		}
		wssAddr = adv
	}
	_, fp, err := remoteserver.LoadOrCreateCert(dir, certHostsForConfig(cfg))
	if err != nil {
		return fail(err)
	}
	bundle, err := remoteserver.OpenPairCodes(dir).CreatePairBundle(time.Now(), perms, "")
	if err != nil {
		return fail(err)
	}
	wssURL := "wss://" + wssAddr
	link := remoteserver.BuildPairLink(wssURL, fp, bundle.PairCode)

	if release, _, err := remoteserver.AcquireEngineLock(dir, "server"); err == nil {
		release()
		fmt.Fprintln(cliErr, "warning: fabrik-server is not running; the code works once you start it")
	}

	fmt.Fprintf(cliOut, "Short code:  %s\n", bundle.ShortCode)
	fmt.Fprintf(cliOut, "Pair link:   %s\n\n", link)
	fmt.Fprintf(cliOut, "URL:         %s\n", wssURL)
	fmt.Fprintf(cliOut, "Fingerprint: %s\n", fp)
	fmt.Fprintf(cliOut, "Code:        %s\n", bundle.PairCode)
	fmt.Fprintf(cliOut, "Expires:     %s (single use)\n\n", bundle.ExpiresAt.Local().Format(time.DateTime))
	qrterminal.GenerateHalfBlock(link, qrterminal.L, cliOut)
	return 0
}

// cmdApprove lists pending pair requests or approves one through the running server's
// loopback control IPC. With no sas-code argument it approves the only pending request.
func cmdApprove(args []string) int {
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	list := fs.Bool("list", false, "list pending pair requests")
	preset := fs.String("preset", consolePairPreset(), "permissions the approved device gets: full, work or view")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	ctx := context.Background()
	if *list {
		pending, err := remoteserver.ListPendingViaControl(ctx, dir)
		if err != nil {
			return fail(err)
		}
		if len(pending) == 0 {
			fmt.Fprintln(cliOut, "no pending pair requests")
			return 0
		}
		tw := tabwriter.NewWriter(cliOut, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "SAS\tDEVICE\tIP\tEXPIRES")
		for _, p := range pending {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.Code, p.DeviceName, p.IP,
				p.ExpiresAt.Local().Format(time.DateTime))
		}
		_ = tw.Flush()
		return 0
	}
	if _, err := remoteserver.PresetPermissions(*preset); err != nil {
		return fail(err)
	}
	sas := strings.TrimSpace(strings.Join(fs.Args(), " "))
	decided, err := remoteserver.DecideViaControl(ctx, dir, sas, true, *preset)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(cliOut, "[pair] Approved %s (%s) with preset %s\n",
		decided.DeviceName, decided.Code, decided.Preset)
	return 0
}

// cmdDeny denies a pending pair request through the running server's control IPC.
func cmdDeny(args []string) int {
	fs := flag.NewFlagSet("deny", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	sas := strings.TrimSpace(strings.Join(fs.Args(), " "))
	decided, err := remoteserver.DecideViaControl(context.Background(), dir, sas, false, "")
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(cliOut, "[pair] Denied %s (%s)\n", decided.DeviceName, decided.Code)
	return 0
}

func cmdDevices(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(cliErr, "usage: fabrik-server devices list | devices permissions <id|name> | devices revoke <id>")
		return 2
	}
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		return fail(err)
	}
	switch args[0] {
	case "permissions":
		cfg, err := remoteserver.LoadConfig(dir)
		if err != nil {
			return fail(err)
		}
		return cmdDevicePermissions(store, cfg.Roots, args[1:])
	case "list":
		devices := store.List()
		if len(devices) == 0 {
			fmt.Fprintln(cliOut, "no paired devices")
			return 0
		}
		tw := tabwriter.NewWriter(cliOut, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tCREATED\tLAST SEEN\tLAST IP")
		for _, d := range devices {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", d.ID, d.Name,
				d.CreatedAt.Local().Format(time.DateTime), formatSeen(d.LastSeenAt), d.LastIP)
		}
		_ = tw.Flush()
		return 0
	case "revoke":
		if len(args) != 2 {
			fmt.Fprintln(cliErr, "usage: fabrik-server devices revoke <id>")
			return 2
		}
		if err := store.Revoke(args[1]); err != nil {
			return fail(err)
		}
		fmt.Fprintf(cliOut, "revoked %s\n", args[1])
		return 0
	default:
		fmt.Fprintf(cliErr, "fabrik-server: unknown devices command %q\n", args[0])
		return 2
	}
}

// cmdDevicePermissions changes one device's permissions and prints the result. The device is named by ID or by
// an exact, case-insensitive name. Flags apply in order: --preset replaces the permissions, then --allow adds
// capabilities, --deny removes them, and --projects sets the projects. Without flags it only prints.
func cmdDevicePermissions(store *remoteserver.DeviceStore, roots []string, args []string) int {
	const usage = "usage: fabrik-server devices permissions <id|name> [--preset full|work|view] " +
		"[--allow cap,...] [--deny cap,...] [--projects all|<abs path>,...]"
	fs := flag.NewFlagSet("devices permissions", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	preset := fs.String("preset", "", "replace the permissions with a preset: full, work or view")
	allow := fs.String("allow", "", "capabilities to add, comma-separated")
	deny := fs.String("deny", "", "capabilities to remove, comma-separated")
	projects := fs.String("projects", "", "all, or comma-separated absolute project paths")
	// The flag package stops at the first non-flag, so the device may come before or after the flags.
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(cliErr, usage)
		return 2
	}
	ref := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return 2
	}

	devices := store.List()
	id, err := resolveDeviceRef(devices, ref)
	if err != nil {
		return fail(err)
	}
	var perms remoteserver.Permissions
	for _, d := range devices {
		if d.ID == id {
			perms = d.Permissions
		}
	}

	if *preset != "" {
		if perms, err = remoteserver.PresetPermissions(*preset); err != nil {
			return fail(err)
		}
	}
	for _, c := range splitList(*allow) {
		perms.Caps = append(perms.Caps, remoteserver.Capability(c))
	}
	if *deny != "" {
		drop := make(map[remoteserver.Capability]bool)
		for _, c := range splitList(*deny) {
			drop[remoteserver.Capability(c)] = true
		}
		perms.Caps = slices.DeleteFunc(slices.Clone(perms.Caps), func(c remoteserver.Capability) bool { return drop[c] })
	}
	if *projects != "" {
		if *projects == "all" {
			perms.AllProjects, perms.Projects = true, nil
		} else {
			list := splitList(*projects)
			if len(list) == 0 {
				return fail(errors.New("--projects needs all or at least one project path"))
			}
			// A project outside the shared folders is never reachable, so it is refused rather than stored.
			for _, p := range list {
				if !remoteserver.RootsContain(roots, p) {
					return fail(fmt.Errorf("project %s is outside the shared folders", p))
				}
			}
			perms.AllProjects, perms.Projects = false, list
		}
	}

	updated, err := store.SetPermissions(id, perms)
	if err != nil {
		return fail(err)
	}
	printPermissions(updated.Permissions)
	return 0
}

// resolveDeviceRef returns the ID of the device named by ref: an exact ID, or an exact case-insensitive name
// that matches one device. An ambiguous name is an error that lists the matches.
func resolveDeviceRef(devices []remoteserver.PublicDevice, ref string) (string, error) {
	for _, d := range devices {
		if d.ID == ref {
			return d.ID, nil
		}
	}
	var matches []remoteserver.PublicDevice
	for _, d := range devices {
		if strings.EqualFold(d.Name, ref) {
			matches = append(matches, d)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("%w: %s", remoteserver.ErrUnknownDevice, ref)
	case 1:
		return matches[0].ID, nil
	default:
		listed := make([]string, 0, len(matches))
		for _, d := range matches {
			listed = append(listed, fmt.Sprintf("%s (%s)", d.ID, d.Name))
		}
		return "", fmt.Errorf("device name %q is ambiguous: %s; use the device id", ref, strings.Join(listed, ", "))
	}
}

// printPermissions prints one line each for the preset, the projects and the capabilities.
func printPermissions(p remoteserver.Permissions) {
	projects := "all"
	if !p.AllProjects {
		projects = strings.Join(p.Projects, ", ")
	}
	caps := make([]string, 0, len(p.Caps))
	for _, c := range p.Caps {
		caps = append(caps, string(c))
	}
	fmt.Fprintf(cliOut, "%-13s%s\n", "Preset:", p.Preset)
	fmt.Fprintf(cliOut, "%-13s%s\n", "Projects:", projects)
	fmt.Fprintf(cliOut, "%-13s%s\n", "Caps:", strings.Join(caps, ", "))
}

// splitList splits a comma-separated flag value, trimming spaces and dropping empty items.
func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func formatSeen(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format(time.DateTime)
}

func cmdCert(args []string) int {
	if len(args) != 1 || args[0] != "rotate" {
		fmt.Fprintln(cliErr, "usage: fabrik-server cert rotate")
		return 2
	}
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return fail(err)
	}
	fp, err := remoteserver.RotateCert(dir, certHostsForConfig(cfg))
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(cliOut, "New fingerprint: %s\n", fp)
	fmt.Fprintln(cliErr, "warning: every paired device must re-pair; restart a running server to use the new certificate")
	return 0
}

func cmdStatus() int {
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return fail(err)
	}
	fp, err := existingFingerprint(dir)
	if err != nil {
		return fail(err)
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		return fail(err)
	}

	fmt.Fprintf(cliOut, "Data dir:    %s\n", dir)
	fmt.Fprintf(cliOut, "Address:     %s\n", addressLine(cfg.Addr))
	if cfg.AdvertiseAddr != "" {
		fmt.Fprintf(cliOut, "Advertise:   %s\n", cfg.AdvertiseAddr)
	}
	fmt.Fprintf(cliOut, "Roots:       %s\n", valueOr(strings.Join(cfg.Roots, ", "), "(none)"))
	fmt.Fprintf(cliOut, "Terminal:    %t\n", cfg.Terminal)
	fmt.Fprintf(cliOut, "Ports:       %t\n", cfg.PortForwardEnabled())
	fmt.Fprintf(cliOut, "Sandbox:     %t\n", inSandbox())
	fmt.Fprintf(cliOut, "Fingerprint: %s\n", fp)
	fmt.Fprintf(cliOut, "Engine:      %s\n", engineState(dir))
	fmt.Fprintf(cliOut, "Devices:     %d\n", len(store.List()))
	return 0
}

// existingFingerprint returns the certificate fingerprint without creating a
// certificate. It returns a placeholder when cert.pem does not exist yet.
func existingFingerprint(dir string) (string, error) {
	_, err := os.Stat(filepath.Join(dir, "cert.pem"))
	if os.IsNotExist(err) {
		return "(not created yet — run start)", nil
	}
	if err != nil {
		return "", fmt.Errorf("stat certificate: %w", err)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return "", err
	}
	_, fp, err := remoteserver.LoadOrCreateCert(dir, certHostsForConfig(cfg))
	return fp, err
}

// certHosts returns the host from addr as the certificate SAN list, or nil.
func certHosts(addr string) []string {
	host, _, _, err := remoteserver.ResolveListenAddr(addr)
	if err != nil || host == "" {
		return nil
	}
	return []string{host}
}

// certHostsForConfig returns every host a paired device may use to reach the server: the bind host
// and, when set, the advertise host. Both must be in the certificate SANs.
func certHostsForConfig(cfg remoteserver.Config) []string {
	hosts := certHosts(cfg.Addr)
	if cfg.AdvertiseAddr != "" {
		hosts = append(hosts, certHosts(cfg.AdvertiseAddr)...)
	}
	return dedupeStrings(hosts)
}

// advertisePairAddr returns the advertise address with a real port: its own port when given, else the
// bound port from cfgAddr (a bare advertise IP reuses the server's port).
func advertisePairAddr(advertise, bindAddr string) (string, error) {
	host, port, persist, err := remoteserver.ResolveListenAddr(advertise)
	if err != nil {
		return "", err
	}
	if !persist && port != "0" {
		return net.JoinHostPort(host, port), nil
	}
	_, bindPort, _, err := remoteserver.ResolveListenAddr(bindAddr)
	if err != nil {
		return "", err
	}
	if bindPort == "" || bindPort == "0" {
		return "", errors.New("no port chosen yet; run fabrik-server start first")
	}
	return net.JoinHostPort(host, bindPort), nil
}

// dedupeStrings returns values without duplicates, keeping the first occurrence.
func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// engineState reports whether an engine holds the lock in dir and who it is.
func engineState(dir string) string {
	release, holder, err := remoteserver.AcquireEngineLock(dir, "server")
	if err == nil {
		release()
		return "not running"
	}
	if errors.Is(err, remoteserver.ErrEngineLocked) {
		return fmt.Sprintf("running (kind=%s pid=%d since %s)", holder.Kind, holder.PID,
			holder.Since.Local().Format(time.DateTime))
	}
	return fmt.Sprintf("unknown (%v)", err)
}

// addressLine describes the configured address. A bare IP has no port until the first start.
func addressLine(addr string) string {
	if _, _, persist, err := remoteserver.ResolveListenAddr(addr); err == nil && persist {
		return addr + " (port chosen at first start)"
	}
	return valueOr(addr, "(not configured)")
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// detectAutoAddr resolves --addr auto: the Tailscale IP first, then the host's primary private IPv4.
func detectAutoAddr(ctx context.Context) (string, error) {
	if ip, err := detectTailscaleIP(ctx); err == nil && ip != "" {
		return ip, nil
	}
	return detectAutoListenIP()
}

// autoListenAddr gives the address --addr auto detected the port the saved address already uses. A sandbox
// container comes up on a new Docker bridge IP on every start, so the saved port follows the new IP; otherwise
// only the same host keeps its port.
func autoListenAddr(saved, detected string) string {
	kept := remoteserver.KeepSavedPort(saved, detected)
	if kept != detected || !sandboxDetected() {
		// An explicit port, a host change outside a sandbox, or no saved port.
		return kept
	}
	_, port, savedPersist, err := remoteserver.ResolveListenAddr(saved)
	if err != nil || savedPersist || port == "" || port == "0" {
		return kept
	}
	host, _, detectedPersist, err := remoteserver.ResolveListenAddr(detected)
	if err != nil || !detectedPersist {
		return kept
	}
	return net.JoinHostPort(host, port)
}

// detectPrimaryPrivateIPv4 collects the IPv4 addresses of every up interface and ranks them with
// pickPrimaryPrivateIPv4. This is container-safe: a Tailscale CGNAT address wins over a Docker
// bridge's RFC1918 address even when the bridge interface comes first.
func detectPrimaryPrivateIPv4() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", fmt.Errorf("list interfaces: %w", err)
	}
	var ips []net.IP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				ips = append(ips, ipNet.IP)
			}
		}
	}
	return pickPrimaryPrivateIPv4(ips)
}

// pickPrimaryPrivateIPv4 ranks allowed IPv4 addresses for --addr auto: a Tailscale CGNAT address
// first, then any other non-loopback private IPv4, then loopback as the last resort. The ranking is
// independent of slice order.
func pickPrimaryPrivateIPv4(ips []net.IP) (string, error) {
	var other, loopback string
	for _, ip := range ips {
		ip4 := ip.To4()
		if ip4 == nil || !remoteserver.AllowedIP(ip4) {
			continue
		}
		switch {
		case ip4.IsLoopback():
			if loopback == "" {
				loopback = ip4.String()
			}
		case remoteserver.IsTailscaleCGNAT(ip4):
			return ip4.String(), nil
		case other == "":
			other = ip4.String()
		}
	}
	switch {
	case other != "":
		return other, nil
	case loopback != "":
		return loopback, nil
	default:
		return "", errors.New("no private IPv4 address found")
	}
}

// cmdProviders runs the provider management subcommands.
func cmdProviders(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(cliErr, "usage: fabrik-server providers status | install [all|claude|opencode|cursor|antigravity] | "+
			"login [claude|opencode|cursor|antigravity]")
		return 2
	}
	switch args[0] {
	case "status":
		return cmdProvidersStatus()
	case "install":
		return cmdProvidersInstall(args[1:])
	case "login":
		return cmdProvidersLogin(args[1:])
	default:
		fmt.Fprintf(cliErr, "fabrik-server: unknown providers command %q\n", args[0])
		return 2
	}
}

// cmdProvidersStatus prints installed vs latest versions for every ACP provider.
func cmdProvidersStatus() int {
	infos, err := canvasapi.CheckProviderVersions(true)
	if err != nil {
		return fail(fmt.Errorf("check provider versions: %w", err))
	}
	tw := tabwriter.NewWriter(cliOut, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PROVIDER\tBINARY\tINSTALLED\tVERSION\tLATEST\tSTATUS")
	for _, info := range infos {
		installed := "no"
		if info.Installed {
			installed = "yes"
		}
		status := info.Status
		if info.Error != "" {
			status += " (" + info.Error + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			info.Provider, info.Binary, installed,
			orDash(info.InstalledVersion), orDash(info.LatestVersion), orDash(status))
	}
	_ = tw.Flush()
	return 0
}

// cmdProvidersInstall installs or updates the named provider, or every provider when no name is given or the
// name is "all".
func cmdProvidersInstall(args []string) int {
	if len(args) > 1 {
		fmt.Fprintln(cliErr, "usage: fabrik-server providers install [all|claude|opencode|cursor|antigravity]")
		return 2
	}
	name := "all"
	if len(args) == 1 {
		name = args[0]
	}
	names, err := expandProviderNames(name)
	if err != nil {
		return fail(err)
	}
	failed := false
	for _, provider := range names {
		res, err := installProvider(provider)
		switch {
		case err != nil:
			fmt.Fprintf(cliErr, "%s: %v\n", provider, err)
			failed = true
		case !res.Success:
			msg := res.Error
			if msg == "" {
				msg = "install failed"
			}
			fmt.Fprintf(cliErr, "%s: %s\n", provider, msg)
			failed = true
		default:
			fmt.Fprintf(cliOut, "%s: %s %s -> %s\n", provider, res.Action,
				valueOr(res.PreviousVersion, "(none)"), valueOr(res.CurrentVersion, "(unknown)"))
		}
	}
	if failed {
		return 1
	}
	return 0
}

// cmdProvidersLogin runs each provider's interactive sign-in command on this terminal. With no argument it
// walks through every provider in order; a failed sign-in is reported and the remaining providers still run.
func cmdProvidersLogin(args []string) int {
	if len(args) == 0 {
		args = providerNames
	}
	failed := false
	for _, arg := range args {
		name, ok := canonicalProviderName(arg)
		if !ok {
			fmt.Fprintf(cliErr, "fabrik-server: unknown provider %q; use %s\n", arg, strings.Join(providerNames, ", "))
			failed = true
			continue
		}
		argv, _ := providerLoginCommand(name)
		fmt.Fprintf(cliOut, "running: %s\n", strings.Join(argv, " "))
		if err := runProviderLogin(argv); err != nil {
			fmt.Fprintf(cliErr, "fabrik-server: %s login: %v\n", name, err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

// expandProviderNames resolves "all" or validates one provider id or alias.
func expandProviderNames(arg string) ([]string, error) {
	if arg == "all" {
		return append([]string(nil), providerNames...), nil
	}
	name, ok := canonicalProviderName(arg)
	if !ok {
		return nil, fmt.Errorf("unknown provider %q; use all, %s", arg, strings.Join(providerNames, ", "))
	}
	return []string{name}, nil
}

// canonicalProviderName resolves a provider id or one of the executable aliases the sandbox scripts accept.
func canonicalProviderName(name string) (string, bool) {
	if alias, ok := providerAliases[name]; ok {
		name = alias
	}
	if slices.Contains(providerNames, name) {
		return name, true
	}
	return "", false
}

// providerLoginCommand returns the interactive auth argv for a provider.
func providerLoginCommand(name string) ([]string, bool) {
	switch name {
	case "claude":
		return []string{"claude", "auth", "login"}, true
	case "opencode":
		return []string{"opencode", "auth", "login"}, true
	case "cursor":
		return []string{"cursor-agent", "login"}, true
	case "antigravity":
		// agy has no login subcommand; auth runs through its ACP entry point.
		return []string{"agy", "acp", "--login"}, true
	default:
		return nil, false
	}
}

// runProviderLoginCommand runs argv attached to the terminal. Tests replace runProviderLogin.
func runProviderLoginCommand(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// cmdDoctor prints a concise sandbox and environment diagnostic report.
func cmdDoctor() int {
	dir, err := serverDir()
	if err != nil {
		return fail(err)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		return fail(err)
	}

	fmt.Fprintf(cliOut, "Sandbox:     %s\n", sandboxLabel(inSandbox(), os.Getenv("FABRIK_SANDBOX_PROFILE")))
	fmt.Fprintf(cliOut, "Data dir:    %s\n", dir)
	fmt.Fprintf(cliOut, "Bind addr:   %s\n", addressLine(cfg.Addr))
	fmt.Fprintf(cliOut, "Advertise:   %s\n", valueOr(cfg.AdvertiseAddr, "(none)"))
	if len(cfg.Roots) == 0 {
		fmt.Fprintln(cliOut, "Roots:       (none)")
	} else {
		fmt.Fprintf(cliOut, "Roots:       %s\n", strings.Join(cfg.Roots, ", "))
		for _, r := range cfg.Roots {
			fmt.Fprintf(cliOut, "  %s: %s\n", r, writableLabel(r))
		}
	}
	fmt.Fprintf(cliOut, "Terminal:    %t\n", cfg.Terminal)
	fmt.Fprintf(cliOut, "Ports:       %t\n", cfg.PortForwardEnabled())
	fmt.Fprintf(cliOut, "fabrik CLI:  %s\n", toolLabel("fabrik"))
	fmt.Fprintf(cliOut, "rtk:         %s\n", toolLabel("rtk"))
	fmt.Fprintf(cliOut, "Git identity: %s\n", gitIdentityLabel())
	fmt.Fprintf(cliOut, "gh auth:     %s\n", ghAuthLabel())
	fmt.Fprintf(cliOut, "Tools:       %s\n", valueOr(strings.Join(detectTools(doctorTools), ", "), "(none)"))

	fmt.Fprintln(cliOut, "\nACP providers:")
	if infos, err := canvasapi.CheckProviderVersions(true); err != nil {
		fmt.Fprintf(cliOut, "  unavailable: %v\n", err)
	} else {
		tw := tabwriter.NewWriter(cliOut, 2, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  PROVIDER\tINSTALLED\tVERSION\tSTATUS")
		for _, info := range infos {
			installed := "no"
			if info.Installed {
				installed = "yes"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", info.Provider, installed,
				orDash(info.InstalledVersion), orDash(info.Status))
		}
		_ = tw.Flush()
	}

	t3Snap := t3StatusSnapshot()
	fmt.Fprintln(cliOut, "\nT3 Code engine:")
	fmt.Fprintf(cliOut, "  Binary:      %s\n", valueOr(t3Snap.BinaryPath, "not found (run fabrik-server t3 install)"))
	fmt.Fprintf(cliOut, "  State:       %s\n", t3Snap.State)
	if t3Snap.Version != "" {
		fmt.Fprintf(cliOut, "  Version:     %s\n", t3Snap.Version)
	}
	if t3Snap.Origin != "" {
		fmt.Fprintf(cliOut, "  Origin:      %s\n", t3Snap.Origin)
	}
	mcpStatus := t3engine.InspectFabrikMCPWiring("")
	fmt.Fprintln(cliOut, "  Fabrik MCP:")
	for _, mcfg := range mcpStatus.Configs {
		label := "missing"
		switch {
		case mcfg.Wired:
			label = "wired"
		case mcfg.Error != "":
			label = "error (" + mcfg.Error + ")"
		case mcfg.Exists:
			label = "not wired"
		}
		fmt.Fprintf(cliOut, "    %-15s %s (%s)\n", mcfg.Kind+":", label, ghHostsLabel(mcfg.Path))
	}

	fmt.Fprintln(cliOut, "\nListening ports:")
	if ports, err := remoteserver.ListListeningPorts(0); err != nil {
		fmt.Fprintf(cliOut, "  unavailable: %v\n", err)
	} else {
		fmt.Fprintf(cliOut, "  %d listening\n", len(ports))
		for i, p := range ports {
			if i >= 10 {
				fmt.Fprintf(cliOut, "  ... and %d more\n", len(ports)-10)
				break
			}
			fmt.Fprintf(cliOut, "  %d/%s %s\n", p.Port, valueOr(p.Bind, "0.0.0.0"), valueOr(p.Process, ""))
		}
	}
	return 0
}

// sandboxLabel renders the sandbox state with an optional profile.
func sandboxLabel(sandbox bool, profile string) string {
	switch {
	case !sandbox:
		return "no"
	case profile != "":
		return "yes (" + profile + ")"
	default:
		return "yes"
	}
}

// writableLabel probes whether dir accepts a new file, without leaving one behind.
func writableLabel(dir string) string {
	info, err := os.Stat(dir)
	if err != nil {
		return "missing"
	}
	if !info.IsDir() {
		return "not a directory"
	}
	f, err := os.CreateTemp(dir, ".fabrik-doctor-*")
	if err != nil {
		return "not writable"
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return "writable"
}

// toolLabel reports where an executable resolves from, or that it is absent.
func toolLabel(name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return "not found"
}

// gitIdentityLabel reports the commit identity agent runs inherit, or how to set it. The values are read
// best-effort: a missing git binary or an unset key reads as not configured.
func gitIdentityLabel() string {
	name := gitConfigValue("user.name")
	email := gitConfigValue("user.email")
	switch {
	case name == "" && email == "":
		return "not configured (set git config --global user.name / user.email)"
	case name == "":
		return email + " (git config --global user.name missing)"
	case email == "":
		return name + " (git config --global user.email missing)"
	default:
		return name + " <" + email + ">"
	}
}

// gitConfigValue returns one git config value, or "" when git is missing or the key is unset.
func gitConfigValue(key string) string {
	cmd := exec.Command("git", "config", "--get", key)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ghAuthLabel reports whether the GitHub CLI looks logged in. It is deliberately offline: a token in the
// environment or a stored host file counts, so doctor never waits on the network.
func ghAuthLabel() string {
	if os.Getenv("GH_TOKEN") != "" || os.Getenv("GITHUB_TOKEN") != "" {
		return "token from GH_TOKEN/GITHUB_TOKEN"
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return "gh not installed"
	}
	for _, path := range ghHostsPaths() {
		if _, err := os.Stat(path); err == nil {
			return "logged in (" + ghHostsLabel(path) + ")"
		}
	}
	return "not logged in (run gh auth login)"
}

// ghHostsPaths returns the places the GitHub CLI stores its logins, in check order.
func ghHostsPaths() []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths, filepath.Join(home, ".config", "gh", "hosts.yml"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		paths = append(paths, filepath.Join(appData, "GitHub CLI", "hosts.yml"))
	}
	return paths
}

// ghHostsLabel renders a hosts file path with the home directory shortened, so doctor stays readable.
func ghHostsLabel(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.Join("~", rel)
		}
	}
	return path
}

// orDash returns v, or "-" when it is empty, so table cells stay readable.
func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

func cmdService(args []string) int {
	if len(args) != 1 || (args[0] != "install" && args[0] != "uninstall") {
		fmt.Fprintln(cliErr, "usage: fabrik-server service install | service uninstall")
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(fmt.Errorf("locate executable: %w", err))
	}
	goos := runtime.GOOS
	path, content, err := remoteserver.ServiceUnit(goos, exe, []string{"start"})
	if err != nil {
		return fail(err)
	}

	if args[0] == "uninstall" {
		return serviceUninstall(goos, path)
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fail(fmt.Errorf("write %s: %w", path, err))
		}
		fmt.Fprintf(cliOut, "wrote %s\n", path)
	}
	cmds, err := remoteserver.ServiceInstallCommands(goos, exe, path)
	if err != nil {
		return fail(err)
	}
	pre, err := remoteserver.ServicePreInstallCommands(goos, path)
	if err != nil {
		return fail(err)
	}
	for _, c := range pre {
		// Best effort: the service may not be loaded yet, which is fine.
		cmd := exec.Command(c[0], c[1:]...)
		proc.HideWindow(cmd)
		_ = cmd.Run()
	}
	if code := runCommands(cmds); code != 0 {
		return code
	}
	if goos == "linux" {
		fmt.Fprintln(cliOut, "to keep it running after logout, run: loginctl enable-linger $USER")
	}
	return 0
}

// serviceUninstall stops and deregisters the service, then removes its unit file.
// Failing commands (for example, the service was never installed) are reported
// and skipped.
func serviceUninstall(goos, path string) int {
	cmds, err := remoteserver.ServiceUninstallCommands(goos, path)
	if err != nil {
		return fail(err)
	}
	for _, c := range cmds {
		fmt.Fprintf(cliOut, "running: %s\n", strings.Join(c, " "))
		cmd := exec.Command(c[0], c[1:]...)
		proc.HideWindow(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(cliErr, "warning: %v: %s\n", err, strings.TrimSpace(string(out)))
		}
	}
	if path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fail(fmt.Errorf("remove %s: %w", path, err))
		}
		fmt.Fprintf(cliOut, "removed %s\n", path)
	}
	return 0
}

// runCommands runs each argv in order, printing it first. It stops at the first failure.
func runCommands(cmds [][]string) int {
	for _, c := range cmds {
		fmt.Fprintf(cliOut, "running: %s\n", strings.Join(c, " "))
		cmd := exec.Command(c[0], c[1:]...)
		proc.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Fprintf(cliErr, "fabrik-server: %v: %s\n", err, strings.TrimSpace(string(out)))
			return 1
		}
	}
	return 0
}

type t3CLIStatus struct {
	Installed       bool   `json:"installed"`
	State           string `json:"state"`
	BinaryPath      string `json:"binary_path,omitempty"`
	Version         string `json:"version,omitempty"`
	PinnedVersion   string `json:"pinned_version"`
	ProtocolVersion int    `json:"protocol_version"`
	BaseDir         string `json:"base_dir,omitempty"`
	Origin          string `json:"origin,omitempty"`
	Attached        bool   `json:"attached"`
	LastError       string `json:"last_error,omitempty"`
}

func cmdT3(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(cliErr, "usage: fabrik-server t3 status [--json] | t3 install")
		return 2
	}
	switch args[0] {
	case "status":
		return cmdT3Status(args[1:])
	case "install":
		return cmdT3Install(args[1:])
	default:
		fmt.Fprintf(cliErr, "fabrik-server: unknown t3 command %q\n", args[0])
		return 2
	}
}

func cmdT3Status(args []string) int {
	fs := flag.NewFlagSet("t3 status", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	jsonOut := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(cliErr, "usage: fabrik-server t3 status [--json]")
		return 2
	}
	snap := t3StatusSnapshot()
	if *jsonOut {
		enc := json.NewEncoder(cliOut)
		enc.SetIndent("", "  ")
		if err := enc.Encode(snap); err != nil {
			return fail(err)
		}
		return 0
	}
	fmt.Fprintf(cliOut, "Installed:   %t\n", snap.Installed)
	fmt.Fprintf(cliOut, "State:       %s\n", snap.State)
	fmt.Fprintf(cliOut, "Binary:      %s\n", valueOr(snap.BinaryPath, "not found (run fabrik-server t3 install)"))
	if snap.Version != "" {
		fmt.Fprintf(cliOut, "Version:     %s\n", snap.Version)
	}
	fmt.Fprintf(cliOut, "Pinned:      %s\n", snap.PinnedVersion)
	fmt.Fprintf(cliOut, "Protocol:    %d\n", snap.ProtocolVersion)
	fmt.Fprintf(cliOut, "Base dir:    %s\n", valueOr(snap.BaseDir, "(default)"))
	if snap.Origin != "" {
		fmt.Fprintf(cliOut, "Origin:      %s\n", snap.Origin)
	}
	if snap.Attached {
		fmt.Fprintf(cliOut, "Attached:    %t\n", snap.Attached)
	}
	if snap.LastError != "" && snap.Installed {
		fmt.Fprintf(cliOut, "Last error:  %s\n", snap.LastError)
	}
	return 0
}

func cmdT3Install(args []string) int {
	fs := flag.NewFlagSet("t3 install", flag.ContinueOnError)
	fs.SetOutput(cliErr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(cliErr, "usage: fabrik-server t3 install")
		return 2
	}
	res, err := installT3Engine(context.Background())
	if err != nil {
		return fail(err)
	}
	action := "installed"
	if res.Updated {
		action = "updated"
	}
	fmt.Fprintf(cliOut, "t3: %s %s (version %s)\n", action,
		valueOr(res.BinaryPath, "(unknown)"), valueOr(res.Version, "(unknown)"))
	return 0
}

func t3StatusSnapshot() t3CLIStatus {
	sup := t3engine.New(t3engine.Config{})
	st := sup.Status()
	bin := t3engine.DiscoverBinary("")
	if bin == "" {
		bin = st.BinaryPath
	}
	installed := bin != "" && st.State != t3engine.StateNotInstalled
	snap := t3CLIStatus{
		Installed:       installed,
		State:           string(st.State),
		BinaryPath:      bin,
		Version:         st.Version,
		PinnedVersion:   st.PinnedVersion,
		ProtocolVersion: st.ProtocolVersion,
		BaseDir:         st.BaseDir,
		Origin:          st.Origin,
		Attached:        st.Attached,
		LastError:       st.LastError,
	}
	if !installed {
		snap.State = string(t3engine.StateNotInstalled)
		snap.BinaryPath = ""
		return snap
	}
	if origin, version, ok := probeT3Runtime(st.BaseDir); ok {
		snap.State = string(t3engine.StateRunning)
		snap.Attached = true
		snap.Origin = origin
		if version != "" {
			snap.Version = version
		}
	}
	return snap
}

func probeT3Runtime(baseDir string) (origin, version string, ok bool) {
	if strings.TrimSpace(baseDir) == "" {
		return "", "", false
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, "userdata", "server-runtime.json"))
	if err != nil {
		return "", "", false
	}
	var rt struct {
		Port          int    `json:"port"`
		Origin        string `json:"origin"`
		ServerVersion string `json:"serverVersion"`
	}
	if json.Unmarshal(raw, &rt) != nil {
		return "", "", false
	}
	origin = strings.TrimSpace(rt.Origin)
	if origin == "" && rt.Port > 0 {
		origin = fmt.Sprintf("http://127.0.0.1:%d", rt.Port)
	}
	if origin == "" {
		return "", "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(origin, "/")+"/.well-known/t3/environment", nil)
	if err != nil {
		return "", "", false
	}
	resp, err := (&http.Client{Timeout: 500 * time.Millisecond}).Do(req)
	if err != nil {
		return "", "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", false
	}
	var env struct {
		ServerVersion string `json:"serverVersion"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&env)
	if v := strings.TrimSpace(env.ServerVersion); v != "" {
		return origin, v, true
	}
	return origin, strings.TrimSpace(rt.ServerVersion), true
}
