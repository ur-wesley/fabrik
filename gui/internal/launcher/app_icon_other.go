//go:build !windows

package launcher

func extractPlatformIconDataURL(_ string, _ bool) string {
	return ""
}
