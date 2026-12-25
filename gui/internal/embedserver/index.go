package embedserver

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/gatecore"
)

// rewriteIndex injects the embed config into the inner server's index page and
// leaves every other response alone.
func rewriteIndex(res *http.Response) error {
	// The gate owns these headers; drop any inner copy so they are not duplicated.
	res.Header.Del("Content-Security-Policy")
	res.Header.Del("Referrer-Policy")
	res.Header.Del("X-Content-Type-Options")

	req := res.Request
	if req == nil || req.Method != http.MethodGet || res.StatusCode != http.StatusOK {
		return nil
	}
	p := req.URL.Path
	if p != "/" && p != "/index.html" {
		return nil
	}
	ct := strings.ToLower(strings.TrimSpace(res.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "text/html") {
		return nil
	}
	raw, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		return err
	}
	body, err := decodeBody(res.Header.Get("Content-Encoding"), raw)
	if errors.Is(err, errUnknownEncoding) {
		// Return the untouched body rather than corrupt it.
		res.Body = io.NopCloser(bytes.NewReader(raw))
		res.ContentLength = int64(len(raw))
		return nil
	}
	if err != nil {
		return fmt.Errorf("embed server: decode index: %w", err)
	}

	out := gatecore.InjectConfigScript(body, ConfigScriptTag)
	res.Body = io.NopCloser(bytes.NewReader(out))
	res.ContentLength = int64(len(out))
	res.Header.Set("Content-Length", strconv.Itoa(len(out)))
	res.Header.Del("Content-Encoding")
	res.Header.Del("ETag")
	res.Header.Del("Content-MD5")
	return nil
}

var errUnknownEncoding = errors.New("unknown content encoding")

func decodeBody(encoding string, raw []byte) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "identity":
		return raw, nil
	case "gzip", "x-gzip":
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(zr)
	case "deflate":
		return readDeflate(raw)
	default:
		return nil, errUnknownEncoding
	}
}

// readDeflate accepts zlib-wrapped and raw deflate; servers send both.
func readDeflate(raw []byte) ([]byte, error) {
	if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
		return io.ReadAll(zr)
	}
	return io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
}
