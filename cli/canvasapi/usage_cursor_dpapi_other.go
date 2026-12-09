//go:build !windows

package canvasapi

func readCursorDPAPIAccessTokenFile(_ string) (string, bool) {
	return "", false
}

func readCursorDPAPITokensFile(_ string) (accessToken, refreshToken string, ok bool) {
	return "", "", false
}
