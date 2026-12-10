// Provider CLI version checking, installation, and update lifecycle for ACP backends.
package canvasapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	osexec "os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	providerVersionCacheTTL    = 5 * time.Minute
	providerVersionHTTPTimeout = 6 * time.Second
	providerActionTimeout      = 3 * time.Minute
	maxProviderOutputBytes     = 8192

	defaultOpenCodeLatestURL = "https://opencode.ai/update/api/latest/cli/npm"
	defaultOpenCodeNPMURL    = "https://registry.npmjs.org/@opencode/cli/latest"
	defaultClaudeLatestURL   = "https://storage.googleapis.com/claude-code-dist-86c565f3-f756-42ad-8dfa-d59b1c096819/" +
		"claude-code-releases/latest"
	defaultClaudeNPMURL        = "https://registry.npmjs.org/@anthropic-ai/claude-code/latest"
	defaultCursorInstallWinURL = "https://cursor.com/install?win32=true"
	defaultCursorInstallURL    = "https://cursor.com/install"
	defaultAntigravityBaseURL  = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app"
)

// ProviderVersionInfo describes installed vs upstream version status and install/update metadata
// for one configured ACP provider.
type ProviderVersionInfo struct {
	Status           string `json:"status"` // "up_to_date" | "update_available" | "not_installed" | "unknown"
	InstallSource    string `json:"install_source,omitempty"`
	ResolvedPath     string `json:"resolved_path,omitempty"`
	CheckedAt        string `json:"checked_at"`
	InstalledVersion string `json:"installed_version,omitempty"`
	InstalledRaw     string `json:"installed_raw,omitempty"`
	Binary           string `json:"binary"`
	LatestVersion    string `json:"latest_version,omitempty"`
	Provider         string `json:"provider"`
	Error            string `json:"error,omitempty"`
	InstallMethod    string `json:"install_method,omitempty"`
	ManualCommand    string `json:"manual_command,omitempty"`
	CanInstall       bool   `json:"can_install"`
	CanUpdate        bool   `json:"can_update"`
	UpdateAvailable  bool   `json:"update_available"`
	Installed        bool   `json:"installed"`
}

// ProviderActionResult describes the outcome of installing or updating one provider CLI.
type ProviderActionResult struct {
	Provider        string              `json:"provider"`
	Action          string              `json:"action"` // "install" | "update"
	PreviousVersion string              `json:"previous_version,omitempty"`
	CurrentVersion  string              `json:"current_version,omitempty"`
	Output          string              `json:"output,omitempty"`
	Error           string              `json:"error,omitempty"`
	Status          ProviderVersionInfo `json:"status"`
	Success         bool                `json:"success"`
}

type providerVersionDeps struct {
	Runner             exec.Runner
	HTTPClient         *http.Client
	Stat               func(string) (os.FileInfo, error)
	Lstat              func(string) (os.FileInfo, error)
	Readlink           func(string) (string, error)
	Remove             func(string) error
	Symlink            func(string, string) error
	GOOS               string
	GOARCH             string
	HomeDir            string
	LocalAppData       string
	AppData            string
	OpenCodeLatestURL  string
	OpenCodeNPMURL     string
	ClaudeLatestURL    string
	ClaudeNPMURL       string
	CursorInstallURL   string
	AntigravityBaseURL string
}

func (d providerVersionDeps) stat(p string) (os.FileInfo, error) {
	if d.Stat != nil {
		return d.Stat(p)
	}
	return os.Stat(p)
}

func (d providerVersionDeps) lstat(p string) (os.FileInfo, error) {
	if d.Lstat != nil {
		return d.Lstat(p)
	}
	return os.Lstat(p)
}

func (d providerVersionDeps) readlink(p string) (string, error) {
	if d.Readlink != nil {
		return d.Readlink(p)
	}
	return os.Readlink(p)
}

func (d providerVersionDeps) remove(p string) error {
	if d.Remove != nil {
		return d.Remove(p)
	}
	return os.Remove(p)
}

func (d providerVersionDeps) symlink(oldname, newname string) error {
	if d.Symlink != nil {
		return d.Symlink(oldname, newname)
	}
	return os.Symlink(oldname, newname)
}

func (d providerVersionDeps) canProbeCandidates(runner exec.Runner) bool {
	if _, isOS := runner.(exec.OSRunner); isOS {
		return true
	}
	return d.Stat != nil
}

func defaultProviderVersionDeps() providerVersionDeps {
	home, herr := os.UserHomeDir()
	if herr != nil {
		home = ""
	}
	goos := runtime.GOOS
	cursorURL := defaultCursorInstallURL
	if goos == "windows" {
		cursorURL = defaultCursorInstallWinURL
	}
	return providerVersionDeps{
		Runner:             exec.OSRunner{},
		HTTPClient:         &http.Client{Timeout: providerVersionHTTPTimeout},
		GOOS:               goos,
		GOARCH:             runtime.GOARCH,
		HomeDir:            home,
		LocalAppData:       os.Getenv("LOCALAPPDATA"),
		AppData:            os.Getenv("APPDATA"),
		OpenCodeLatestURL:  defaultOpenCodeLatestURL,
		OpenCodeNPMURL:     defaultOpenCodeNPMURL,
		ClaudeLatestURL:    defaultClaudeLatestURL,
		ClaudeNPMURL:       defaultClaudeNPMURL,
		CursorInstallURL:   cursorURL,
		AntigravityBaseURL: defaultAntigravityBaseURL,
	}
}

func (d providerVersionDeps) withDefaults() providerVersionDeps {
	def := defaultProviderVersionDeps()
	if d.Runner == nil {
		d.Runner = def.Runner
	}
	if d.HTTPClient == nil {
		d.HTTPClient = def.HTTPClient
	}
	if d.GOOS == "" {
		d.GOOS = def.GOOS
	}
	if d.GOARCH == "" {
		d.GOARCH = def.GOARCH
	}
	if d.HomeDir == "" {
		d.HomeDir = def.HomeDir
	}
	if d.LocalAppData == "" {
		d.LocalAppData = def.LocalAppData
	}
	if d.AppData == "" {
		d.AppData = def.AppData
	}
	if d.OpenCodeLatestURL == "" {
		d.OpenCodeLatestURL = def.OpenCodeLatestURL
	}
	if d.OpenCodeNPMURL == "" {
		d.OpenCodeNPMURL = def.OpenCodeNPMURL
	}
	if d.ClaudeLatestURL == "" {
		d.ClaudeLatestURL = def.ClaudeLatestURL
	}
	if d.ClaudeNPMURL == "" {
		d.ClaudeNPMURL = def.ClaudeNPMURL
	}
	if d.CursorInstallURL == "" {
		if d.GOOS == "windows" {
			d.CursorInstallURL = defaultCursorInstallWinURL
		} else {
			d.CursorInstallURL = defaultCursorInstallURL
		}
	}
	if d.AntigravityBaseURL == "" {
		d.AntigravityBaseURL = def.AntigravityBaseURL
	}
	return d
}

type providerVersionCache struct {
	at   time.Time
	data []ProviderVersionInfo
	mu   sync.Mutex
}

//nolint:gochecknoglobals // version cache is intentionally process-wide and mutex-guarded.
var defaultProviderVersionCache = &providerVersionCache{}

func (c *providerVersionCache) clear() {
	c.mu.Lock()
	c.at = time.Time{}
	c.data = nil
	c.mu.Unlock()
}

func (c *providerVersionCache) snapshot() ([]ProviderVersionInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < providerVersionCacheTTL && len(c.data) > 0 {
		out := make([]ProviderVersionInfo, len(c.data))
		copy(out, c.data)
		return out, true
	}
	return nil, false
}

