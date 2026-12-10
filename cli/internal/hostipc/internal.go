package hostipc

import (
	"errors"
	"io"
	"net/http"
)

func errInvalidDescriptor() error {
	return errors.New("hostipc: invalid host descriptor")
}

func closeBody(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_ = resp.Body.Close() //nolint:errcheck // best-effort close; the caller owns the result.
}

func readAll(resp *http.Response) ([]byte, error) {
	if resp.Body == nil {
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
