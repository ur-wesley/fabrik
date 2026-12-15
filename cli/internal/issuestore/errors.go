package issuestore

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
)

var ErrNotFound = errors.New("issue not found")

var ErrNoReady = errors.New("no ready issues")

// ErrValidation marks caller-field validation failures so CLI callers can map
// them to usage errors and StoreErr does not prepend the store prefix.
type ErrValidation struct {
	Err error
	Msg string
}

func (e *ErrValidation) Error() string { return e.Msg }

// Unwrap exposes the underlying domain error while keeping the validation
// classification for CLI usage-error mapping.
func (e *ErrValidation) Unwrap() error { return e.Err }

// Validationf builds a validation error whose message carries the fabrik prefix.
func Validationf(format string, args ...any) error {
	return &ErrValidation{Msg: fmt.Sprintf("fabrik: "+format, args...)}
}

// IsValidation reports whether err is a validation error.
func IsValidation(err error) bool {
	var v *ErrValidation
	return errors.As(err, &v)
}

type ErrClaimLost struct {
	ID string
}

func (e *ErrClaimLost) Error() string {
	return fmt.Sprintf("fabrik: issue %s was claimed by another agent", e.ID)
}

type ErrNotAssignee struct {
	ID       string
	Assignee string
}

func (e *ErrNotAssignee) Error() string {
	return fmt.Sprintf("fabrik: issue %s is assigned to %s", e.ID, e.Assignee)
}

type ErrIssueStatus struct {
	ID     string
	Status string
}

func (e *ErrIssueStatus) Error() string {
	return fmt.Sprintf("fabrik: issue %s is %s", e.ID, e.Status)
}

type ErrIssueBlocked struct {
	ID        string
	BlockerID string
}

func (e *ErrIssueBlocked) Error() string {
	return fmt.Sprintf("fabrik: issue %s is blocked by %s", e.ID, e.BlockerID)
}

type ErrDepSelf struct{}

func (e *ErrDepSelf) Error() string {
	return "fabrik: an issue cannot block itself"
}

type ErrDepCycle struct {
	ID string
}

func (e *ErrDepCycle) Error() string {
	return fmt.Sprintf("fabrik: dep would cycle at %s", e.ID)
}

type ErrDepNotFound struct {
	BlockedID string
	BlockerID string
	Kind      string
}

func (e *ErrDepNotFound) Error() string {
	return fmt.Sprintf("fabrik: dependency %s -> %s (%s) not found", e.BlockedID, e.BlockerID, e.Kind)
}

type ErrParentNotFound struct {
	ID string
}

func (e *ErrParentNotFound) Error() string {
	return fmt.Sprintf("fabrik: parent %s not found", e.ID)
}

type ErrRequestKeyConflict struct {
	Key string
	ID  string
}

func (e *ErrRequestKeyConflict) Error() string {
	return fmt.Sprintf("fabrik: request key %q conflicts with existing issue %s", e.Key, e.ID)
}

type ErrNoteTooLong struct{}

func (e *ErrNoteTooLong) Error() string {
	return "fabrik: note is too long"
}

type ErrBranchNotFound struct {
	Name string
}

func (e *ErrBranchNotFound) Error() string {
	return fmt.Sprintf("fabrik: branch %s not found", e.Name)
}

type ErrUnknownCommit struct {
	Ref string
}

func (e *ErrUnknownCommit) Error() string {
	return fmt.Sprintf("fabrik: unknown commit %s", e.Ref)
}

func StoreErr(err error) error {
	if err == nil {
		return nil
	}
	var schemaNewer *sqlmigrate.ErrSchemaNewer
	if errors.As(err, &schemaNewer) {
		return err
	}
	// Domain, validation and lifecycle errors already carry the fabrik prefix;
	// never double-wrap them as "fabrik: store: fabrik: ...".
	if strings.HasPrefix(err.Error(), "fabrik: ") {
		return err
	}
	return fmt.Errorf("fabrik: store: %w", err)
}
