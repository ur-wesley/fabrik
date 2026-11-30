package desktop

import "github.com/ur-wesley/fabrik/gui/internal/launcher"

// ValidateExternalURL validates that rawURL uses an allowlisted external scheme.
func ValidateExternalURL(rawURL string) (string, error) {
	return launcher.ValidateExternalURL(rawURL)
}

// OpenExternalURL validates and opens an http(s) or mailto URL using browserOpen or OS fallback.
func OpenExternalURL(rawURL string, browserOpen func(string) error) error {
	return launcher.OpenURL(rawURL, browserOpen)
}
