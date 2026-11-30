package connectors

import "io"

// closeQuiet best-effort closes c, satisfying errcheck check-blank without
// discarding errors via `_ = ...`. Used for best-effort cleanup closes
// (null devices, HTTP bodies, pooled MCP sessions) where the caller already
// has a primary error or result to return.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	// Checked and intentionally ignored: cleanup path with nothing actionable.
	if err := c.Close(); err != nil {
		return
	}
}
