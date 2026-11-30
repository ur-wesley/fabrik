package homeapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ChangeStatus is the lifecycle state of a single change.
type ChangeStatus string

const (
	ChangePending   ChangeStatus = "pending"
	ChangeApplied   ChangeStatus = "applied"
	ChangeDiscarded ChangeStatus = "discarded"
	ChangeFailed    ChangeStatus = "failed"
	ChangeUndone    ChangeStatus = "undone"
)

// Change is one recorded operation call inside a change set.
type Change struct {
	Result  any             `json:"result,omitempty"`
	Undo    *OpCall         `json:"undo,omitempty"`
	Op      string          `json:"op"`
	Summary string          `json:"summary"`
	Risk    Risk            `json:"risk"`
	Status  ChangeStatus    `json:"status"`
	Error   string          `json:"error,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
}

// ChangeSet groups the changes recorded by one script run.
type ChangeSet struct {
	ID        string   `json:"id"`         // "cs_" + unix-nano + "_" + 6 hex chars
	CreatedAt string   `json:"created_at"` // RFC3339Nano UTC
	Status    string   `json:"status"`     // pending|partial|discarded|undone|applied
	Changes   []Change `json:"changes"`
}

// HomeDir returns $FABRIK_HOME_DIR if set, else <AppData>/io.w4y.fabrik/home, creating it.
func HomeDir() (string, error) {
	dir, err := store.HomeChangesetsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, nil
}

func changeSetDir() (string, error) {
	home, err := HomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "changesets")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, nil
}

// computeStatus derives a change set's status from its changes.
// Rule (first match wins): any pending -> pending; any failed -> partial;
// all discarded -> discarded; every non-discarded change undone -> undone;
// else applied.
func computeStatus(changes []Change) string {
	hasPending, hasFailed, allDiscarded, allUndone := false, false, true, true
	for _, c := range changes {
		switch c.Status {
		case ChangePending:
			hasPending = true
		case ChangeFailed:
			hasFailed = true
		case ChangeApplied, ChangeDiscarded, ChangeUndone:
			// Terminal states need no flag here; the outcome is derived below.
		}
		if c.Status != ChangeDiscarded {
			allDiscarded = false
			if c.Status != ChangeUndone {
				allUndone = false
			}
		}
	}
	switch {
	case hasPending:
		return "pending"
	case hasFailed:
		return "partial"
	case allDiscarded:
		return "discarded"
	case allUndone:
		return "undone"
	default:
		return "applied"
	}
}

// SaveChangeSet recomputes cs.Status and writes the set as JSON.
func SaveChangeSet(cs *ChangeSet) error {
	if cs.ID == "" || strings.ContainsAny(cs.ID, `/\`) || strings.Contains(cs.ID, "..") {
		return fmt.Errorf("homeapi: invalid change set id %q", cs.ID)
	}
	cs.Status = computeStatus(cs.Changes)
	dir, err := changeSetDir()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cs, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, cs.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ListChangeSets returns change sets newest first. status "" means all.
// A missing changesets directory yields an empty list.
func ListChangeSets(status string) ([]ChangeSet, error) {
	dir, err := changeSetDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []ChangeSet{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		//nolint:gosec // G304: name is from our own dir listing, suffix-checked.
		data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, e.Name())))
		if err != nil {
			log.Printf("homeapi: skipping change set file %s: %v", e.Name(), err)
			continue
		}
		var cs ChangeSet
		if err := json.Unmarshal(data, &cs); err != nil {
			log.Printf("homeapi: skipping unparsable change set file %s: %v", e.Name(), err)
			continue
		}
		if status != "" && cs.Status != status {
			continue
		}
		out = append(out, cs)
	}
	sort.Slice(out, func(i, j int) bool {
		ti, ierr := time.Parse(time.RFC3339Nano, out[i].CreatedAt)
		tj, jerr := time.Parse(time.RFC3339Nano, out[j].CreatedAt)
		if ierr != nil || jerr != nil {
			if out[i].CreatedAt != out[j].CreatedAt {
				return out[i].CreatedAt > out[j].CreatedAt
			}
			return out[i].ID > out[j].ID
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// GetChangeSet loads one change set by id.
func GetChangeSet(id string) (ChangeSet, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return ChangeSet{}, fmt.Errorf("homeapi: invalid change set id %q", id)
	}
	dir, err := changeSetDir()
	if err != nil {
		return ChangeSet{}, err
	}
	//nolint:gosec // G304: id is validated above to be a bare file name.
	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, id+".json")))
	if err != nil {
		return ChangeSet{}, fmt.Errorf("homeapi: change set %s: %w", id, err)
	}
	var cs ChangeSet
	if err := json.Unmarshal(data, &cs); err != nil {
		return ChangeSet{}, fmt.Errorf("homeapi: parse change set %s: %w", id, err)
	}
	return cs, nil
}

// changeSetMu serialises Apply, Discard and Undo so that a change set is read,
// checked, executed and saved as one step. Concurrent callers (for example a
// double click in the UI) cannot run the same pending change twice.
//
//nolint:gochecknoglobals // mutex guarding change set read-modify-write, intentionally process-wide.
var changeSetMu sync.Mutex

// ApplyChangeSet runs every pending change in the set. Failures are recorded
// per change and do not stop the rest. The set must be pending.
func ApplyChangeSet(ctx context.Context, reg *Registry, id string) (ChangeSet, error) {
	changeSetMu.Lock()
	defer changeSetMu.Unlock()
	cs, err := GetChangeSet(id)
	if err != nil {
		return ChangeSet{}, err
	}
	if cs.Status != "pending" {
		return cs, fmt.Errorf("homeapi: change set %s is %s, not pending", id, cs.Status)
	}
	for i := range cs.Changes {
		c := &cs.Changes[i]
		if c.Status != ChangePending {
			continue
		}
		op, ok := reg.Lookup(c.Op)
		if !ok {
			c.Status = ChangeFailed
			c.Error = "unknown op " + c.Op
			continue
		}
		var result any
		var undo *OpCall
		err := callGuarded(op, func() error {
			var e error
			result, undo, e = op.Run(ctx, c.Args)
			return e
		})
		if err != nil {
			c.Status = ChangeFailed
			c.Error = err.Error()
			continue
		}
		plain, err := plainJSON(result)
		if err != nil {
			c.Status = ChangeFailed
			c.Error = err.Error()
			continue
		}
		c.Status = ChangeApplied
		c.Result = plain
		c.Undo = undo
	}
	if err := SaveChangeSet(&cs); err != nil {
		return cs, err
	}
	return cs, nil
}

// DiscardChangeSet marks every pending change as discarded. The set must be pending.
func DiscardChangeSet(id string) (ChangeSet, error) {
	changeSetMu.Lock()
	defer changeSetMu.Unlock()
	cs, err := GetChangeSet(id)
	if err != nil {
		return ChangeSet{}, err
	}
	if cs.Status != "pending" {
		return cs, fmt.Errorf("homeapi: change set %s is %s, not pending", id, cs.Status)
	}
	for i := range cs.Changes {
		if cs.Changes[i].Status == ChangePending {
			cs.Changes[i].Status = ChangeDiscarded
		}
	}
	if err := SaveChangeSet(&cs); err != nil {
		return cs, err
	}
	return cs, nil
}

// UndoChangeSet runs the Undo of each applied change in reverse order and marks
// it undone. Applied changes without an Undo are left as they are. It errors
// when the set has nothing undoable.
func UndoChangeSet(ctx context.Context, reg *Registry, id string) (ChangeSet, error) {
	changeSetMu.Lock()
	defer changeSetMu.Unlock()
	cs, err := GetChangeSet(id)
	if err != nil {
		return ChangeSet{}, err
	}
	undoable := 0
	for _, c := range cs.Changes {
		if c.Status == ChangeApplied && c.Undo != nil {
			undoable++
		}
	}
	if undoable == 0 {
		return cs, errors.New("homeapi: nothing to undo in change set " + id)
	}
	var failures []string
	for i := len(cs.Changes) - 1; i >= 0; i-- {
		c := &cs.Changes[i]
		if c.Status != ChangeApplied || c.Undo == nil {
			continue
		}
		op, ok := reg.Lookup(c.Undo.Op)
		if !ok {
			c.Error = "unknown undo op " + c.Undo.Op
			failures = append(failures, c.Op+": "+c.Error)
			continue
		}
		err := callGuarded(op, func() error {
			_, _, e := op.Run(ctx, c.Undo.Args)
			return e
		})
		if err != nil {
			c.Error = "undo failed: " + err.Error()
			failures = append(failures, c.Op+": "+c.Error)
			continue
		}
		c.Status = ChangeUndone
		c.Error = ""
	}
	if err := SaveChangeSet(&cs); err != nil {
		return cs, err
	}
	if len(failures) > 0 {
		return cs, fmt.Errorf(
			"homeapi: undo of change set %s left %d change(s) unreverted: %s",
			id, len(failures), strings.Join(failures, "; "),
		)
	}
	return cs, nil
}

// plainJSON round-trips v through JSON so it holds only plain values.
func plainJSON(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("result is not JSON-serializable: %w", err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}
