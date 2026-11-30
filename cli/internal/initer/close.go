package initer

import "io"

// closeQuiet best-effort closes c. File closes only report errors that
// callers cannot act on (the write result is already known), so every site
// funnels through here instead of sprinkling unchecked Close calls.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	// Best-effort cleanup: nothing to report to the caller.
	if err := c.Close(); err != nil {
		return
	}
}
