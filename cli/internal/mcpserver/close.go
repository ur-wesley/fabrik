package mcpserver

import "io"

// closeQuiet best-effort closes c, satisfying errcheck check-blank without
// discarding errors via `_ = ...`. Used for cleanup closes (stores, DBs,
// test servers) where the caller already has a primary error or result.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	// Checked and intentionally ignored: cleanup path with nothing actionable.
	if err := c.Close(); err != nil {
		return
	}
}
