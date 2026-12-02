package remoteserver

import "testing"

func TestCompatibleVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"2.1.0", "2.1.5", true},
		{"2.1.0", "2.2.0", false},
		{"2.1.0", "3.1.0", false},
		{"2.1", "2.1.0", true},
		{"dev", "dev", true},
		{"dev", "2.1.0", false},
		{"2.1.0", "dev", false},
		{"2.1.0", "", false},
		{"", "", false},
		{"2", "2", false},
	}
	for _, c := range cases {
		if got := CompatibleVersions(c.a, c.b); got != c.want {
			t.Errorf("CompatibleVersions(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
