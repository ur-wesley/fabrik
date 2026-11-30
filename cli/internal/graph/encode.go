package graph

import (
	"encoding/json"
	"io"
)

// EncodeJSON is the ONE shared JSON path for every graph result (spec
// 4.10): all CLI --json printers route through it, and the MCP parity
// test marshals handler outputs through it, so CLI bytes and MCP bytes
// are comparable by construction. A single json.Encoder configuration
// (default HTML escaping, trailing newline) keeps old and new output
// byte-identical.
func EncodeJSON(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v)
}

// MarshalJSON is the bytes twin of EncodeJSON for tests that compare
// CLI output against MCP StructuredContent.
func MarshalJSON(v any) ([]byte, error) {
	return json.Marshal(v)
}
