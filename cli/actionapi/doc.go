// Package actionapi is the public versioned action registry for the Fabrik
// operator shell (Stage 1: read/preview/status only).
//
// Stage B (write/destructive mutations, atomicity, audit) is explicitly out
// of scope: Invoke fails closed with code mutations_disabled for every
// write/destructive capability until the Stage B gate passes.
//
// cli/internal/* cannot be imported from the gui module (Go internal rule),
// so gui imports cli/actionapi directly — same pattern as cli/canvasapi.
package actionapi