func (c *providerVersionCache) set(items []ProviderVersionInfo) {
	c.mu.Lock()
	c.at = time.Now()
	c.data = make([]ProviderVersionInfo, len(items))
	copy(c.data, items)
	c.mu.Unlock()
}

func clearProviderVersionCache() {
	defaultProviderVersionCache.clear()
}

//nolint:gochecknoglobals // action locks are intentionally process-wide and mutex-guarded.
var providerActionLocks = struct {
	locks map[canvasacp.Provider]*sync.Mutex
	mu    sync.Mutex
}{
	locks: map[canvasacp.Provider]*sync.Mutex{},
}

func lockProviderAction(p canvasacp.Provider) func() {
	providerActionLocks.mu.Lock()
	m, ok := providerActionLocks.locks[p]
	if !ok {
		m = &sync.Mutex{}
		providerActionLocks.locks[p] = m
	}
	providerActionLocks.mu.Unlock()
	m.Lock()
	return m.Unlock
}

var (
	semverExtractRe = regexp.MustCompile(`(?:^|[\svV])(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)`)
	cursorCalverRe  = regexp.MustCompile(`(\d{4}\.\d{1,2}\.\d{1,2}(?:-\d{2}-\d{2}-\d{2})?-[0-9a-fA-F]+)`)
	cursorDateRe    = regexp.MustCompile(`(\d{4}\.\d{1,2}\.\d{1,2})`)
	cursorPSVerRe   = regexp.MustCompile(`\$version\s*=\s*'([^']+)'`)
	cursorURLVerRe  = regexp.MustCompile(`downloads\.cursor\.com/(?:lab|prod)/([^/"']+)/`)
	oscEscapeRe     = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	vtAnsiEscapeRe  = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
)

type installOrigin string

const (
	originNative installOrigin = "native"
	originWinGet installOrigin = "winget"
	originScoop  installOrigin = "scoop"
	originBrew   installOrigin = "brew"
	originBun    installOrigin = "bun"
	originNPM    installOrigin = "npm"
	originPNPM   installOrigin = "pnpm"
	originYarn   installOrigin = "yarn"
)

// isBrewPath reports whether a binary path sits in a Homebrew prefix.
func isBrewPath(lower string) bool {
	return strings.Contains(lower, "/homebrew/") ||
		strings.Contains(lower, "/cellar/") ||
		strings.Contains(lower, "/linuxbrew/")
}

func detectInstallOrigin(resolvedPath string, runner exec.Runner) installOrigin {
	p := strings.TrimSpace(resolvedPath)
	if p == "" {
		return originNative
	}
	if _, isOS := runner.(exec.OSRunner); isOS {
		if realPath, err := filepath.EvalSymlinks(p); err == nil && strings.TrimSpace(realPath) != "" {
			p = realPath
		}
	}
	lower := strings.ReplaceAll(strings.ToLower(filepath.ToSlash(p)), "\\", "/")
	switch {
	case strings.Contains(lower, "/winget/"):
		return originWinGet
	case strings.Contains(lower, "/scoop/"):
		return originScoop
	case isBrewPath(lower):
		return originBrew
	case strings.Contains(lower, "/.bun/"):
		return originBun
	case strings.Contains(lower, "/pnpm/"):
		return originPNPM
	case strings.Contains(lower, "/yarn/"):
		return originYarn
	case strings.Contains(lower, "/npm/") || strings.Contains(lower, "/node_modules/"):
		return originNPM
	default:
		return originNative
	}
}

func installOriginLabel(origin installOrigin) string {
	switch origin {
	case originWinGet:
		return "WinGet"
	case originScoop:
		return "Scoop"
	case originBrew:
		return "Homebrew"
	case originBun:
		return "Bun"
	case originNPM:
		return "npm"
	case originPNPM:
		return "pnpm"
	case originYarn:
		return "yarn"
	case originNative:
		return "Official CLI"
	default:
		return "Official CLI"
	}
}

func normalizeProviderVersion(provider canvasacp.Provider, raw string) string {
	firstLine := strings.TrimSpace(raw)
	if idx := strings.IndexByte(firstLine, '\n'); idx >= 0 {
		firstLine = strings.TrimSpace(firstLine[:idx])
	}
	if firstLine == "" {
		return ""
	}
	if provider == canvasacp.ProviderCursor {
		if m := cursorCalverRe.FindStringSubmatch(firstLine); len(m) == 2 {
			return m[1]
		}
		if m := cursorDateRe.FindStringSubmatch(firstLine); len(m) == 2 {
			return m[1]
		}
		return strings.TrimPrefix(firstLine, "v")
	}
	if m := semverExtractRe.FindStringSubmatch(firstLine); len(m) == 2 {
		return m[1]
	}
	return strings.TrimPrefix(firstLine, "v")
}

