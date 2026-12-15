package export

import (
	"context"
	"log"
	"path/filepath"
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
	timer   *time.Timer
	gen     uint64
}

//nolint:gochecknoglobals // debounce state shared across saves by design.
var (
	exportMu      sync.Mutex
	exportRunMu   sync.Mutex
	exportPending = map[string]*pendingExport{}
)

// CancelPendingForTest stops any queued debounce export and waits for any
// in-flight background export to finish before test temp-dir cleanup runs.
func CancelPendingForTest() {
	exportMu.Lock()
	for _, p := range exportPending {
		if p.timer != nil {
			p.timer.Stop()
		}
	}
	exportPending = map[string]*pendingExport{}
	exportMu.Unlock()
	exportRunMu.Lock()
	exportRunMu.Unlock() //nolint:staticcheck // barrier: wait for in-flight timer callback to exit
	CancelRepoPendingForTest()
}

func PublishAfterSave(ctx context.Context, st *issuestore.Store, issueID string, op string) error {
	root, err := normalizeRepoRoot(st.Repo)
	if err != nil {
		root = filepath.Clean(st.Repo)
	}
	exportMu.Lock()
	defer exportMu.Unlock()
	p := exportPending[root]
	if p == nil {
		p = &pendingExport{repo: root}
		exportPending[root] = p
	}
	p.issueID = issueID
	p.op = op
	p.gen++
	gen := p.gen
	if p.timer != nil {
		p.timer.Stop()
	}
	//nolint:contextcheck // timer callback runs without a request context; it owns its background context.
	p.timer = time.AfterFunc(exportDebounce, func() {
		runPendingExport(root, p, gen)
	})
	return nil
}

func runPendingExport(root string, expected *pendingExport, expectedGen uint64) {
	exportRunMu.Lock()
	defer exportRunMu.Unlock()
	exportMu.Lock()
	p := exportPending[root]
	if p != expected || p.gen != expectedGen {
		exportMu.Unlock()
		return
	}
	delete(exportPending, root)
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
}

func PublishIssues(ctx context.Context, st *issuestore.Store) error {
	if _, err := Issues(ctx, st); err != nil {
		return err
	}
	//nolint:contextcheck // SignalIssues is fire-and-forget notify without a context API.
	listen.SignalIssues(st.Repo, "", "export")
	return nil
}
