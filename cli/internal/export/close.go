package export

import (
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Export snapshot closes (sql.DB, rows,
// files) after a successful export have no caller to report to, and errcheck
// with check-blank flags even `_ = c.Close()`, so every cleanup path funnels
// through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("export: close: %v", err)
	}
}