func parseCursorDateTuple(v string) (y, m, d int, ok bool) {
	match := cursorDateRe.FindStringSubmatch(v)
	if len(match) != 2 {
		return 0, 0, 0, false
	}
	parts := strings.Split(match[1], ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	d, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return y, m, d, true
}

func compareProviderVersions(
	provider canvasacp.Provider,
	installed, latest string,
) (updateAvailable bool, comparable bool) {
	inst := strings.TrimSpace(installed)
	lat := strings.TrimSpace(latest)
	if inst == "" || lat == "" {
		return false, false
	}
	if provider == canvasacp.ProviderCursor {
		iy, im, id, ok1 := parseCursorDateTuple(inst)
		ly, lm, ld, ok2 := parseCursorDateTuple(lat)
		if !ok1 || !ok2 {
			return inst != lat, true
		}
		if iy != ly {
			return iy < ly, true
		}
		if im != lm {
			return im < lm, true
		}
		if id != ld {
			return id < ld, true
		}
		return inst != lat, true
	}
	vi := "v" + strings.TrimPrefix(inst, "v")
	vl := "v" + strings.TrimPrefix(lat, "v")
	if !semver.IsValid(vi) || !semver.IsValid(vl) {
		return false, false
	}
	return semver.Compare(vi, vl) < 0, true
}

func candidateBinaryPaths(provider canvasacp.Provider, deps providerVersionDeps) []string {
	home := strings.TrimSpace(deps.HomeDir)
	localApp := strings.TrimSpace(deps.LocalAppData)
	appData := strings.TrimSpace(deps.AppData)
	var out []string
	if deps.GOOS == "windows" {
		return append(out, windowsBinaryPaths(provider, home, localApp, appData)...)
	}

	switch provider {
	case canvasacp.ProviderOpenCode:
		if home != "" {
			out = append(out,
				filepath.Join(home, ".opencode", "bin", "opencode"),
				filepath.Join(home, ".bun", "bin", "opencode"),
				filepath.Join(home, ".local", "bin", "opencode"),
			)
		}
		out = append(out, "/opt/homebrew/bin/opencode", "/usr/local/bin/opencode")
	case canvasacp.ProviderClaude:
		if home != "" {
			out = append(out, filepath.Join(home, ".local", "bin", "claude"))
		}
		out = append(out, "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	case canvasacp.ProviderCursor:
		if home != "" {
			out = append(out,
				filepath.Join(home, ".local", "bin", "cursor-agent"),
				filepath.Join(home, ".cursor", "bin", "cursor-agent"),
				filepath.Join(home, ".local", "bin", "agent"),
				filepath.Join(home, ".cursor", "bin", "agent"),
			)
		}
		out = append(out, "/opt/homebrew/bin/cursor-agent", "/usr/local/bin/cursor-agent")
	case canvasacp.ProviderAntigravity:
		if home != "" {
			out = append(out,
				filepath.Join(home, ".local", "bin", "agy"),
				filepath.Join(home, ".antigravity", "bin", "agy"),
			)
		}
		out = append(out, "/opt/homebrew/bin/agy", "/usr/local/bin/agy")
	case canvasacp.ProviderACP:
		// Generic ACP has no default install location; the binary is user-configured.
		return out
	}
	return out
}

// windowsBinaryPaths lists Windows install locations for one provider.
func windowsBinaryPaths(provider canvasacp.Provider, home, localApp, appData string) []string {
	var out []string
	switch provider {
	case canvasacp.ProviderOpenCode:
		if home != "" {
			out = append(out,
				filepath.Join(home, ".bun", "bin", "opencode.exe"),
				filepath.Join(home, ".opencode", "bin", "opencode.exe"),
			)
		}
		if appData != "" {
			out = append(out, filepath.Join(appData, "npm", "opencode.cmd"))
		}
		if localApp != "" {
			out = append(out, filepath.Join(localApp, "Programs", "opencode", "opencode.exe"))
		}
	case canvasacp.ProviderClaude:
		if home != "" {
			out = append(out, filepath.Join(home, ".local", "bin", "claude.exe"))
		}
		if localApp != "" {
			out = append(out, filepath.Join(localApp, "Microsoft", "WinGet", "Links", "claude.exe"))
		}
		if appData != "" {
			out = append(out, filepath.Join(appData, "npm", "claude.cmd"))
		}
	case canvasacp.ProviderCursor:
		if localApp != "" {
			out = append(out,
				filepath.Join(localApp, "cursor-agent", "cursor-agent.cmd"),
				filepath.Join(localApp, "cursor-agent", "cursor-agent.ps1"),
			)
		}
	case canvasacp.ProviderAntigravity:
		if localApp != "" {
			out = append(out, filepath.Join(localApp, "agy", "bin", "agy.exe"))
		}
		if home != "" {
			out = append(out, filepath.Join(home, ".antigravity", "bin", "agy.exe"))
		}
	case canvasacp.ProviderACP:
		// Generic ACP has no default install location.
		return out
	}
	return out
}

const sandboxProvidersPrefix = "/opt/fabrik/providers/"

// isPathWithinDir reports whether target sits inside dir using cleaned slash paths.
func isPathWithinDir(dir, target string) bool {
	cleanDir := strings.TrimSuffix(path.Clean(filepath.ToSlash(strings.TrimSpace(dir))), "/")
	cleanTarget := path.Clean(filepath.ToSlash(strings.TrimSpace(target)))
	if cleanDir == "" || cleanDir == "." || cleanTarget == "" || cleanTarget == "." {
		return false
	}
	if cleanDir == "/" {
		return strings.HasPrefix(cleanTarget, "/")
	}
	return cleanTarget == cleanDir || strings.HasPrefix(cleanTarget, cleanDir+"/")
}

// isSandboxProviderTarget reports whether a symlink target resolves under /opt/fabrik/providers/.
func isSandboxProviderTarget(linkPath, target string) bool {
	slashTarget := filepath.ToSlash(strings.TrimSpace(target))
	if slashTarget == "" {
		return false
	}
	var resolved string
	if strings.HasPrefix(slashTarget, "/") {
		resolved = path.Clean(slashTarget)
	} else {
		baseDir := path.Dir(path.Clean(filepath.ToSlash(strings.TrimSpace(linkPath))))
		resolved = path.Clean(path.Join(baseDir, slashTarget))
	}
	return strings.HasPrefix(resolved, sandboxProvidersPrefix)
}

// sandboxProviderSymlinkTarget returns the symlink target if p is a Linux symlink
// pointing under /opt/fabrik/providers/.
func sandboxProviderSymlinkTarget(deps providerVersionDeps, p string) (string, bool) {
	if deps.GOOS != "linux" || strings.TrimSpace(p) == "" {
		return "", false
	}
	info, err := deps.lstat(p)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := deps.readlink(p)
	if err != nil || !isSandboxProviderTarget(p, target) {
		return "", false
	}
	return target, true
}

// isSandboxManagedPath reports whether p is inside /opt/fabrik/providers/ or is a symlink pointing there.
func isSandboxManagedPath(deps providerVersionDeps, p string) bool {
	if deps.GOOS != "linux" {
		return false
	}
	slashPath := path.Clean(filepath.ToSlash(strings.TrimSpace(p)))
	if strings.HasPrefix(slashPath, sandboxProvidersPrefix) {
		return true
	}
	_, isSymlink := sandboxProviderSymlinkTarget(deps, p)
	return isSymlink
}

// findHomeInstalledCandidate returns the first non-sandbox binary inside deps.HomeDir
// from candidateBinaryPaths(provider, deps).
func findHomeInstalledCandidate(provider canvasacp.Provider, deps providerVersionDeps) (string, bool) {
	if strings.TrimSpace(deps.HomeDir) == "" {
		return "", false
	}
	for _, candidate := range candidateBinaryPaths(provider, deps) {
		if !isPathWithinDir(deps.HomeDir, candidate) {
			continue
		}
		if isSandboxManagedPath(deps, candidate) {
			continue
		}
		if info, err := deps.stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
	}
	return "", false
}

func resolveProviderBinary(
	runner exec.Runner,
	provider canvasacp.Provider,
	configuredBin string,
	deps providerVersionDeps,
) (effectiveBin string, resolvedPath string, installed bool) {
	bin := strings.TrimSpace(configuredBin)
	if bin == "" {
		bin = binaryFor(provider)
	}
	explicitCustom := strings.TrimSpace(configuredBin) != "" && configuredBin != binaryFor(provider)
	if p, err := runner.LookPath(bin); err == nil && strings.TrimSpace(p) != "" {
		if !explicitCustom && deps.GOOS == "linux" && deps.canProbeCandidates(runner) && isSandboxManagedPath(deps, p) {
			if homeBin, ok := findHomeInstalledCandidate(provider, deps); ok {
				return homeBin, homeBin, true
			}
		}
		return bin, p, true
	}
	// If the user configured an explicit path, don't override it with fallback install dirs.
	if explicitCustom {
		if info, err := deps.stat(configuredBin); err == nil && !info.IsDir() {
			return configuredBin, configuredBin, true
		}
		return bin, "", false
	}
	// When running against real OS filesystem, also probe common user install directories
	// so newly installed binaries work immediately without restarting the desktop app.
	if deps.canProbeCandidates(runner) {
		if candidate, ok := probeCandidateBinaries(provider, deps); ok {
			return candidate, candidate, true
		}
	}
	return bin, "", false
}

// probeCandidateBinaries returns the first installed candidate binary of provider
// outside the sandbox-managed paths, falling back to a sandbox-managed one when
// that is all the machine has.
func probeCandidateBinaries(provider canvasacp.Provider, deps providerVersionDeps) (string, bool) {
	sandboxFallback := ""
	for _, candidate := range candidateBinaryPaths(provider, deps) {
		info, err := deps.stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		if deps.GOOS != "linux" || !isSandboxManagedPath(deps, candidate) {
			return candidate, true
		}
		if sandboxFallback == "" {
			sandboxFallback = candidate
		}
	}
	return sandboxFallback, sandboxFallback != ""
}

// windowsPS1Command resolves a PowerShell script to its .cmd sibling when
// present, else wraps it for powershell -File execution.
func windowsPS1Command(runner exec.Runner, bin string, args []string) (string, []string) {
	if _, isOS := runner.(exec.OSRunner); isOS {
		cmdSibling := strings.TrimSuffix(bin, filepath.Ext(bin)) + ".cmd"
		if info, err := os.Stat(cmdSibling); err == nil && !info.IsDir() {
			return cmdSibling, args
		}
	}
	return "powershell", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", bin}, args...)
}

func runProviderCommand(ctx context.Context, runner exec.Runner, goos, bin string, args ...string) (string, error) {
	if goos == "windows" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(bin)), ".ps1") {
		if _, isOS := runner.(exec.OSRunner); isOS {
			cmdSibling := strings.TrimSuffix(bin, filepath.Ext(bin)) + ".cmd"
			if info, err := os.Stat(cmdSibling); err == nil && !info.IsDir() {
				return runner.Run(ctx, cmdSibling, args...)
			}
		}
		psArgs := append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", bin}, args...)
		return runner.Run(ctx, "powershell", psArgs...)
	}
	return runner.Run(ctx, bin, args...)
}

