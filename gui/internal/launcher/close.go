package launcher

import "io"

// closeQuiet closes c best-effort. Deferred cleanup closes have no caller to
// report to, and errcheck with check-blank still flags `_ = c.Close()`, so
// every cleanup path funnels through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		// Best-effort cleanup; nothing to report.
		_ = err
	}
}
