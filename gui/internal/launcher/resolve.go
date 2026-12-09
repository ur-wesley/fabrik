package launcher

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

//nolint:gochecknoglobals // process-wide extension table; immutable after init, safe for concurrent reads.
var windowsExecutableExts = map[string]bool{
	".exe": true,
	".cmd": true,
	".bat": true,
	".com": true,
	".ps1": true,
	".msi": true,
}

//nolint:gochecknoglobals // process-wide extension table; immutable after init, safe for concurrent reads.
var imageExts = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".ico":  "image/x-icon",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".svg":  "image/svg+xml",
}

// LookupOnPath finds an executable on the current PATH.
func LookupOnPath(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	path, err := exec.LookPath(name)
	return path, err == nil
}

// SplitCommandArgs splits a shell-like command template preserving quoted arguments.
func SplitCommandArgs(tpl string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inToken := false
	var quote rune
	for _, r := range tpl {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, errors.New("command has unclosed quote")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

// ExpandCustomArgs splits tpl and substitutes {path}, {line}, and {col} placeholders.
func ExpandCustomArgs(tpl, absPath string, line, col int) (string, []string, error) {
	if strings.TrimSpace(tpl) == "" {
		return "", nil, errors.New("custom editor command is empty")
	}
	tokens, err := SplitCommandArgs(tpl)
	if err != nil {
		return "", nil, err
	}
	if len(tokens) == 0 {
		return "", nil, errors.New("custom editor command is empty")
	}
	lineStr, colStr := "", ""
	if line > 0 {
		lineStr = fmt.Sprintf("%d", line)
	}
	if col > 0 {
		colStr = fmt.Sprintf("%d", col)
	}
	replacer := strings.NewReplacer("{path}", absPath, "{line}", lineStr, "{col}", colStr)
	for i := range tokens {
		tokens[i] = replacer.Replace(tokens[i])
	}
	bin := tokens[0]
	if resolved, ok := LookupOnPath(bin); ok {
		bin = resolved
	}
	return bin, tokens[1:], nil
}

// BuildExecutableCandidates builds ordered candidate paths for resolving an executable or CLI tool.
func BuildExecutableCandidates(command, workingDir string, extraPaths []string) []string {
	cleanCmd := strings.TrimSpace(command)
	cleanCmd = strings.Trim(cleanCmd, `"'`)
	cleanCmd = strings.TrimSpace(cleanCmd)
	if cleanCmd == "" {
		return nil
	}
	cleanCmd = repopath.ExpandHome(cleanCmd)

	seen := make(map[string]struct{})
	var candidates []string
	push := func(val string) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		key := strings.ToLower(val)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, val)
	}

	if fi, err := os.Stat(cleanCmd); err == nil && !fi.IsDir() {
		push(cleanCmd)
	}
	if strings.TrimSpace(workingDir) != "" && !filepath.IsAbs(cleanCmd) {
		joined := filepath.Join(repopath.ExpandHome(workingDir), cleanCmd)
		if fi, err := os.Stat(joined); err == nil && !fi.IsDir() {
			push(joined)
		}
	}

	push(cleanCmd)
	if found, ok := LookupOnPath(cleanCmd); ok {
		push(found)
	}

	if runtime.GOOS == "windows" {
		lower := strings.ToLower(cleanCmd)
		for _, ext := range []string{".exe", ".cmd", ".bat", ".com", ".ps1"} {
			if !strings.HasSuffix(lower, ext) {
				withExt := cleanCmd + ext
				push(withExt)
				if found, ok := LookupOnPath(withExt); ok {
					push(found)
				}
			}
		}
	}

	base := filepath.Base(cleanCmd)
	pushExtraPathCandidates(push, extraPaths, cleanCmd, base)

	return candidates
}

// pushExtraPathCandidates appends existing executables from extraPaths for cleanCmd and its basename.
func pushExtraPathCandidates(push func(string), extraPaths []string, cleanCmd, base string) {
	for _, dir := range extraPaths {
		dir = repopath.ExpandHome(strings.TrimSpace(dir))
		if dir == "" {
			continue
		}
		for _, name := range []string{cleanCmd, base} {
			cand := filepath.Join(dir, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				push(cand)
			}
		}
		if runtime.GOOS == "windows" {
			pushWindowsSuffixed(push, dir, base)
		}
	}
}

// pushWindowsSuffixed appends existing executables with Windows extensions appended to base in dir.
func pushWindowsSuffixed(push func(string), dir, base string) {
	lowerBase := strings.ToLower(base)
	for _, ext := range []string{".exe", ".cmd", ".bat", ".com", ".ps1"} {
		if strings.HasSuffix(lowerBase, ext) {
			continue
		}
		cand := filepath.Join(dir, base+ext)
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			push(cand)
		}
	}
}

