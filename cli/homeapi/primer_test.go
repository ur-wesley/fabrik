package homeapi

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPrimerMentionsTools(t *testing.T) {
	p := Primer()
	for _, want := range []string{"fabrik_api", "fabrik_exec", "Apply", "no repo"} {
		if !strings.Contains(p, want) {
			t.Errorf("Primer() missing %q", want)
		}
	}
	if n := utf8.RuneCountInString(p); n > 1200 {
		t.Errorf("Primer() is %d chars, want <= 1200", n)
	}
}
