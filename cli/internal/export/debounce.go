package export

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/listen"
)

const exportDebounce = 200 * time.Millisecond

type pendingExport struct {
	repo    string
	issueID string
	op      string
}

//nolint:gochecknoglobals // debounce state shared across saves by design.
var (
	exportMu      sync.Mutex
	exportRunMu   sync.Mutex
	exportPending *pendingExport
	exportTimer   *time.Timer
)

// CancelPendingForTest stops any queued debounce export and waits for any
// in-flight background export to finish before test temp-dir cleanup runs.
func CancelPendingForTest() {
	exportMu.Lock()
	exportPending = nil
	if exportTimer != nil {
		exportTimer.Stop()
		exportTimer = nil
	}
	exportMu.Unlock()
	exportRunMu.Lock()
	exportRunMu.Unlock() //nolint:staticcheck // barrier: wait for in-flight timer callback to exit
	CancelRepoPendingForTest()
}

func PublishAfterSave(ctx context.Context, st *issuestore.Store, issueID string, op string) error {
	exportMu.Lock()
	defer exportMu.Unlock()
	exportPending = &pendingExport{repo: st.Repo, issueID: issueID, op: op}
	if exportTimer != nil {
		exportTimer.Stop()
	}
	exportTimer = time.AfterFunc(exportDebounce, func() {
		exportRunMu.Lock()
		defer exportRunMu.Unlock()
		exportMu.Lock()
		p := exportPending
		exportPending = nil
		exportTimer = nil
		exportMu.Unlock()
		if p == nil || p.repo == "" {
			return
		}
		bg := context.Background()
		st2, err := issuestore.Open(bg, p.repo)
		if err != nil {
			return
		}
		if _, ierr := Issues(bg, st2); ierr != nil {
			log.Printf("export: background export: %v", ierr)
		}
		closeQuiet(st2)
		//nolint:contextcheck // SignalIssues is fire-and-forget notify without a context API.
		listen.SignalIssues(p.repo, p.issueID, p.op)
	})
	return nil
}

func PublishIssues(ctx context.Context, st *issuestore.Store) error {
	if _, err := Issues(ctx, st); err != nil {
		return err
	}
	//nolint:contextcheck // SignalIssues is fire-and-forget notify without a context API.
	listen.SignalIssues(st.Repo, "", "export")
	return nil
}