type cappedSyncBuffer struct {
	buf bytes.Buffer
	mu  sync.Mutex
	max int
}

func (b *cappedSyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := b.max - b.buf.Len()
	if rem > 0 {
		take := min(len(p), rem)
		_, _ = b.buf.Write(p[:take])
	}
	return len(p), nil
}

func (b *cappedSyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func runCommandCombined(ctx context.Context, runner exec.Runner, goos, bin string, args ...string) (string, error) {
	if goos == "windows" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(bin)), ".ps1") {
		bin, args = windowsPS1Command(runner, bin, args)
	}
	if _, isOS := runner.(exec.OSRunner); !isOS {
		return runner.Run(ctx, bin, args...)
	}
	//nolint:gosec // G204: no shell involved; binary comes from provider config and args are built internally.
	cmd := osexec.CommandContext(ctx, bin, args...)
	//nolint:contextcheck // ConfigureProcessTree has no ctx overload; it bounds its own process-tree kill.
	exec.ConfigureProcessTree(cmd)
	null, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	combined := cappedSyncBuffer{max: 256 << 10}
	cmd.Stdin = null
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	runErr := cmd.Run()
	if cerr := null.Close(); cerr != nil && runErr == nil {
		return "", cerr
	}
	return combined.String(), runErr
}

func httpGetBody(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "fabrik-gui")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if cerr := resp.Body.Close(); cerr != nil {
			return "", cerr
		}
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if cerr := resp.Body.Close(); cerr != nil && err == nil {
		return "", cerr
	}
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchJSONVersionField(ctx context.Context, client *http.Client, url string) (string, error) {
	body, err := httpGetBody(ctx, client, url)
	if err != nil {
		return "", err
	}
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return "", fmt.Errorf("parse json from %s: %w", url, err)
	}
	ver := strings.TrimPrefix(strings.TrimSpace(payload.Version), "v")
	if ver == "" {
		return "", fmt.Errorf("empty version in %s", url)
	}
	return ver, nil
}

func antigravityPlatformKey(goos, goarch string) (string, error) {
	osPart := goos
	switch osPart {
	case "windows", "darwin", "linux":
	default:
		return "", fmt.Errorf("unsupported OS %q", goos)
	}
	archPart := goarch
	switch archPart {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("unsupported arch %q", goarch)
	}
	return osPart + "_" + archPart, nil
}

func fetchLatestProviderVersion(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, providerVersionHTTPTimeout)
	defer cancel()

	switch provider {
	case canvasacp.ProviderOpenCode:
		v, err := fetchJSONVersionField(cctx, deps.HTTPClient, deps.OpenCodeLatestURL)
		if err == nil {
			return v, nil
		}
		v2, err2 := fetchJSONVersionField(cctx, deps.HTTPClient, deps.OpenCodeNPMURL)
		if err2 == nil {
			return v2, nil
		}
		return "", err
	case canvasacp.ProviderClaude:
		body, err := httpGetBody(cctx, deps.HTTPClient, deps.ClaudeLatestURL)
		if err == nil {
			ver := normalizeProviderVersion(provider, body)
			if ver != "" {
				return ver, nil
			}
		}
		v2, err2 := fetchJSONVersionField(cctx, deps.HTTPClient, deps.ClaudeNPMURL)
		if err2 == nil {
			return v2, nil
		}
		if err != nil {
			return "", err
		}
		return "", err2
	case canvasacp.ProviderCursor:
		body, err := httpGetBody(cctx, deps.HTTPClient, deps.CursorInstallURL)
		if err != nil {
			return "", err
		}
		if m := cursorPSVerRe.FindStringSubmatch(body); len(m) == 2 {
			return strings.TrimSpace(m[1]), nil
		}
		if m := cursorURLVerRe.FindStringSubmatch(body); len(m) == 2 {
			return strings.TrimSpace(m[1]), nil
		}
		return "", errors.New("could not parse Cursor Agent version from installer script")
	case canvasacp.ProviderAntigravity:
		key, err := antigravityPlatformKey(deps.GOOS, deps.GOARCH)
		if err != nil {
			return "", err
		}
		url := strings.TrimSuffix(deps.AntigravityBaseURL, "/") + "/manifests/" + key + ".json"
		return fetchJSONVersionField(cctx, deps.HTTPClient, url)
	case canvasacp.ProviderACP:
		return "", fmt.Errorf("unknown provider %q", provider)
	}
	return "", fmt.Errorf("unknown provider %q", provider)
}

func providerInstallPlan(
	provider canvasacp.Provider,
	installed bool,
	installedVer, resolvedPath string,
	deps providerVersionDeps,
) (installSource, methodLabel, manualCmd string, canInstall, canUpdate bool) {
	if installed {
		return installedProviderPlan(provider, installedVer, resolvedPath, deps)
	}
	return freshProviderPlan(provider, deps)
}

// openCodeUpdatePlan describes the opencode upgrade command for an install origin.
func openCodeUpdatePlan(installedVer string, origin installOrigin) (methodLabel, manualCmd string) {
	methodLabel = "opencode upgrade"
	manualCmd = "opencode upgrade"
	if strings.HasPrefix(installedVer, "1.") {
		methodLabel = "opencode upgrade --major"
		manualCmd = "opencode upgrade --major"
	}
	switch origin {
	case originBun:
		manualCmd += " --method bun"
		methodLabel = "Bun (opencode upgrade --method bun)"
	case originNPM:
		manualCmd += " --method npm"
		methodLabel = "npm (opencode upgrade --method npm)"
	case originPNPM:
		manualCmd += " --method pnpm"
		methodLabel = "pnpm (opencode upgrade --method pnpm)"
	case originYarn:
		manualCmd += " --method yarn"
		methodLabel = "yarn (opencode upgrade --method yarn)"
	case originBrew:
		manualCmd = "brew upgrade opencode"
		methodLabel = "Homebrew (opencode)"
	case originWinGet:
		manualCmd += " --method winget"
		methodLabel = "WinGet (opencode)"
	case originNative, originScoop:
		break
	default:
		break
	}
	return methodLabel, manualCmd
}

// claudeUpdatePlan describes the claude upgrade command for an install origin.
func claudeUpdatePlan(origin installOrigin) (methodLabel, manualCmd string) {
	switch origin {
	case originWinGet:
		methodLabel = "WinGet (Anthropic.ClaudeCode)"
		manualCmd = "winget upgrade --id Anthropic.ClaudeCode -e " +
			"--accept-source-agreements --accept-package-agreements"
	case originScoop:
		methodLabel = "Scoop (claude-code)"
		manualCmd = "scoop update claude-code"
	case originBrew:
		methodLabel = "Homebrew (claude-code)"
		manualCmd = "brew upgrade --cask claude-code"
	case originBun:
		methodLabel = "Bun (@anthropic-ai/claude-code)"
		manualCmd = "bun add -g @anthropic-ai/claude-code@latest"
	case originNPM:
		methodLabel = "npm (@anthropic-ai/claude-code)"
		manualCmd = "npm install -g @anthropic-ai/claude-code@latest"
	case originPNPM:
		methodLabel = "pnpm (@anthropic-ai/claude-code)"
		manualCmd = "pnpm add -g @anthropic-ai/claude-code@latest"
	case originYarn:
		methodLabel = "claude update"
		manualCmd = "claude update"
	case originNative:
		methodLabel = "claude update"
		manualCmd = "claude update"
	default:
		methodLabel = "claude update"
		manualCmd = "claude update"
	}
	return methodLabel, manualCmd
}

