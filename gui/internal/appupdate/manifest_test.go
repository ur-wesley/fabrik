package appupdate

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return pub, priv
}

func sampleManifest(version string) Manifest {
	return Manifest{
		Version:  version,
		PubDate:  "2026-12-10T12:00:00Z",
		NotesURL: "https://github.com/ur-wesley/fabrik/releases/tag/v" + version,
		Platforms: map[string]PlatformAsset{
			"windows-amd64": {
				Asset:  "fabrik-gui-windows-amd64-installer.exe",
				SHA256: "aa",
				Size:   42,
				Kind:   "nsis",
			},
		},
		CLI: map[string]CLIAsset{},
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return raw
}

func signBase64(priv ed25519.PrivateKey, raw []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw)))
}

func TestVerifyManifest(t *testing.T) {
	pub, priv := newTestKey(t)
	otherPub, _ := newTestKey(t)
	raw := mustMarshal(t, sampleManifest("3.2.0"))
	sig := signBase64(priv, raw)

	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)/2] ^= 0x01

	cases := []struct {
		name    string
		raw     []byte
		sig     []byte
		keys    []ed25519.PublicKey
		version string
		want    error
	}{
		{"valid", raw, sig, []ed25519.PublicKey{pub}, "v3.2.0", nil},
		{"valid_version_without_prefix", raw, sig, []ed25519.PublicKey{pub}, "3.2.0", nil},
		{"valid_with_rotated_key_list", raw, sig, []ed25519.PublicKey{otherPub, pub}, "3.2.0", nil},
		{"tampered_byte", tampered, sig, []ed25519.PublicKey{pub}, "3.2.0", ErrBadSignature},
		{"untrusted_key", raw, sig, []ed25519.PublicKey{otherPub}, "3.2.0", ErrBadSignature},
		{"malformed_signature", raw, []byte("!!not-base64!!"), []ed25519.PublicKey{pub}, "3.2.0", ErrBadSignature},
		{"no_keys", raw, sig, nil, "3.2.0", ErrNoTrustedKeys},
		{"version_is_not_tag", raw, sig, []ed25519.PublicKey{pub}, "v9.9.9", ErrVersionMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := VerifyManifest(tc.raw, tc.sig, tc.keys, tc.version)
			if tc.want == nil {
				require.NoError(t, err)
				assert.Equal(t, "3.2.0", m.Version)
				return
			}
			assert.ErrorIs(t, err, tc.want)
			assert.Nil(t, m)
		})
	}
}

func TestPlatformFor(t *testing.T) {
	m := sampleManifest("3.2.0")
	m.Platforms["linux-amd64"] = PlatformAsset{Asset: "../evil", SHA256: "aa", Size: 1, Kind: "appimage"}
	m.Platforms["darwin-arm64"] = PlatformAsset{Asset: "fabrik-gui-darwin-arm64.app.tar.gz", Kind: "app-tar"}

	cases := []struct {
		name string
		key  string
		want error
	}{
		{"present", "windows-amd64", nil},
		{"absent", "linux-arm64", ErrPlatformMissing},
		{"unsafe_asset_name", "linux-amd64", ErrPlatformMissing},
		{"incomplete_entry", "darwin-arm64", ErrPlatformMissing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := m.PlatformFor(tc.key)
			if tc.want == nil {
				require.NoError(t, err)
				assert.Equal(t, "nsis", p.Kind)
				return
			}
			assert.True(t, errors.Is(err, tc.want), "got %v", err)
		})
	}
}

func TestParsePubkeys(t *testing.T) {
	pub, _ := newTestKey(t)
	good := base64.StdEncoding.EncodeToString(pub)
	short := base64.StdEncoding.EncodeToString(make([]byte, 31))

	cases := []struct {
		name    string
		text    string
		wantLen int
		wantErr bool
	}{
		{"empty", "", 0, false},
		{"comments_and_blanks_only", "# header\n\n   \n# more\n", 0, false},
		{"key_with_comments_and_crlf", "# c\r\n\r\n" + good + "\r\n", 1, false},
		{"invalid_base64", "not base64 !!\n", 0, true},
		{"wrong_length", short + "\n", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			keys, err := parsePubkeys(tc.text)
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Len(t, keys, tc.wantLen)
		})
	}
}

func TestEmbeddedKeysParse(t *testing.T) {
	_, err := embeddedKeys()
	assert.NoError(t, err, "update-pubkeys.txt must always be parseable")
}
