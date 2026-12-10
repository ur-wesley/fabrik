//go:build !headless

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

func writeNumberedFile(t *testing.T, root, name string, count int) {
	t.Helper()
	var sb strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewRepoFileWindowsAndTruncation(t *testing.T) {
	root := t.TempDir()
	preview, err := PreviewRepoFile(root, "missing.go", 0)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Exists {
		t.Fatal("expected missing file")
	}

	writeNumberedFile(t, root, "big.go", 100)
	focused, err := PreviewRepoFile(root, "big.go", 50)
	if err != nil {
		t.Fatal(err)
	}
	if focused.TotalLines != 100 || focused.Truncated || focused.EndLine-focused.StartLine+1 != 40 {
		t.Fatalf("unexpected 40-line focus preview: %+v", focused)
	}

	unfocused, err := PreviewRepoFile(root, "big.go", 0)
	if err != nil {
		t.Fatal(err)
	}
	if unfocused.EndLine-unfocused.StartLine+1 != 18 {
		t.Fatalf("want 18-line window without focus, got %d-%d", unfocused.StartLine, unfocused.EndLine)
	}

	writeNumberedFile(t, root, "huge.go", 5000)
	huge, err := PreviewRepoFile(root, "huge.go", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !huge.Truncated || huge.TotalLines != 5000 || huge.EndLine-huge.StartLine+1 != 18 {
		t.Fatalf("unexpected huge preview: %+v", huge)
	}

	hugeFocus, err := PreviewRepoFile(root, "huge.go", 4990)
	if err != nil {
		t.Fatal(err)
	}
	if hugeFocus.TotalLines != 5000 || hugeFocus.EndLine-hugeFocus.StartLine+1 <= 0 ||
		hugeFocus.EndLine-hugeFocus.StartLine+1 > 40 {
		t.Fatalf("unexpected huge focus preview: %+v", hugeFocus)
	}
}

func TestPreviewRepoFileResolvesBasenameAndExisting(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	nested := filepath.Join(repo, "pkg", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "only.ts"), []byte("const only = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewRepoFile(repo, "only.ts", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Exists || preview.Path != "pkg/nested/only.ts" || !strings.Contains(preview.Snippet, "const only") {
		t.Fatalf("unexpected preview: %+v", preview)
	}

	got := ExistingRepoFiles(repo, []string{"pkg/nested/only.ts", "missing.go", "only.ts:1"})
	if len(got) != 2 || got[0] != "pkg/nested/only.ts" || got[1] != "only.ts:1" {
		t.Fatalf("unexpected existing refs: %v", got)
	}
}

func TestOpenExternalURLValidation(t *testing.T) {
	for _, u := range []string{
		"https://github.com/coder/ghostty-web",
		"http://127.0.0.1:9245/test?a=1&b=2",
		"mailto:test@example.com",
	} {
		if _, err := ValidateExternalURL(u); err != nil {
			t.Fatalf("expected valid URL %q, got %v", u, err)
		}
	}
	for _, u := range []string{
		"",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/cmd.exe",
		"https://",
		"mailto:",
	} {
		if _, err := ValidateExternalURL(u); err == nil {
			t.Fatalf("expected error for invalid URL %q", u)
		}
	}
}

func TestExpandCustomArgsPreservesSpacesAndQuotes(t *testing.T) {
	bin, args, err := expandCustomArgs(`"C:\My Tools\nvim.exe" +{line} "{path}"`, `C:\My Repo\src\file 1.go`, 42, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if bin != `C:\My Tools\nvim.exe` || len(args) != 2 || args[0] != "+42" || args[1] != `C:\My Repo\src\file 1.go` {
		t.Fatalf("unexpected bin/args: %q %#v", bin, args)
	}
	if _, _, err := expandCustomArgs(`code --goto "{path}`, `C:\repo\a.go`, 1, 0); err == nil {
		t.Fatal("expected unclosed quote error")
	}
}

func TestRevealInExplorerValidation(t *testing.T) {
	if err := RevealInExplorer(""); err == nil {
		t.Fatal("expected error for empty path")
	}
	if err := RevealInExplorer(filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatal("expected error for missing dir")
	}
	f := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RevealInExplorer(f); err == nil {
		t.Fatal("expected error when target is a file")
	}
}

func TestReadRepoFileFullAndEdgeCases(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "src")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "app.ts"), []byte("line 1\nline 2\nline 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "bin.dat"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadRepoFile(root, "@app.ts:2:5")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Exists || got.IsDir || got.Binary || got.Truncated {
		t.Fatalf("unexpected flags: %+v", got)
	}
	if got.Path != "src/app.ts" || got.Language != "TypeScript" || got.FocusLine != 2 ||
		got.FocusCol != 5 || got.LineCount != 3 {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	if got.Content != "line 1\nline 2\nline 3\n" {
		t.Fatalf("unexpected content: %q", got.Content)
	}

	missing, err := ReadRepoFile(root, "src/missing.ts")
	if err != nil {
		t.Fatal(err)
	}
	if missing.Exists {
		t.Fatal("expected missing file")
	}

	dirRes, err := ReadRepoFile(root, "src")
	if err != nil {
		t.Fatal(err)
	}
	if !dirRes.Exists || !dirRes.IsDir {
		t.Fatalf("expected dir flags, got %+v", dirRes)
	}

	binRes, err := ReadRepoFile(root, "src/bin.dat")
	if err != nil {
		t.Fatal(err)
	}
	if !binRes.Exists || !binRes.Binary || binRes.Content != "" {
		t.Fatalf("expected binary detection, got %+v", binRes)
	}

	if _, err := ReadRepoFile(root, "../outside.txt"); err == nil {
		t.Fatal("expected path traversal error")
	}
}

func TestReadPdfCsvSvgClassification(t *testing.T) {
	root := t.TempDir()
	writePreviewDocs(t, root)

	pdfRead, err := ReadRepoFile(root, "docs/ascii.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !pdfRead.Binary || pdfRead.PreviewKind != string(FileKindPDF) ||
		pdfRead.MimeType != "application/pdf" || pdfRead.Content != "" {
		t.Fatalf("expected binary PDF classification, got %+v", pdfRead)
	}

	csvRead, err := ReadRepoFile(root, "docs/data.csv")
	if err != nil {
		t.Fatal(err)
	}
	if csvRead.Binary || csvRead.PreviewKind != string(FileKindCSV) || csvRead.MimeType != "text/csv" {
		t.Fatalf("unexpected CSV read metadata: %+v", csvRead)
	}

	svgRead, err := ReadRepoFile(root, "docs/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	if svgRead.Binary || svgRead.PreviewKind != string(FileKindSVG) || svgRead.MimeType != "image/svg+xml" {
		t.Fatalf("unexpected SVG read metadata: %+v", svgRead)
	}
}

func TestReadBinaryImageFile(t *testing.T) {
	root := t.TempDir()
	writePreviewDocs(t, root)

	binImg, err := ReadRepoBinaryFile(root, "docs/pixel.png")
	if err != nil {
		t.Fatal(err)
	}
	if !binImg.Exists || binImg.TooLarge || binImg.PreviewKind != string(FileKindImage) ||
		binImg.MimeType != "image/png" || binImg.DataBase64 == "" {
		t.Fatalf("unexpected binary image read: %+v", binImg)
	}

	if _, traversalErr := ReadRepoBinaryFile(root, "../outside.pdf"); traversalErr == nil {
		t.Fatal("expected path traversal error in ReadRepoBinaryFile")
	}
}

func TestPreviewImageAndPdf(t *testing.T) {
	root := t.TempDir()
	writePreviewDocs(t, root)

	imgPrev, err := PreviewRepoFile(root, "docs/pixel.png", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !imgPrev.Binary || imgPrev.PreviewKind != string(FileKindImage) || imgPrev.PreviewBase64 == "" {
		t.Fatalf("expected hover thumbnail for small image, got %+v", imgPrev)
	}

	pdfPrev, err := PreviewRepoFile(root, "docs/ascii.pdf", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !pdfPrev.Binary || pdfPrev.PreviewKind != string(FileKindPDF) || pdfPrev.Snippet != "PDF document" {
		t.Fatalf("unexpected PDF hover preview: %+v", pdfPrev)
	}
}

// writePreviewDocs creates the docs fixture for read/preview tests and returns its dir.
func writePreviewDocs(t *testing.T, root string) string {
	t.Helper()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}

	// ASCII-only PDF without NUL bytes must still classify as binary PDF.
	pdfBytes := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	if err := os.WriteFile(filepath.Join(docs, "ascii.pdf"), pdfBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Minimal 1x1 PNG.
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	if err := os.WriteFile(filepath.Join(docs, "pixel.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "data.csv"), []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "icon.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return docs
}

func TestResolveRepoExplorerTargetValidation(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "mod.go")
	if err := os.WriteFile(file, []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	abs, rel, err := resolveRepoExplorerTarget(root, "mod.go:12")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "pkg/mod.go" || abs != file {
		t.Fatalf("got (%q, %q), want (%q, %q)", abs, rel, file, "pkg/mod.go")
	}

	if _, _, err := resolveRepoExplorerTarget(root, "../escape.go"); err == nil {
		t.Fatal("expected path traversal error")
	}
	if _, _, err := resolveRepoExplorerTarget(root, "   "); err == nil {
		t.Fatal("expected empty path error")
	}

	nearest := nearestExistingDir(filepath.Join(root, "pkg", "missing", "deep"), root)
	if nearest != sub {
		t.Fatalf("nearestExistingDir = %q, want %q", nearest, sub)
	}
}

func TestNotifyOSWithoutRuntimeAndClickEmit(t *testing.T) {
	var emittedName string
	var emittedData any
	n := NewNotifier(events.Func(func(name string, data any) {
		emittedName = name
		emittedData = data
	}))

	sent, err := n.NotifyOS(NotificationRequest{ID: "test-1", Title: "Input required", Silent: true})
	if err != nil || sent {
		t.Fatalf("expected (false, nil), got (%v, %v)", sent, err)
	}

	opts := buildNotificationOptionsForPlatform(NotificationRequest{
		Title:             "   ",
		Subtitle:          " Chats ",
		Body:              " Reply ready ",
		ThreadID:          " sess-1 ",
		Screen:            " chats ",
		Source:            "chat",
		RepoPath:          `C:\Arbeit\fabrik`,
		BoardID:           "cb-1",
		SessionID:         "sess-1",
		JobID:             "job-1",
		RunID:             "run-1",
		FlowSlug:          "flow-a",
		TerminalSessionID: "term-1",
		DedupeKey:         "question:q-1",
		Silent:            true,
	}, "darwin", "")
	if opts.ID == "" || opts.Title != "Fabrik" || opts.Subtitle != "Chats" || opts.ThreadID != "sess-1" || opts.Sound == nil || !opts.Sound.Silent {
		t.Fatalf("unexpected darwin notification options: %+v", opts)
	}
	if opts.Data["repo_path"] != `C:\Arbeit\fabrik` || opts.Data["session_id"] != "sess-1" || opts.Data["dedupe_key"] != "question:q-1" {
		t.Fatalf("missing deep-link fields in Data: %+v", opts.Data)
	}

	winOpts := buildNotificationOptionsForPlatform(NotificationRequest{
		ID:        "win-1",
		Title:     "Input required",
		Subtitle:  "Chat question",
		Body:      "Approve?",
		ThreadID:  "sess-1",
		Screen:    "chats",
		SessionID: "sess-1",
	}, "windows", `C:\icon.png`)
	if winOpts.ThreadID != "" {
		t.Fatalf("expected empty ThreadID on Windows to avoid invalid Wails <header>, got %q", winOpts.ThreadID)
	}
	if winOpts.Subtitle != "" || winOpts.Body != "Chat question\nApprove?" {
		t.Fatalf("expected Subtitle folded into Body on Windows, got subtitle=%q body=%q", winOpts.Subtitle, winOpts.Body)
	}
	if winOpts.Data["thread_id"] != "sess-1" {
		t.Fatalf("expected thread_id preserved in Data on Windows, got %+v", winOpts.Data)
	}

	linuxOpts := buildNotificationOptionsForPlatform(NotificationRequest{
		ID:    "lin-1",
		Title: "Done",
		Body:  "Finished",
	}, "linux", "/tmp/icon.png")
	if len(linuxOpts.Attachments) != 1 || linuxOpts.Attachments[0].Path != "/tmp/icon.png" {
		t.Fatalf("expected icon attachment on Linux, got %+v", linuxOpts.Attachments)
	}

	n.HandleResponse(notifications.NotificationResult{
		Response: notifications.NotificationResponse{
			ID: "alert-42",
			UserInfo: map[string]any{
				"screen":              "tracker",
				"thread_id":           "job-7",
				"source":              "queue",
				"repo_path":           `C:\Arbeit\fabrik`,
				"board_id":            "cb-9",
				"session_id":          "sess-9",
				"job_id":              "job-7",
				"run_id":              "run-7",
				"flow_slug":           "ci-fast",
				"terminal_session_id": "term-7",
				"dedupe_key":          "queue:job-7:done",
			},
		},
	})
	if emittedName != EventNotificationClicked {
		t.Fatalf("expected %q, got %q", EventNotificationClicked, emittedName)
	}
	ev, ok := emittedData.(NotificationClickEvent)
	if !ok ||
		ev.ID != "alert-42" ||
		ev.Screen != "tracker" ||
		ev.ThreadID != "job-7" ||
		ev.Source != "queue" ||
		ev.RepoPath != `C:\Arbeit\fabrik` ||
		ev.BoardID != "cb-9" ||
		ev.SessionID != "sess-9" ||
		ev.JobID != "job-7" ||
		ev.RunID != "run-7" ||
		ev.FlowSlug != "ci-fast" ||
		ev.TerminalSessionID != "term-7" ||
		ev.DedupeKey != "queue:job-7:done" {
		t.Fatalf("unexpected click event: %#v", emittedData)
	}
}

// fakeDockBadge records badge calls so Notifier badge sync is testable without a Wails runtime.
type fakeDockBadge struct {
	mu      sync.Mutex
	labels  []string
	removes int
}

func (f *fakeDockBadge) SetBadge(label string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.labels = append(f.labels, label)
	return nil
}

func (f *fakeDockBadge) RemoveBadge() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removes++
	return nil
}

func (f *fakeDockBadge) state() (labels []string, removes int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.labels...), f.removes
}

// fakeDelivered counts delivered-notification clears.
type fakeDelivered struct {
	mu      sync.Mutex
	cleared int
}

func (f *fakeDelivered) RemoveAllDeliveredNotifications() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleared++
	return nil
}

func (f *fakeDelivered) clears() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cleared
}

func TestNotifierSyncBadgeCountSetsCappedLabel(t *testing.T) {
	dockSvc := &fakeDockBadge{}
	delivered := &fakeDelivered{}
	n := NewNotifier(nil)
	n.AttachBadgeServices(dockSvc, delivered)

	cases := map[int]string{1: "1", 7: "7", 42: "42", 99: "99", 100: "99+", 1234: "99+"}
	for unread, want := range cases {
		n.SyncBadgeCount(unread)
		labels, removes := dockSvc.state()
		if got := labels[len(labels)-1]; got != want {
			t.Fatalf("SyncBadgeCount(%d) badge label = %q, want %q", unread, got, want)
		}
		if removes != 0 {
			t.Fatalf("SyncBadgeCount(%d) removed the badge %d times, want 0", unread, removes)
		}
	}
	if delivered.clears() != 0 {
		t.Fatalf("positive unread must not clear delivered notifications, cleared %d times", delivered.clears())
	}
}

func TestNotifierSyncBadgeCountZeroClearsBadgeAndDelivered(t *testing.T) {
	dockSvc := &fakeDockBadge{}
	delivered := &fakeDelivered{}
	n := NewNotifier(nil)
	n.AttachBadgeServices(dockSvc, delivered)

	n.SyncBadgeCount(3)
	n.SyncBadgeCount(0)

	labels, removes := dockSvc.state()
	if len(labels) != 1 || labels[0] != "3" {
		t.Fatalf("unexpected badge labels: %v", labels)
	}
	if removes != 1 {
		t.Fatalf("RemoveBadge calls = %d, want 1", removes)
	}
	if delivered.clears() != 1 {
		t.Fatalf("delivered clears = %d, want 1", delivered.clears())
	}

	n.SyncBadgeCount(-5)
	if _, removes = dockSvc.state(); removes != 2 {
		t.Fatalf("negative unread must still clear the badge, RemoveBadge calls = %d", removes)
	}
	if delivered.clears() != 2 {
		t.Fatalf("negative unread must still clear delivered notifications, clears = %d", delivered.clears())
	}
}

func TestNotifierClearBadgeAndDeliveredIsUnconditional(t *testing.T) {
	dockSvc := &fakeDockBadge{}
	delivered := &fakeDelivered{}
	n := NewNotifier(nil)
	n.AttachBadgeServices(dockSvc, delivered)

	// A stale OS badge/delivered banner can exist even when the local slice has no unread rows,
	// so the clear path must not consult a count first.
	n.ClearBadgeAndDelivered()
	n.ClearBadgeAndDelivered()

	if _, removes := dockSvc.state(); removes != 2 {
		t.Fatalf("RemoveBadge calls = %d, want 2", removes)
	}
	if delivered.clears() != 2 {
		t.Fatalf("delivered clears = %d, want 2", delivered.clears())
	}
}

func TestNotifierBadgeNilSafeWithoutRuntime(t *testing.T) {
	// Never attached: no dock, no delivered cleaner, no Wails runtime.
	n := NewNotifier(nil)
	n.SyncBadgeCount(4)
	n.SyncBadgeCount(0)
	n.ClearBadgeAndDelivered()

	// Explicitly nil services must behave the same.
	n.AttachBadgeServices(nil, nil)
	n.SyncBadgeCount(4)
	n.SyncBadgeCount(0)
	n.ClearBadgeAndDelivered()

	// nil svc with a zero-value Notifier must not panic either.
	var zero Notifier
	zero.ClearBadgeAndDelivered()
}

// blockingDockBadge holds SetBadge open until released, exposing lock inversions.
type blockingDockBadge struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingDockBadge) SetBadge(string) error {
	close(b.entered)
	<-b.release
	return nil
}

func (b *blockingDockBadge) RemoveBadge() error { return nil }

func TestNotifierBadgeSyncDoesNotHoldNotifierLock(t *testing.T) {
	// macOS marshals badge calls onto the main queue; holding n.mu across them would deadlock
	// any goroutine that needs the lock (status checks, OS notification sends).
	blocking := &blockingDockBadge{entered: make(chan struct{}), release: make(chan struct{})}
	n := NewNotifier(nil)
	n.AttachBadgeServices(blocking, &fakeDelivered{})

	synced := make(chan struct{})
	go func() {
		n.SyncBadgeCount(2)
		close(synced)
	}()

	select {
	case <-blocking.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("SyncBadgeCount never reached the dock service")
	}

	status := make(chan OSNotificationStatus, 1)
	go func() { status <- n.Status() }()
	select {
	case <-status:
	case <-time.After(2 * time.Second):
		close(blocking.release)
		t.Fatal("Status blocked while SyncBadgeCount was calling the dock service: notifier lock held")
	}

	close(blocking.release)
	select {
	case <-synced:
	case <-time.After(2 * time.Second):
		t.Fatal("SyncBadgeCount did not return")
	}
}
