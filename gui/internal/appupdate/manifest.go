package appupdate

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// Manifest asset names. Keep in sync with scripts/make-update-manifest.mjs.
const (
	manifestAssetName    = "gui-update.json"
	manifestSigAssetName = "gui-update.json.sig"
	// feedEnv overrides the manifest and asset base URL. LOCAL E2E ONLY: the
	// manifest signature is still checked against the embedded keys, so a feed
	// cannot inject code, but it must never be set for a real install.
	feedEnv = "FABRIK_UPDATE_FEED"

	maxManifestBytes = 1 << 20
	manifestTimeout  = 30 * time.Second
)

// Sentinel errors for the manifest and update flow. Use errors.Is.
var (
	// ErrNoTrustedKeys means no ed25519 public key is available to verify a manifest.
	ErrNoTrustedKeys = errors.New("appupdate: no update signing key embedded")
	// ErrBadSignature means the manifest signature does not verify against any trusted key.
	ErrBadSignature = errors.New("appupdate: update manifest signature is invalid")
	// ErrVersionMismatch means the signed manifest version differs from the release tag.
	ErrVersionMismatch = errors.New("appupdate: update manifest version does not match release")
	// ErrPlatformMissing means the manifest has no (complete) entry for the platform.
	ErrPlatformMissing = errors.New("appupdate: update manifest has no entry for this platform")
	// ErrNoManifest means the release predates the signed manifest.
	ErrNoManifest = errors.New("appupdate: release has no update manifest")
	// ErrAssetMissing means the release lacks an asset named by the manifest.
	ErrAssetMissing = errors.New("appupdate: release is missing an asset listed in the update manifest")
)

// Manifest is the signed gui-update.json published with each release.
type Manifest struct {
	Version   string                   `json:"version"`
	PubDate   string                   `json:"pub_date"`
	NotesURL  string                   `json:"notes_url"`
	Platforms map[string]PlatformAsset `json:"platforms"`
	CLI       map[string]CLIAsset      `json:"cli"`
}

// PlatformAsset describes the GUI installer for one platform key (e.g. windows-amd64).
type PlatformAsset struct {
	Asset  string `json:"asset"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Kind   string `json:"kind"`
}

// CLIAsset describes the GUI-managed CLI binary for one platform key.
type CLIAsset struct {
	Asset  string `json:"asset"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// PlatformFor returns the GUI asset for a platform key such as "windows-amd64".
// Entries with an unsafe asset name or missing hash/size are rejected.
func (m *Manifest) PlatformFor(key string) (PlatformAsset, error) {
	p, ok := m.Platforms[key]
	if !ok || p.Asset == "" {
		return PlatformAsset{}, fmt.Errorf("%w: %s", ErrPlatformMissing, key)
	}
	if filepath.Base(p.Asset) != p.Asset || p.Asset == "." || p.Asset == ".." {
		return PlatformAsset{}, fmt.Errorf("%w: %s has unsafe asset name %q", ErrPlatformMissing, key, p.Asset)
	}
	if p.SHA256 == "" || p.Size <= 0 {
		return PlatformAsset{}, fmt.Errorf("%w: %s has an incomplete entry", ErrPlatformMissing, key)
	}
	return p, nil
}

// VerifyManifest checks the signature over the exact raw bytes against ANY key in
// keys, then parses the manifest and requires its version to equal expectedVersion
// (a "v" prefix is ignored on both sides).
func VerifyManifest(raw, sigB64 []byte, keys []ed25519.PublicKey, expectedVersion string) (*Manifest, error) {
	if len(keys) == 0 {
		return nil, ErrNoTrustedKeys
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: malformed signature encoding", ErrBadSignature)
	}
	signed := false
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, raw, sig) {
			signed = true
			break
		}
	}
	if !signed {
		return nil, ErrBadSignature
	}

	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("appupdate: parse update manifest: %w", err)
	}
	want := strings.TrimPrefix(strings.TrimSpace(expectedVersion), "v")
	if m.Version != want {
		return nil, fmt.Errorf("%w: manifest is %q, release is %q", ErrVersionMismatch, m.Version, want)
	}
	return &m, nil
}

// FetchManifest downloads gui-update.json and its .sig for rel, then verifies them.
// Without a trusted key it returns ErrNoTrustedKeys before touching the network.
func FetchManifest(ctx context.Context, rel canvasapi.FabrikRelease, opts Options) (*Manifest, error) {
	keys, err := opts.trustedKeys()
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return nil, ErrNoTrustedKeys
	}
	manifestURL, sigURL, ok := manifestURLs(rel, opts)
	if !ok {
		return nil, ErrNoManifest
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: manifestTimeout}
	}
	raw, err := fetchLimited(ctx, client, manifestURL, maxManifestBytes)
	if err != nil {
		return nil, err
	}
	sig, err := fetchLimited(ctx, client, sigURL, maxManifestBytes)
	if err != nil {
		return nil, err
	}
	return VerifyManifest(raw, sig, keys, rel.Tag)
}

// manifestURLs resolves the manifest and signature URLs from the release assets,
// or from the FABRIK_UPDATE_FEED base URL when set (local e2e only).
func manifestURLs(rel canvasapi.FabrikRelease, opts Options) (string, string, bool) {
	if feed := feedBase(opts); feed != "" {
		return feed + "/" + manifestAssetName, feed + "/" + manifestSigAssetName, true
	}
	m := strings.TrimSpace(rel.Assets[manifestAssetName])
	s := strings.TrimSpace(rel.Assets[manifestSigAssetName])
	if m == "" || s == "" {
		return "", "", false
	}
	return m, s, true
}

// assetURL resolves a release asset download URL, honouring FABRIK_UPDATE_FEED.
func assetURL(rel canvasapi.FabrikRelease, name string, opts Options) (string, bool) {
	if feed := feedBase(opts); feed != "" {
		return feed + "/" + name, true
	}
	u := strings.TrimSpace(rel.Assets[name])
	return u, u != ""
}

func feedBase(opts Options) string {
	return strings.TrimRight(strings.TrimSpace(opts.getenv(feedEnv)), "/")
}

// fetchLimited GETs url and fails if the body exceeds limit bytes.
func fetchLimited(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("appupdate: build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("appupdate: fetch %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("appupdate: fetch %s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("appupdate: read %s: %w", url, err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("appupdate: %s exceeds %d bytes", url, limit)
	}
	return body, nil
}
