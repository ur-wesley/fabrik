package canvaslink

import (
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Cleanup closes (sql.DB, rows) after a
// successful autolink have no caller to report to, and errcheck with
// check-blank flags even `_ = c.Close()`, so every cleanup path funnels
// through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("canvaslink: close: %v", err)
	}
}
