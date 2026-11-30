package canvashandoff

import (
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Cleanup closes (sql.DB, stores) after a
// successful handoff have no caller to report to, and errcheck with
// check-blank flags even `_ = c.Close()`, so every cleanup path funnels
// through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("canvashandoff: close: %v", err)
	}
}
