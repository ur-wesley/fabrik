//go:build !windows

package canvasapi

func readCursorDPAPIAccessTokenFile(_ string) (string, bool) {
	return "", false
}