// installedProviderPlan describes the update path for an installed provider CLI.
func installedProviderPlan(
	provider canvasacp.Provider,
	installedVer, resolvedPath string,
	deps providerVersionDeps,
) (installSource, methodLabel, manualCmd string, canInstall, canUpdate bool) {
	canUpdate = true
	origin := detectInstallOrigin(resolvedPath, deps.Runner)
	installSource = installOriginLabel(origin)
	switch provider {
	case canvasacp.ProviderOpenCode:
		methodLabel, manualCmd = openCodeUpdatePlan(installedVer, origin)
	case canvasacp.ProviderClaude:
		methodLabel, manualCmd = claudeUpdatePlan(origin)
	case canvasacp.ProviderCursor:
		methodLabel = "cursor-agent update"
		manualCmd = "cursor-agent update"
	case canvasacp.ProviderAntigravity:
		methodLabel = "agy update"
		manualCmd = "agy update"
	case canvasacp.ProviderACP:
		// A generic ACP binary is the operator's own; nothing to update here.
		methodLabel, manualCmd = "", ""
	}
	return installSource, methodLabel, manualCmd, false, canUpdate
}

// freshProviderPlan describes fresh installs (Windows managers first, then POSIX scripts).
func freshProviderPlan(
	provider canvasacp.Provider,
	deps providerVersionDeps,
) (installSource, methodLabel, manualCmd string, canInstall, canUpdate bool) {
	if deps.GOOS == "windows" {
		switch provider {
		case canvasacp.ProviderOpenCode:
			if _, err := deps.Runner.LookPath("bun"); err == nil {
				return "Bun", "bun add -g @opencode/cli", "bun add -g @opencode/cli", true, false
			}
			if _, err := deps.Runner.LookPath("npm"); err == nil {
				return "npm", "npm install -g @opencode/cli", "npm install -g @opencode/cli", true, false
			}
			return "Bun / npm", "bun or npm required", "bun add -g @opencode/cli", false, false
		case canvasacp.ProviderClaude:
			return "Official installer", "Official PowerShell installer",
				"irm https://claude.ai/install.ps1 | iex", true, false
		case canvasacp.ProviderCursor:
			return "Official installer", "Official PowerShell installer",
				"irm 'https://cursor.com/install?win32=true' | iex", true, false
		case canvasacp.ProviderAntigravity:
			return "Official installer", "Official PowerShell installer",
				"irm https://antigravity.google/cli/install.ps1 | iex", true, false
		case canvasacp.ProviderACP:
			return "", "", "", false, false
		}
	}

	switch provider {
	case canvasacp.ProviderOpenCode:
		return "Official installer", "Official install script",
			"curl -fsSL https://opencode.ai/v2/install | bash", true, false
	case canvasacp.ProviderClaude:
		return "Official installer", "Official install script", "curl -fsSL https://claude.ai/install.sh | bash", true, false
	case canvasacp.ProviderCursor:
		return "Official installer", "Official install script", "curl -fsSL https://cursor.com/install | bash", true, false
	case canvasacp.ProviderAntigravity:
		return "Official installer", "Official install script",
			"curl -fsSL https://antigravity.google/cli/install.sh | bash", true, false
	case canvasacp.ProviderACP:
		return "", "", "", false, false
	}
	return "", "", "", false, false
}

// probeInstalledProviderVersion fills InstalledRaw/InstalledVersion via
// `<bin> --version`, recording probe failures on info.
func probeInstalledProviderVersion(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
	effectiveBin string,
	info *ProviderVersionInfo,
) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, err := runProviderCommand(cctx, deps.Runner, deps.GOOS, effectiveBin, "--version")
	if err != nil {
		info.Error = fmt.Sprintf("version probe failed: %v", err)
		return
	}
	if first := strings.TrimSpace(raw); first != "" {
		if idx := strings.IndexByte(first, '\n'); idx >= 0 {
			first = strings.TrimSpace(first[:idx])
		}
		info.InstalledRaw = first
	}
	info.InstalledVersion = normalizeProviderVersion(provider, raw)
}

func checkOneProviderVersion(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
	cfg canvasstore.CanvasConfig,
) ProviderVersionInfo {
	key := string(provider)
	if provider == canvasacp.ProviderACP {
		_, configuredBin, serr := canvasstore.ACPProviderSettings(cfg, key)
		if serr != nil {
			configuredBin = ""
		}
		effectiveBin, resolvedPath, installed := resolveProviderBinary(deps.Runner, provider, configuredBin, deps)
		info := ProviderVersionInfo{
			Provider:     key,
			Binary:       effectiveBin,
			ResolvedPath: resolvedPath,
			Installed:    installed,
			Status:       "not_installed",
			CheckedAt:    time.Now().UTC().Format(time.RFC3339),
		}
		if installed {
			probeInstalledProviderVersion(ctx, deps, provider, effectiveBin, &info)
			if strings.TrimSpace(info.Error) != "" && strings.TrimSpace(info.InstalledVersion) == "" {
				// Version probe is best-effort for user-configured binaries.
				info.Error = ""
			}
			info.Status = "up_to_date"
		}
		return info
	}
	_, configuredBin, serr := canvasstore.ACPProviderSettings(cfg, key)
	if serr != nil {
		configuredBin = ""
	}
	effectiveBin, resolvedPath, installed := resolveProviderBinary(deps.Runner, provider, configuredBin, deps)

	info := ProviderVersionInfo{
		Provider:     key,
		Binary:       effectiveBin,
		ResolvedPath: resolvedPath,
		Installed:    installed,
		Status:       "not_installed",
		CheckedAt:    time.Now().UTC().Format(time.RFC3339),
	}

	if installed {
		probeInstalledProviderVersion(ctx, deps, provider, effectiveBin, &info)
	}

	latest, latErr := fetchLatestProviderVersion(ctx, deps, provider)
	if latErr != nil {
		if info.Error == "" {
			info.Error = fmt.Sprintf("latest check failed: %v", latErr)
		}
	} else {
		info.LatestVersion = latest
	}

	source, method, manualCmd, canInstall, canUpdate := providerInstallPlan(
		provider, info.Installed, info.InstalledVersion, info.ResolvedPath, deps,
	)
	info.InstallSource = source
	info.InstallMethod = method
	info.ManualCommand = manualCmd
	info.CanInstall = canInstall
	info.CanUpdate = canUpdate

	if !info.Installed {
		info.Status = "not_installed"
		return info
	}
	updateAvail, comparable := compareProviderVersions(provider, info.InstalledVersion, info.LatestVersion)
	info.UpdateAvailable = updateAvail
	if !comparable {
		info.Status = "unknown"
	} else if updateAvail {
		info.Status = "update_available"
	} else {
		info.Status = "up_to_date"
	}
	return info
}