// ResolveExecutable finds the first runnable path from BuildExecutableCandidates.
func ResolveExecutable(command, workingDir string, extraPaths []string) (string, []string, bool) {
	candidates := BuildExecutableCandidates(command, workingDir, extraPaths)
	for _, cand := range candidates {
		if filepath.IsAbs(cand) || strings.ContainsAny(cand, `/\`) {
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand, candidates, true
			}
			continue
		}
		if found, ok := LookupOnPath(cand); ok {
			return found, candidates, true
		}
	}
	return "", candidates, false
}

// SplitCommandAndArgs separates target into executable path/program and inline
// arguments unless target is an existing file on disk.
func SplitCommandAndArgs(target string, extraArgs []string) (string, []string, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return "", nil, errors.New("command or binary path is empty")
	}
	unquoted := repopath.ExpandHome(strings.Trim(trimmed, `"'`))
	if fi, err := os.Stat(unquoted); err == nil && !fi.IsDir() {
		return unquoted, extraArgs, nil
	}
	tokens, err := SplitCommandArgs(trimmed)
	if err != nil {
		return "", nil, err
	}
	if len(tokens) == 0 {
		return "", nil, errors.New("command or binary path is empty")
	}
	program := repopath.ExpandHome(tokens[0])
	if len(tokens) == 1 {
		return program, extraArgs, nil
	}
	merged := make([]string, 0, len(tokens)-1+len(extraArgs))
	merged = append(merged, tokens[1:]...)
	merged = append(merged, extraArgs...)
	return program, merged, nil
}

// DiscoverExecutable tests whether a binary or CLI command can be resolved.
func DiscoverExecutable(req DiscoverRequest) DiscoverResult {
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		return DiscoverResult{
			Found:   false,
			Message: "Command or binary path is empty.",
		}
	}
	program, inlineArgs, splitErr := SplitCommandAndArgs(cmd, nil)
	if splitErr != nil {
		return DiscoverResult{
			Found:   false,
			Message: splitErr.Error(),
		}
	}
	resolved, candidates, ok := ResolveExecutable(program, req.WorkingDir, req.ExtraPaths)
	if ok {
		msg := fmt.Sprintf("Found: %s", resolved)
		if len(inlineArgs) > 0 {
			msg = fmt.Sprintf("Found: %s (args: %s)", resolved, strings.Join(inlineArgs, " "))
		}
		return DiscoverResult{
			Found:           true,
			ResolvedPath:    resolved,
			CandidatesTried: candidates,
			Message:         msg,
		}
	}
	return DiscoverResult{
		Found:           false,
		CandidatesTried: candidates,
		Message:         fmt.Sprintf("%q not found on PATH or extra directories.", program),
	}
}

// ProbePath inspects an arbitrary filesystem path and classifies it for Quick Reach.
func ProbePath(rawPath string) (*ProbeResult, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return nil, errors.New("empty path")
	}
	abs := repopath.CleanAbs(trimmed)
	if abs == "" {
		abs = filepath.Clean(repopath.ExpandHome(trimmed))
	}
	name := filepath.Base(abs)
	ext := strings.ToLower(filepath.Ext(abs))

	out := &ProbeResult{
		Name:    name,
		AbsPath: abs,
		Ext:     ext,
		Kind:    KindFile,
	}

	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	out.Exists = true
	if runtime.GOOS == "windows" && strings.EqualFold(ext, ".lnk") {
		if stripped := strings.TrimSuffix(name, filepath.Ext(name)); stripped != "" {
			// Present "Visual Studio Code" instead of "Visual Studio Code.lnk";
			// AbsPath keeps the full .lnk path.
			out.Name = stripped
		}
	}
	if info.IsDir() {
		out.IsDir = true
		out.Kind = KindDir
		return out, nil
	}

	if mime, ok := imageExts[ext]; ok {
		out.Kind = KindImage
		out.MimeType = mime
		return out, nil
	}

	if isExecutableFile(abs, ext, info.Mode()) {
		out.IsExecutable = true
		out.Kind = KindBinary
		return out, nil
	}

	head := readHead(abs, 8192)
	if len(head) > 0 {
		sniff := http.DetectContentType(head)
		out.MimeType = sniff
		if strings.HasPrefix(sniff, "image/") {
			out.Kind = KindImage
			return out, nil
		}
	}
	if bytes.IndexByte(head, 0) >= 0 {
		out.Kind = KindFile
		if out.MimeType == "" {
			out.MimeType = "application/octet-stream"
		}
		return out, nil
	}
	if out.MimeType == "" {
		out.MimeType = "text/plain"
	}
	out.Kind = KindFile
	return out, nil
}

func isExecutableFile(abs, ext string, mode os.FileMode) bool {
	if runtime.GOOS == "windows" {
		return windowsExecutableExts[ext]
	}
	if mode&0o111 != 0 {
		return true
	}
	if runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(abs), ".app") {
		return true
	}
	return ext == ".sh"
}

func readHead(abs string, maxBytes int64) []byte {
	f, err := os.Open(abs) //nolint:gosec // abs from validated executable candidates (PATH or repo)
	if err != nil {
		return nil
	}
	defer closeQuiet(f)
	data, readErr := io.ReadAll(io.LimitReader(f, maxBytes))
	if readErr != nil {
		return nil
	}
	return data
}
