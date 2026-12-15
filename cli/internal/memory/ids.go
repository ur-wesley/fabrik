package memory

import (
	"errors"
	"strings"
)

// ErrNotFound is returned when an observation does not exist or has been
// tombstoned before an update could apply.
var ErrNotFound = errors.New("fabrik: observation not found")

const maxIDAttempts = 5

// isUniqueConstraintError reports whether err is a SQLite unique/primary-key
// constraint violation, which is the signal to regenerate a fresh hash id.
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "unique constraint") ||
		strings.Contains(lower, "primary key constraint")
}

// isOpenSessionActorConflict reports the partial unique-index violation for
// an already-open session belonging to the same actor.
func isOpenSessionActorConflict(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "sessions.actor") ||
		strings.Contains(lower, "sessions_actor_open")
}
