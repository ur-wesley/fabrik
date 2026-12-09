package workspace

import "testing"

// TestCloneHostStripsPortAndUserInfo: the hint in a failed clone names the host to fix, so it must not carry user
// info or a port.
func TestCloneHostStripsPortAndUserInfo(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://example.com/a/b.git", "example.com"},
		{"https://user@example.com:8443/x", "example.com"},
		{"ssh://git@host.example:2222/org/r.git", "host.example"},
		{"git@github.com:org/r.git", "github.com"},
		{"github.com:org/r.git", "github.com"},
		{"https://example.com/r.git?ref=main", "example.com"},
	}
	for _, tc := range cases {
		if got := CloneHost(tc.url); got != tc.want {
			t.Errorf("CloneHost(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}

// TestCloneHostBracketedIPv6: an IPv6 literal keeps its colons inside brackets, so cutting at the first colon
// returns a truncated fragment. The port separator is the colon after the closing bracket.
func TestCloneHostBracketedIPv6(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"ssh://git@[::1]:2222/org/repo.git", "::1"},
		{"https://[2001:db8::1]:8443/r.git", "2001:db8::1"},
		{"https://[2001:db8::1]/r.git", "2001:db8::1"},
		{"ssh://[::1]/r.git", "::1"},
		{"git@[2001:db8::1]:org/r.git", "2001:db8::1"},
		// A bracketed authority without a closing bracket is not a host.
		{"https://[2001:db8::1/r.git", ""},
	}
	for _, tc := range cases {
		if got := CloneHost(tc.url); got != tc.want {
			t.Errorf("CloneHost(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}

// TestValidateCloneURLAcceptsBracketedIPv6: a bracketed host is a valid https/ssh source, while the loopback and
// dash guards still apply.
func TestValidateCloneURLAcceptsBracketedIPv6(t *testing.T) {
	for _, url := range []string{
		"ssh://git@[::1]:2222/org/repo.git",
		"https://[2001:db8::1]:8443/r.git",
	} {
		if err := ValidateCloneURL(url); err != nil {
			t.Errorf("ValidateCloneURL(%q) = %v, want accepted", url, err)
		}
	}
	if err := ValidateCloneURL("https://[-h::1]:8443/r.git"); err == nil {
		t.Error("ValidateCloneURL accepted a bracketed host starting with '-'")
	}
}