func fakeProviderVersions() []ProviderVersionInfo {
	now := time.Now().UTC().Format(time.RFC3339)
	return []ProviderVersionInfo{
		{
			Provider:         "opencode",
			Binary:           "opencode",
			ResolvedPath:     "opencode",
			Installed:        true,
			InstalledVersion: "2.4.1",
			InstalledRaw:     "opencode v2.4.1",
			LatestVersion:    "2.4.2",
			UpdateAvailable:  true,
			Status:           "update_available",
			InstallSource:    "Bun",
			InstallMethod:    "opencode upgrade",
			ManualCommand:    "opencode upgrade",
			CanUpdate:        true,
			CheckedAt:        now,
		},
		{
			Provider:         "cursor",
			Binary:           "cursor-agent",
			ResolvedPath:     "cursor-agent",
			Installed:        true,
			InstalledVersion: "2026.11.22-e9042b2",
			InstalledRaw:     "2026.11.22-e9042b2",
			LatestVersion:    "2026.11.22-e9042b2",
			UpdateAvailable:  false,
			Status:           "up_to_date",
			InstallSource:    "Official CLI",
			InstallMethod:    "cursor-agent update",
			ManualCommand:    "cursor-agent update",
			CanUpdate:        true,
			CheckedAt:        now,
		},
		{
			Provider:        "antigravity",
			Binary:          "agy",
			Installed:       false,
			LatestVersion:   "1.5.18",
			UpdateAvailable: false,
			Status:          "not_installed",
			InstallSource:   "Official installer",
			InstallMethod:   "Official install script",
			ManualCommand:   "curl -fsSL https://antigravity.google/cli/install.sh | bash",
			CanInstall:      true,
			CheckedAt:       now,
		},
		{
			Provider:         "claude",
			Binary:           "claude",
			ResolvedPath:     "claude",
			Installed:        true,
			InstalledVersion: "2.1.63",
			InstalledRaw:     "2.1.63 (Claude Code)",
			LatestVersion:    "2.1.332",
			UpdateAvailable:  true,
			Status:           "update_available",
			InstallSource:    "WinGet",
			InstallMethod:    "WinGet (Anthropic.ClaudeCode)",
			ManualCommand: "winget upgrade --id Anthropic.ClaudeCode -e " +
				"--accept-source-agreements --accept-package-agreements",
			CanUpdate: true,
			CheckedAt: now,
		},
		{
			Provider:  "acp",
			Binary:    "",
			Installed: false,
			Status:    "not_installed",
			CheckedAt: now,
		},
	}
}

// CheckProviderVersions checks installed vs latest upstream versions for all ACP providers.
func CheckProviderVersions(force bool) ([]ProviderVersionInfo, error) {
	return checkProviderVersionsWithDeps(background(), force, defaultProviderVersionDeps())
}

func checkProviderVersionsWithDeps(
	ctx context.Context,
	force bool,
	deps providerVersionDeps,
) ([]ProviderVersionInfo, error) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return fakeProviderVersions(), nil
	}
	deps = deps.withDefaults()
	if !force {
		if cached, ok := defaultProviderVersionCache.snapshot(); ok {
			return cached, nil
		}
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	providers := []canvasacp.Provider{
		canvasacp.ProviderOpenCode,
		canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity,
		canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	}
	out := make([]ProviderVersionInfo, len(providers))
	var wg sync.WaitGroup
	wg.Add(len(providers))
	for i, p := range providers {
		go func(idx int, prov canvasacp.Provider) {
			defer wg.Done()
			out[idx] = checkOneProviderVersion(ctx, deps, prov, cfg)
		}(i, p)
	}
	wg.Wait()
	defaultProviderVersionCache.set(out)
	return out, nil
}

func sanitizeProviderOutput(raw string) string {
	clean := oscEscapeRe.ReplaceAllString(raw, "")
	clean = vtAnsiEscapeRe.ReplaceAllString(clean, "")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	lines := strings.Split(clean, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.ContainsRune(line, '\r') {
			parts := strings.Split(line, "\r")
			last := ""
			for i := len(parts) - 1; i >= 0; i-- {
				if t := strings.TrimSpace(parts[i]); t != "" {
					last = parts[i]
					break
				}
			}
			line = last
		}
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "" && len(out) > 0 && out[len(out)-1] == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func capProviderOutput(raw string) string {
	trimmed := sanitizeProviderOutput(raw)
	if len(trimmed) <= maxProviderOutputBytes {
		return trimmed
	}
	return "...\n" + trimmed[len(trimmed)-maxProviderOutputBytes:]
}

func combineOutputs(parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			nonEmpty = append(nonEmpty, t)
		}
	}
	return strings.Join(nonEmpty, "\n\n")
}

func installMissingProvider(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
) (string, error) {
	if deps.GOOS == "windows" {
		switch provider {
		case canvasacp.ProviderOpenCode:
			if _, berr := deps.Runner.LookPath("bun"); berr == nil {
				return runCommandCombined(ctx, deps.Runner, deps.GOOS, "bun", "add", "-g", "@opencode/cli")
			}
			if _, nerr := deps.Runner.LookPath("npm"); nerr == nil {
				return runCommandCombined(ctx, deps.Runner, deps.GOOS, "npm", "install", "-g", "@opencode/cli")
			}
			return "", errors.New("neither bun nor npm found on PATH; install Bun or Node.js, or run `bun add -g @opencode/cli`")
		case canvasacp.ProviderClaude:
			return runCommandCombined(ctx, deps.Runner, deps.GOOS,
				"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass",
				"-Command", "irm https://claude.ai/install.ps1 | iex")
		case canvasacp.ProviderCursor:
			return runCommandCombined(ctx, deps.Runner, deps.GOOS,
				"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass",
				"-Command", "irm 'https://cursor.com/install?win32=true' | iex")
		case canvasacp.ProviderAntigravity:
			return runCommandCombined(ctx, deps.Runner, deps.GOOS,
				"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass",
				"-Command", "irm https://antigravity.google/cli/install.ps1 | iex")
		case canvasacp.ProviderACP:
			return "", errors.New("a generic ACP binary is installed by the operator, not by fabrik")
		}
	}
	var scriptURL string
	switch provider {
	case canvasacp.ProviderOpenCode:
		scriptURL = "https://opencode.ai/v2/install"
	case canvasacp.ProviderClaude:
		scriptURL = "https://claude.ai/install.sh"
	case canvasacp.ProviderCursor:
		scriptURL = "https://cursor.com/install"
	case canvasacp.ProviderAntigravity:
		scriptURL = "https://antigravity.google/cli/install.sh"
	case canvasacp.ProviderACP:
		return "", errors.New("a generic ACP binary is installed by the operator, not by fabrik")
	}
	return runCommandCombined(ctx, deps.Runner, deps.GOOS, "bash", "-c", fmt.Sprintf("curl -fsSL %s | bash", scriptURL))
}

func updateViaPackageManager(
	ctx context.Context,
	deps providerVersionDeps,
	origin installOrigin,
	pkg string,
	wingetID string,
	scoopPkg string,
	brewFormula string,
	brewCask bool,
) (string, error) {
	switch origin {
	case originWinGet:
		if _, err := deps.Runner.LookPath("winget"); err != nil {
			return "", fmt.Errorf("winget not found on PATH: %w", err)
		}
		return runCommandCombined(ctx, deps.Runner, deps.GOOS,
			"winget", "upgrade", "--id", wingetID, "-e", "--silent",
			"--accept-source-agreements", "--accept-package-agreements", "--disable-interactivity")
	case originScoop:
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "scoop", "update", scoopPkg)
	case originBrew:
		if brewCask {
			out, err := runCommandCombined(ctx, deps.Runner, deps.GOOS, "brew", "upgrade", "--cask", brewFormula)
			if err == nil {
				return out, nil
			}
			out2, err2 := runCommandCombined(ctx, deps.Runner, deps.GOOS, "brew", "upgrade", brewFormula)
			return combineOutputs(out, out2), err2
		}
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "brew", "upgrade", brewFormula)
	case originBun:
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "bun", "add", "-g", pkg+"@latest")
	case originNPM:
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "npm", "install", "-g", pkg+"@latest")
	case originPNPM:
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "pnpm", "add", "-g", pkg+"@latest")
	case originYarn:
		return runCommandCombined(ctx, deps.Runner, deps.GOOS, "yarn", "global", "add", pkg+"@latest")
	case originNative:
		return "", fmt.Errorf("no package manager handler for origin %q", origin)
	default:
		return "", fmt.Errorf("no package manager handler for origin %q", origin)
	}
}

