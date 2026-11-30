package canvasapi

import (
	"net/http"
	"testing"
)

// writeTestStub writes a stub HTTP response body. Handlers run on the
// httptest server goroutine, so failures use Errorf rather than require
// (which must run on the test goroutine).
func writeTestStub(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Errorf("test stub write: %v", err)
	}
}
