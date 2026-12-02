package remoteserver

import (
	"regexp"
	"strings"
	"testing"
)

// seqNonce returns the 32 bytes start, start+1, ..., start+31.
func seqNonce(start byte) []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func TestSASDeterministicAndFormat(t *testing.T) {
	client, server := seqNonce(0x00), seqNonce(0x20)
	fp := strings.Repeat("ab", 32)

	got := SAS(client, server, fp)
	if got != "122 383" {
		t.Fatalf("SAS = %q, want %q", got, "122 383")
	}
	if again := SAS(client, server, fp); again != got {
		t.Fatalf("SAS not deterministic: %q then %q", got, again)
	}
	if !regexp.MustCompile(`^\d{3} \d{3}$`).MatchString(got) {
		t.Fatalf("SAS %q is not in the NNN NNN format", got)
	}
}

func TestSASDiffersOnFingerprint(t *testing.T) {
	client, server := seqNonce(0x00), seqNonce(0x20)
	if got := SAS(client, server, strings.Repeat("cd", 32)); got != "727 265" {
		t.Fatalf("SAS with cd fingerprint = %q, want %q", got, "727 265")
	}
	if SAS(client, server, strings.Repeat("ab", 32)) == SAS(client, server, strings.Repeat("cd", 32)) {
		t.Fatal("SAS ignores the fingerprint")
	}
}

func TestSASDiffersOnNonce(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	if SAS(seqNonce(0x00), seqNonce(0x20), fp) == SAS(seqNonce(0x01), seqNonce(0x20), fp) {
		t.Fatal("SAS ignores the client nonce")
	}
	if SAS(seqNonce(0x00), seqNonce(0x20), fp) == SAS(seqNonce(0x00), seqNonce(0x21), fp) {
		t.Fatal("SAS ignores the server nonce")
	}
}