func probeNeedsFurtherUpdate(
	ctx context.Context,
	deps providerVersionDeps,
	prov canvasacp.Provider,
	cfg canvasstore.CanvasConfig,
	before ProviderVersionInfo,
) bool {
	if !before.UpdateAvailable {
		return false
	}
	mid := checkOneProviderVersion(ctx, deps, prov, cfg)
	return mid.UpdateAvailable && mid.InstalledVersion == before.InstalledVersion
}

func detectOriginFromOutput(out string) (installOrigin, bool) {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "managed by winget") || strings.Contains(lower, "winget upgrade"):
		return originWinGet, true
	case strings.Contains(lower, "managed by scoop") || strings.Contains(lower, "scoop update"):
		return originScoop, true
	case strings.Contains(lower, "managed by homebrew") || strings.Contains(lower, "brew upgrade"):
		return originBrew, true
	case strings.Contains(lower, "npm install") || strings.Contains(lower, "managed by npm"):
		return originNPM, true
	default:
		return originNative, false
	}
}

func updateOpenCodeCLI(
	ctx context.Context,
	deps providerVersionDeps,
	cfg canvasstore.CanvasConfig,
	before ProviderVersionInfo,
	effectiveBin, resolvedPath string,
) (string, error) {
	origin := detectInstallOrigin(resolvedPath, deps.Runner)
	args := []string{"upgrade"}
	if strings.HasPrefix(before.InstalledVersion, "1.") {
		args = append(args, "--major")
	}
	switch origin {
	case originBun, originNPM, originPNPM, originYarn, originBrew, originWinGet:
		args = append(args, "--method", string(origin))
	case originNative, originScoop:
		break
	default:
		break
	}
	out, rerr := runCommandCombined(ctx, deps.Runner, deps.GOOS, effectiveBin, args...)
	if origin != originNative && (rerr != nil || probeNeedsFurtherUpdate(
		ctx, deps, canvasacp.ProviderOpenCode, cfg, before,
	)) {
		pkg := "@opencode/cli"
		if strings.HasPrefix(before.LatestVersion, "1.") {
			pkg = "opencode-ai"
		}
		out2, rerr2 := updateViaPackageManager(ctx, deps, origin, pkg, "SST.opencode", "opencode", "opencode", false)
		return combineOutputs(out, out2), rerr2
	}
	// `opencode upgrade` cannot self-update installs it does not recognize ("Could not detect the
	// installation method") and silently no-ops on some image layouts; on POSIX fall back to the
	// official installer script, which places a binary the runtime can resolve.
	if origin == originNative && deps.GOOS != "windows" &&
		(rerr != nil || probeNeedsFurtherUpdate(ctx, deps, canvasacp.ProviderOpenCode, cfg, before)) {
		out2, rerr2 := installMissingProvider(ctx, deps, canvasacp.ProviderOpenCode)
		return combineOutputs(out, out2), rerr2
	}
	return out, rerr
}

func updateClaudeCLI(
	ctx context.Context,
	deps providerVersionDeps,
	cfg canvasstore.CanvasConfig,
	before ProviderVersionInfo,
	effectiveBin, resolvedPath string,
) (string, error) {
	origin := detectInstallOrigin(resolvedPath, deps.Runner)
	if origin != originNative {
		return updateViaPackageManager(ctx, deps, origin,
			"@anthropic-ai/claude-code", "Anthropic.ClaudeCode", "claude-code", "claude-code", true)
	}
	out, rerr := runCommandCombined(ctx, deps.Runner, deps.GOOS, effectiveBin, "update")
	if hinted, ok := detectOriginFromOutput(out); ok {
		out2, rerr2 := updateViaPackageManager(ctx, deps, hinted,
			"@anthropic-ai/claude-code", "Anthropic.ClaudeCode", "claude-code", "claude-code", true)
		return combineOutputs(out, out2), rerr2
	}
	// A launcher the native installer does not own (e.g. leftover npm shim in ~/.local/bin) makes
	// `claude update` refuse to self-update. Remove it so the installer can write a versions/ symlink.
	if deps.GOOS != "windows" &&
		strings.Contains(strings.ToLower(out), "not created by the native installer") &&
		probeNeedsFurtherUpdate(ctx, deps, canvasacp.ProviderClaude, cfg, before) &&
		isPathWithinDir(deps.HomeDir, resolvedPath) {
		linkTarget := ""
		if info, lerr := deps.lstat(resolvedPath); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
			if target, terr := deps.readlink(resolvedPath); terr == nil {
				linkTarget = target
			}
		}
		if rmerr := deps.remove(resolvedPath); rmerr != nil {
			return out, fmt.Errorf("remove non-native %s launcher %s: %w", canvasacp.ProviderClaude, resolvedPath, rmerr)
		}
		out2, rerr2 := installMissingProvider(ctx, deps, canvasacp.ProviderClaude)
		if linkTarget != "" && (rerr2 != nil || !hasHomeInstalledBinary(deps, canvasacp.ProviderClaude, "")) {
			if serr := restoreSandboxSymlink(deps, linkTarget, resolvedPath); serr != nil {
				rerr2 = errors.Join(rerr2, fmt.Errorf("restore symlink %s -> %s: %w", resolvedPath, linkTarget, serr))
			}
		}
		return combineOutputs(out, out2), rerr2
	}
	return out, rerr
}

func updateCursorCLI(
	ctx context.Context,
	deps providerVersionDeps,
	cfg canvasstore.CanvasConfig,
	before ProviderVersionInfo,
	effectiveBin string,
) (string, error) {
	out, rerr := runCommandCombined(ctx, deps.Runner, deps.GOOS, effectiveBin, "update")
	if rerr != nil || probeNeedsFurtherUpdate(ctx, deps, canvasacp.ProviderCursor, cfg, before) {
		out2, rerr2 := installMissingProvider(ctx, deps, canvasacp.ProviderCursor)
		if rerr2 == nil {
			return combineOutputs(out, out2), nil
		}
		return combineOutputs(out, out2), rerr2
	}
	return out, rerr
}

func hasHomeInstalledBinary(deps providerVersionDeps, provider canvasacp.Provider, configuredBin string) bool {
	if _, ok := findHomeInstalledCandidate(provider, deps); ok {
		return true
	}
	bin := strings.TrimSpace(configuredBin)
	if bin == "" {
		bin = binaryFor(provider)
	}
	if p, err := deps.Runner.LookPath(bin); err == nil && strings.TrimSpace(p) != "" {
		if isPathWithinDir(deps.HomeDir, p) && !isSandboxManagedPath(deps, p) {
			if info, serr := deps.stat(p); serr == nil && !info.IsDir() {
				return true
			}
		}
	}
	return false
}

func restoreSandboxSymlink(deps providerVersionDeps, target, linkPath string) error {
	if _, err := deps.lstat(linkPath); err == nil {
		return nil
	}
	return deps.symlink(target, linkPath)
}

