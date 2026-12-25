package embedserver

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

// InnerMiddleware rejects every request that does not carry the per-process
// inner header. It is installed as Wails' AssetOptions.Middleware, which wraps
// the whole asset chain, including /wails/runtime.
func InnerMiddleware(headerName, token string) func(http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := r.Header.Get(headerName)
			sum := sha256.Sum256([]byte(got))
			if headerName == "" || token == "" || got == "" || subtle.ConstantTimeCompare(sum[:], want[:]) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
