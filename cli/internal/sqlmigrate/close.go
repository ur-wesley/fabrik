package sqlmigrate

import (
	"io"
	"log"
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
