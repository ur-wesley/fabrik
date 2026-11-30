package sqlmigrate

import (
	"io"
	"log"
	"os"
)

// closeQuiet closes best-effort cleanup handles where no error can propagate
// (errcheck clean). Callers already return the primary error, so a close
// failure has nothing to report.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("sqlmigrate: close: %v", err)
	}
}

// removeQuiet removes best-effort cleanup files (errcheck clean).
func removeQuiet(path string) {
	if err := os.Remove(path); err != nil {
		log.Printf("sqlmigrate: remove %s: %v", path, err)
	}
}

// renameQuiet renames best-effort cleanup files (errcheck clean).
func renameQuiet(oldpath, newpath string) {
	if err := os.Rename(oldpath, newpath); err != nil {
		log.Printf("sqlmigrate: rename %s -> %s: %v", oldpath, newpath, err)
	}
}
