//go:build windows && !headless

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func TestBuildWindowsFallbackToastXML(t *testing.T) {
	xmlOut, err := buildWindowsFallbackToastXML(NotificationRequest{
		Title:    `Input <needed> & "review"`,
		Subtitle: "Chat & Flow",
		Body:     "Line 1 <ok>",
		ThreadID: "sess-123",
		Silent:   true,
	}, `C:\Users\dev\AppData\Local\io.w4y.fabrik\notification-toast-icon.png`)
	if err != nil {
		t.Fatalf("buildWindowsFallbackToastXML failed: %v", err)
	}

	if strings.Contains(xmlOut, "<header") {
		t.Fatalf("expected no <header> element in Windows toast XML, got:\n%s", xmlOut)
	}
	if !strings.Contains(xmlOut, `&lt;needed&gt; &amp; &#34;review&#34;`) {
		t.Fatalf("expected escaped title in XML, got:\n%s", xmlOut)
	}
	if !strings.Contains(xmlOut, "Chat &amp; Flow&#xA;Line 1 &lt;ok&gt;") {
		t.Fatalf("expected folded subtitle+body in XML, got:\n%s", xmlOut)
	}
	if !strings.Contains(xmlOut, `placement="appLogoOverride"`) || !strings.Contains(xmlOut, `file:///C:/Users/dev/AppData/Local/io.w4y.fabrik/notification-toast-icon.png`) {
		t.Fatalf("expected appLogoOverride icon in XML, got:\n%s", xmlOut)
	}
	if !strings.Contains(xmlOut, `<audio silent="true"></audio>`) {
		t.Fatalf("expected silent audio tag in XML, got:\n%s", xmlOut)
	}
}

func TestStageToastIconIdempotent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "icons")
	payload := []byte{0x89, 0x50, 0x4e, 0x47, 0x01, 0x02}

	p1, err := stageToastIcon(dir, payload)
	if err != nil {
		t.Fatalf("first stageToastIcon failed: %v", err)
	}
	info1, err := os.Stat(p1)
	if err != nil {
		t.Fatalf("stat staged icon failed: %v", err)
	}

	p2, err := stageToastIcon(dir, payload)
	if err != nil {
		t.Fatalf("second stageToastIcon failed: %v", err)
	}
	if p1 != p2 {
		t.Fatalf("expected identical path, got %q vs %q", p1, p2)
	}
	info2, err := os.Stat(p2)
	if err != nil {
		t.Fatalf("stat staged icon 2 failed: %v", err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("expected idempotent skip without rewrite when content matches")
	}

	updated := []byte{0x89, 0x50, 0x4e, 0x47, 0x09, 0x09}
	p3, err := stageToastIcon(dir, updated)
	if err != nil {
		t.Fatalf("third stageToastIcon failed: %v", err)
	}
	got, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read updated icon failed: %v", err)
	}
	if string(got) != string(updated) {
		t.Fatalf("expected updated icon bytes, got %x", got)
	}
}

func TestPlatformWorkerConcurrentSendAndShutdown(t *testing.T) {
	p := &platformDelivery{
		jobs:   make(chan winNotifyJob, 16),
		stopCh: make(chan struct{}),
	}
	p.lastBackend.Store(winBackendPrimary)
	go p.runMTAWorker()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.sendOnWorker(nil, buildNotificationOptions(NotificationRequest{
				ID:    "concurrent-1",
				Title: "Test",
			})); err != nil {
				t.Errorf("sendOnWorker failed: %v", err)
			}
		}()
	}
	wg.Wait()

	p.shutdown()
	p.shutdown()

	if err := p.sendOnWorker(nil, buildNotificationOptions(NotificationRequest{
		ID:    "after-stop",
		Title: "Test",
	})); err == nil {
		t.Fatal("expected error after shutdown")
	}

	n := NewNotifier(events.Nop())
	sent, err := n.NotifyOS(NotificationRequest{ID: "no-runtime", Title: "Test"})
	if err != nil || sent {
		t.Fatalf("expected (false, nil), got (%v, %v)", sent, err)
	}
	n.Shutdown()
}