// replaceSandboxProviderSymlink replaces a container-seeded symlink in $HOME pointing into
// /opt/fabrik/providers/ with a real persistent install in $HOME, restoring the symlink on failure.
func replaceSandboxProviderSymlink(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
	configuredBin, resolvedPath, target string,
) (string, error) {
	if err := deps.remove(resolvedPath); err != nil {
		return "", fmt.Errorf("remove sandbox provider symlink %s: %w", resolvedPath, err)
	}
	out, installErr := installMissingProvider(ctx, deps, provider)
	if installErr != nil {
		if rerr := restoreSandboxSymlink(deps, target, resolvedPath); rerr != nil {
			return out, fmt.Errorf("%w (failed to restore symlink %s -> %s: %w)", installErr, resolvedPath, target, rerr)
		}
		return out, installErr
	}
	if !hasHomeInstalledBinary(deps, provider, configuredBin) {
		if rerr := restoreSandboxSymlink(deps, target, resolvedPath); rerr != nil {
			return out, fmt.Errorf(
				"installer completed, but no %s binary was detected in %s (failed to restore symlink %s -> %s: %w)",
				provider, deps.HomeDir, resolvedPath, target, rerr,
			)
		}
		return out, fmt.Errorf(
			"installer completed, but no %s binary was detected in %s; restored sandbox symlink",
			provider, deps.HomeDir,
		)
	}
	return out, nil
}

func runProviderInstallOrUpdate(
	ctx context.Context,
	deps providerVersionDeps,
	provider canvasacp.Provider,
	cfg canvasstore.CanvasConfig,
	before ProviderVersionInfo,
) (action string, output string, err error) {
	if !before.Installed {
		out, rerr := installMissingProvider(ctx, deps, provider)
		return "install", out, rerr
	}

	action = "update"
	_, configuredBin, serr := canvasstore.ACPProviderSettings(cfg, string(provider))
	if serr != nil {
		configuredBin = ""
	}
	effectiveBin, resolvedPath, _ := resolveProviderBinary(deps.Runner, provider, configuredBin, deps)

	if deps.GOOS == "linux" && isPathWithinDir(deps.HomeDir, resolvedPath) {
		if target, ok := sandboxProviderSymlinkTarget(deps, resolvedPath); ok {
			out, rerr := replaceSandboxProviderSymlink(ctx, deps, provider, configuredBin, resolvedPath, target)
			return action, out, rerr
		}
	}

	switch provider {
	case canvasacp.ProviderOpenCode:
		out, rerr := updateOpenCodeCLI(ctx, deps, cfg, before, effectiveBin, resolvedPath)
		return action, out, rerr
	case canvasacp.ProviderClaude:
		out, rerr := updateClaudeCLI(ctx, deps, cfg, before, effectiveBin, resolvedPath)
		return action, out, rerr
	case canvasacp.ProviderCursor:
		out, rerr := updateCursorCLI(ctx, deps, cfg, before, effectiveBin)
		return action, out, rerr
	case canvasacp.ProviderAntigravity:
		out, rerr := runCommandCombined(ctx, deps.Runner, deps.GOOS, effectiveBin, "update")
		return action, out, rerr
	case canvasacp.ProviderACP:
		return action, "", fmt.Errorf("unknown provider %q", provider)
	}
	return action, "", fmt.Errorf("unknown provider %q", provider)
}

// InstallOrUpdateProvider installs a missing provider CLI or updates an installed one, then re-probes status.
func InstallOrUpdateProvider(provider string) (ProviderActionResult, error) {
	return installOrUpdateProviderWithDeps(background(), provider, defaultProviderVersionDeps())
}

// fakeInstallOrUpdate emulates install/update when FABRIK_CANVAS_FAKE=1.
// The second return reports whether the provider matched a fake entry.
func fakeInstallOrUpdate(prov canvasacp.Provider) (ProviderActionResult, bool) {
	if os.Getenv("FABRIK_CANVAS_FAKE") != "1" {
		return ProviderActionResult{}, false
	}
	for _, item := range fakeProviderVersions() {
		if item.Provider != string(prov) {
			continue
		}
		action := "update"
		if !item.Installed {
			action = "install"
		}
		prev := item.InstalledVersion
		item.Installed = true
		if item.LatestVersion != "" {
			item.InstalledVersion = item.LatestVersion
		}
		item.UpdateAvailable = false
		item.Status = "up_to_date"
		item.CanInstall = false
		item.CanUpdate = true
		return ProviderActionResult{
			Provider:        string(prov),
			Action:          action,
			Success:         true,
			PreviousVersion: prev,
			CurrentVersion:  item.InstalledVersion,
			Output:          fmt.Sprintf("mock %s %s -> %s", action, prov, item.InstalledVersion),
			Status:          item,
		}, true
	}
	return ProviderActionResult{}, false
}

func installOrUpdateProviderWithDeps(
	ctx context.Context,
	provider string,
	deps providerVersionDeps,
) (ProviderActionResult, error) {
	prov, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return ProviderActionResult{}, err
	}
	if res, ok := fakeInstallOrUpdate(prov); ok {
		return res, nil
	}

	deps = deps.withDefaults()
	unlock := lockProviderAction(prov)
	defer unlock()

	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}

	before := checkOneProviderVersion(ctx, deps, prov, cfg)
	actionCtx, cancel := context.WithTimeout(ctx, providerActionTimeout)
	defer cancel()

	action, out, runErr := runProviderInstallOrUpdate(actionCtx, deps, prov, cfg, before)

	clearModelCache()
	clearUsageCache()
	clearProviderVersionCache()
	RefreshACPFromConfigContext(ctx, cfg)

	after := checkOneProviderVersion(ctx, deps, prov, cfg)
	res := ProviderActionResult{
		Provider:        string(prov),
		Action:          action,
		Success:         runErr == nil,
		PreviousVersion: before.InstalledVersion,
		CurrentVersion:  after.InstalledVersion,
		Output:          capProviderOutput(out),
		Status:          after,
	}
	if runErr != nil {
		res.Error = runErr.Error()
		return res, nil
	}
	if action == "install" && !after.Installed {
		res.Success = false
		res.Error = fmt.Sprintf(
			"installer completed, but %s binary was not detected; run `%s` manually",
			prov, after.ManualCommand,
		)
		return res, nil
	}
	if action == "update" && after.UpdateAvailable && before.UpdateAvailable &&
		after.InstalledVersion == before.InstalledVersion {
		res.Success = false
		res.Error = fmt.Sprintf(
			"%s is still at v%s (latest: v%s); update did not apply — check output or run `%s`",
			prov, after.InstalledVersion, after.LatestVersion, after.ManualCommand,
		)
		return res, nil
	}
	return res, nil
}

// UpdateAllProviders checks latest versions and updates all installed providers with available updates.
func UpdateAllProviders() ([]ProviderActionResult, error) {
	return updateAllProvidersWithDeps(background(), defaultProviderVersionDeps())
}

func updateAllProvidersWithDeps(ctx context.Context, deps providerVersionDeps) ([]ProviderActionResult, error) {
	versions, err := checkProviderVersionsWithDeps(ctx, true, deps)
	if err != nil {
		return nil, err
	}
	var targets []string
	for _, v := range versions {
		if v.Installed && v.UpdateAvailable {
			targets = append(targets, v.Provider)
		}
	}
	if len(targets) == 0 {
		return []ProviderActionResult{}, nil
	}
	results := make([]ProviderActionResult, len(targets))
	var wg sync.WaitGroup
	wg.Add(len(targets))
	for i, prov := range targets {
		go func(idx int, p string) {
			defer wg.Done()
			res, rerr := installOrUpdateProviderWithDeps(ctx, p, deps)
			if rerr != nil && res.Provider == "" {
				res = ProviderActionResult{
					Provider: p,
					Action:   "update",
					Success:  false,
					Error:    rerr.Error(),
				}
			}
			results[idx] = res
		}(i, prov)
	}
	wg.Wait()
	return results, nil
}
