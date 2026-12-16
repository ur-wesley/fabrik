package remoteserver_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

const fixtureFingerprint = "3fa85f64e5717ce2ad7f7a1c0f2ba54a3e2c7f5d6b4e3a2c1d0f9e8d7c6b5a40"

type pairingCodeProofVector struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	Fingerprint string `json:"fingerprint"`
	Proof       string `json:"proof"`
}

type pairingSASVector struct {
	Name           string `json:"name"`
	ClientNonceHex string `json:"client_nonce_hex"`
	ServerNonceHex string `json:"server_nonce_hex"`
	Fingerprint    string `json:"fingerprint"`
	SAS            string `json:"sas"`
}

type pairLinkParsed struct {
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint"`
	Code        string `json:"code"`
}

type pairingLinkVector struct {
	Name        string         `json:"name"`
	WSSURL      string         `json:"wss_url"`
	Fingerprint string         `json:"fingerprint"`
	Code        string         `json:"code"`
	Link        string         `json:"link"`
	Parsed      pairLinkParsed `json:"parsed"`
}

type pairingFixture struct {
	ProtocolVersion int                      `json:"protocol_version"`
	CodeProof       []pairingCodeProofVector `json:"code_proof"`
	SAS             []pairingSASVector       `json:"sas"`
	PairLinks       []pairingLinkVector      `json:"pair_links"`
}

func buildPairingFixture(t *testing.T) pairingFixture {
	t.Helper()
	const code = "fbk-aaaaaaaaaaaaaaaaaaaaaaaaaa"
	const code2 = "fbk-bbbbbbbbbbbbbbbbbbbbbbbbbb"
	fixture := pairingFixture{
		ProtocolVersion: remoteserver.ProtocolVersion,
		CodeProof: []pairingCodeProofVector{
			{
				Name:        "canonical",
				Code:        code,
				Fingerprint: fixtureFingerprint,
				Proof:       remoteserver.CodeProof(code, fixtureFingerprint),
			},
			{
				Name:        "mixed_case_and_whitespace_code",
				Code:        "  FBK-AAAAAAAAAAAAAAAAAAAAAAAAAA  ",
				Fingerprint: fixtureFingerprint,
				Proof:       remoteserver.CodeProof("  FBK-AAAAAAAAAAAAAAAAAAAAAAAAAA  ", fixtureFingerprint),
			},
			{
				Name:        "second_code",
				Code:        code2,
				Fingerprint: fixtureFingerprint,
				Proof:       remoteserver.CodeProof(code2, fixtureFingerprint),
			},
		},
		SAS: []pairingSASVector{
			{
				Name:           "fixed_nonces",
				ClientNonceHex: "000102030405060708090a0b0c0d0e0f",
				ServerNonceHex: "101112131415161718191a1b1c1d1e1f",
				Fingerprint:    fixtureFingerprint,
				SAS:            sasFromHex(t, "000102030405060708090a0b0c0d0e0f", "101112131415161718191a1b1c1d1e1f", fixtureFingerprint),
			},
			{
				Name:           "second_nonces",
				ClientNonceHex: "f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff",
				ServerNonceHex: "e0e1e2e3e4e5e6e7e8e9eaebecedeeef",
				Fingerprint:    fixtureFingerprint,
				SAS:            sasFromHex(t, "f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff", "e0e1e2e3e4e5e6e7e8e9eaebecedeeef", fixtureFingerprint),
			},
		},
	}
	links := []struct {
		name   string
		wssURL string
		code   string
	}{
		{"ipv4_wss", "wss://100.64.0.7:7420", code},
		{"hostname_wss", "wss://fabrik.example:7420", code2},
	}
	for _, l := range links {
		link := remoteserver.BuildPairLink(l.wssURL, fixtureFingerprint, l.code)
		parsed, err := remoteclient.ParsePairLink(link)
		if err != nil {
			t.Fatalf("ParsePairLink(%q): %v", link, err)
		}
		fixture.PairLinks = append(fixture.PairLinks, pairingLinkVector{
			Name:        l.name,
			WSSURL:      l.wssURL,
			Fingerprint: fixtureFingerprint,
			Code:        l.code,
			Link:        link,
			Parsed: pairLinkParsed{
				URL:         parsed.URL,
				Fingerprint: parsed.Fingerprint,
				Code:        parsed.Code,
			},
		})
	}
	return fixture
}

func sasFromHex(t *testing.T, clientHex, serverHex, fingerprint string) string {
	t.Helper()
	client, err := hex.DecodeString(clientHex)
	if err != nil {
		t.Fatal(err)
	}
	server, err := hex.DecodeString(serverHex)
	if err != nil {
		t.Fatal(err)
	}
	return remoteserver.SAS(client, server, fingerprint)
}

type discoveryFixture struct {
	ProtocolVersion int                         `json:"protocol_version"`
	Magic           string                      `json:"magic"`
	NonceLength     int                         `json:"nonce_length"`
	NonceHex        string                      `json:"nonce_hex"`
	ProbeLength     int                         `json:"probe_length"`
	ProbeHex        string                      `json:"probe_hex"`
	ProbeBase64     string                      `json:"probe_base64"`
	Reply           remoteserver.DiscoveryReply `json:"reply"`
}

func buildDiscoveryFixture() discoveryFixture {
	var nonce [16]byte
	for i := range nonce {
		nonce[i] = byte(i)
	}
	nonceHex := hex.EncodeToString(nonce[:])
	probe := remoteserver.EncodeProbe(nonce)
	return discoveryFixture{
		ProtocolVersion: remoteserver.ProtocolVersion,
		Magic:           "FBKD1",
		NonceLength:     len(nonce),
		NonceHex:        nonceHex,
		ProbeLength:     len(probe),
		ProbeHex:        hex.EncodeToString(probe),
		ProbeBase64:     base64.StdEncoding.EncodeToString(probe),
		Reply: remoteserver.DiscoveryReply{
			V:           1,
			ServerID:    "srv-7f3a2c1d",
			Name:        "Studio Mac",
			Host:        "100.64.0.7",
			Port:        7420,
			Fingerprint: fixtureFingerprint,
			AppVersion:  "2.4.0",
			Nonce:       nonceHex,
			Approval:    true,
		},
	}
}

type protocolFramesFixture struct {
	ProtocolVersion int `json:"protocol_version"`
	Frames          struct {
		MobileHello remoteserver.Hello           `json:"mobile_hello"`
		ServerHello remoteserver.Hello           `json:"server_hello"`
		Call        remoteserver.Call            `json:"call"`
		ResultOK    remoteserver.Result          `json:"result_ok"`
		ResultError remoteserver.Result          `json:"result_error"`
		Cancel      remoteserver.Cancel          `json:"cancel"`
		Event       remoteserver.EventFrame      `json:"event"`
		Resync      remoteserver.Resync          `json:"resync"`
		Bye         remoteserver.Bye             `json:"bye"`
		Permissions remoteserver.PermissionsView `json:"permissions"`
	} `json:"frames"`
}

func buildProtocolFramesFixture(t *testing.T) protocolFramesFixture {
	t.Helper()
	perms, err := remoteserver.PresetPermissions("full")
	if err != nil {
		t.Fatalf("PresetPermissions(full): %v", err)
	}
	var doc protocolFramesFixture
	doc.ProtocolVersion = remoteserver.ProtocolVersion
	doc.Frames.MobileHello = remoteserver.Hello{
		Type:       remoteserver.FrameHello,
		Protocol:   remoteserver.ProtocolVersion,
		AppVersion: "1.4.0",
		ClientKind: remoteserver.ClientKindMobile,
	}
	doc.Frames.ServerHello = remoteserver.Hello{
		Type:       remoteserver.FrameHello,
		Protocol:   remoteserver.ProtocolVersion,
		AppVersion: "2.4.0",
		ServerID:   "srv-7f3a2c1d",
		BootID:     "0123456789abcdef0123456789abcdef",
	}
	doc.Frames.Call = remoteserver.Call{
		Type:   remoteserver.FrameCall,
		ID:     "c-1",
		Method: "ChatService.ListProjectSessions",
		Args:   []json.RawMessage{json.RawMessage(`"/home/user/fabrik"`)},
	}
	doc.Frames.ResultOK = remoteserver.Result{
		Type:  remoteserver.FrameResult,
		ID:    "c-1",
		OK:    true,
		Value: json.RawMessage(`{"sessions":[]}`),
	}
	doc.Frames.ResultError = remoteserver.Result{
		Type:  remoteserver.FrameResult,
		ID:    "c-2",
		OK:    false,
		Error: "permission_denied: capability chat",
	}
	doc.Frames.Cancel = remoteserver.Cancel{Type: remoteserver.FrameCancel, ID: "c-1"}
	doc.Frames.Event = remoteserver.EventFrame{
		Type: remoteserver.FrameEvent,
		Seq:  42,
		Name: "canvas-chat-patch",
		Data: json.RawMessage(`{"session_id":"sess-1","turn_id":"turn-1"}`),
	}
	doc.Frames.Resync = remoteserver.Resync{Type: remoteserver.FrameResync, LastSeq: 100}
	doc.Frames.Bye = remoteserver.Bye{
		Type:       remoteserver.FrameBye,
		Reason:     remoteserver.ByeVersionMismatch,
		AppVersion: "2.4.0",
	}
	doc.Frames.Permissions = remoteserver.PermissionsView{
		Permissions: perms,
		Roots:       []string{"/home/user/fabrik", "/home/user/work"},
		Terminal:    true,
		PortForward: true,
		DeviceID:    "device-1",
		DeviceName:  "Pixel 9",
	}
	return doc
}

type pakeHeadlessPairReply struct {
	RequestID          string `json:"request_id"`
	ServerNonce        string `json:"server_nonce"`
	ShortCodeAvailable bool   `json:"short_code_available"`
	CodeLogged         bool   `json:"code_logged"`
}

type pakeFixture struct {
	ProtocolVersion          int                   `json:"protocol_version"`
	ShortCode                string                `json:"short_code"`
	NormalizedCode           string                `json:"normalized_code"`
	Fingerprint              string                `json:"fingerprint"`
	ClientScalarHex          string                `json:"client_scalar_hex"`
	ServerScalarHex          string                `json:"server_scalar_hex"`
	MUncompressed            string                `json:"m_uncompressed"`
	NUncompressed            string                `json:"n_uncompressed"`
	WHex                     string                `json:"w_hex"`
	ClientShare              string                `json:"client_share"`
	ServerShare              string                `json:"server_share"`
	SharedPoint              string                `json:"shared_point"`
	TTHash                   string                `json:"tt_hash"`
	ClientConfirm            string                `json:"client_confirm"`
	ServerConfirm            string                `json:"server_confirm"`
	HeadlessPairRequestReply pakeHeadlessPairReply `json:"headless_pair_request_reply"`
}

func buildPakeFixture(t *testing.T) pakeFixture {
	t.Helper()
	const shortCode = "739-418"
	const clientScalarHex = "1111111111111111111111111111111111111111111111111111111111111111"
	const serverScalarHex = "2222222222222222222222222222222222222222222222222222222222222222"
	x, ok := new(big.Int).SetString(clientScalarHex, 16)
	if !ok {
		t.Fatal("parse client scalar")
	}
	y, ok := new(big.Int).SetString(serverScalarHex, 16)
	if !ok {
		t.Fatal("parse server scalar")
	}
	norm, err := remoteserver.NormalizeShortCode(shortCode)
	if err != nil {
		t.Fatal(err)
	}
	w, err := remoteserver.Spake2DeriveW(shortCode, fixtureFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	clientState, err := remoteserver.Spake2ClientStart(shortCode, fixtureFingerprint, x)
	if err != nil {
		t.Fatal(err)
	}
	serverState, err := remoteserver.Spake2ServerExchange(shortCode, fixtureFingerprint, clientState.ClientShare, y)
	if err != nil {
		t.Fatal(err)
	}
	clientResult, err := remoteserver.Spake2ClientFinish(clientState, serverState.ServerShare)
	if err != nil {
		t.Fatal(err)
	}
	return pakeFixture{
		ProtocolVersion: remoteserver.ProtocolVersion,
		ShortCode:       shortCode,
		NormalizedCode:  norm,
		Fingerprint:     fixtureFingerprint,
		ClientScalarHex: clientScalarHex,
		ServerScalarHex: serverScalarHex,
		MUncompressed:   hex.EncodeToString(remoteserver.Spake2MUncompressed()),
		NUncompressed:   hex.EncodeToString(remoteserver.Spake2NUncompressed()),
		WHex:            hex.EncodeToString(w),
		ClientShare:     hex.EncodeToString(clientState.ClientShare),
		ServerShare:     hex.EncodeToString(serverState.ServerShare),
		SharedPoint:     hex.EncodeToString(clientResult.SharedPoint),
		TTHash:          hex.EncodeToString(clientResult.TTHash),
		ClientConfirm:   hex.EncodeToString(clientResult.ClientConfirm),
		ServerConfirm:   hex.EncodeToString(clientResult.ServerConfirm),
		HeadlessPairRequestReply: pakeHeadlessPairReply{
			RequestID:          "00112233445566778899aabbccddeeff",
			ServerNonce:        "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
			ShortCodeAvailable: true,
			CodeLogged:         true,
		},
	}
}

func fixturePath(t *testing.T, name string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "test-fixtures", "remote-v1", name)
}

func compactFixtureJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatalf("compact fixture JSON: %v", err)
	}
	return buf.String()
}

func TestContractFixturesMatchGoImplementation(t *testing.T) {
	pairingRaw, err := os.ReadFile(fixturePath(t, "pairing.json"))
	if err != nil {
		t.Fatalf("read pairing.json: %v", err)
	}
	assertFixtureMatches(t, "pairing.json", pairingRaw, buildPairingFixture(t))

	discoveryRaw, err := os.ReadFile(fixturePath(t, "discovery.json"))
	if err != nil {
		t.Fatalf("read discovery.json: %v", err)
	}
	assertFixtureMatches(t, "discovery.json", discoveryRaw, buildDiscoveryFixture())

	// Verify the discovery probe bytes decode back to EncodeProbe's output and reply nonce.
	var disc discoveryFixture
	if err := json.Unmarshal(discoveryRaw, &disc); err != nil {
		t.Fatalf("decode discovery.json: %v", err)
	}
	nonceBytes, err := hex.DecodeString(disc.NonceHex)
	if err != nil || len(nonceBytes) != 16 {
		t.Fatalf("discovery nonce = %q: %v", disc.NonceHex, err)
	}
	var nonce [16]byte
	copy(nonce[:], nonceBytes)
	probe := remoteserver.EncodeProbe(nonce)
	if got := hex.EncodeToString(probe); got != disc.ProbeHex {
		t.Fatalf("discovery probe_hex drifted from EncodeProbe")
	}
	if got := base64.StdEncoding.EncodeToString(probe); got != disc.ProbeBase64 {
		t.Fatalf("discovery probe_base64 drifted from EncodeProbe")
	}
	if string(probe[:len(disc.Magic)]) != disc.Magic || len(probe) != disc.ProbeLength {
		t.Fatalf("discovery probe magic/length = %q/%d, want %q/%d", probe[:5], len(probe), disc.Magic, disc.ProbeLength)
	}

	framesRaw, err := os.ReadFile(fixturePath(t, "protocol_frames.json"))
	if err != nil {
		t.Fatalf("read protocol_frames.json: %v", err)
	}
	assertFixtureMatches(t, "protocol_frames.json", framesRaw, buildProtocolFramesFixture(t))

	pakeRaw, err := os.ReadFile(fixturePath(t, "pake-v1.json"))
	if err != nil {
		t.Fatalf("read pake-v1.json: %v", err)
	}
	assertFixtureMatches(t, "pake-v1.json", pakeRaw, buildPakeFixture(t))
	var pakeDoc pakeFixture
	if err := json.Unmarshal(pakeRaw, &pakeDoc); err != nil {
		t.Fatalf("decode pake-v1.json: %v", err)
	}
	if pakeDoc.NormalizedCode != "739418" || !pakeDoc.HeadlessPairRequestReply.ShortCodeAvailable ||
		!pakeDoc.HeadlessPairRequestReply.CodeLogged {
		t.Fatalf("pake-v1.json headless sample or normalized code drifted: %+v", pakeDoc)
	}

	// The protocol fixture's mobile hello must carry client_kind; the server hello must not.
	var frames protocolFramesFixture
	if err := json.Unmarshal(framesRaw, &frames); err != nil {
		t.Fatalf("decode protocol_frames.json: %v", err)
	}
	if frames.Frames.MobileHello.ClientKind != remoteserver.ClientKindMobile ||
		frames.Frames.ServerHello.ClientKind != "" {
		t.Fatalf("mobile/server hello client_kind = %q/%q",
			frames.Frames.MobileHello.ClientKind, frames.Frames.ServerHello.ClientKind)
	}
}

func marshalFixtureJSON(v any, pretty bool) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if pretty {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func assertFixtureMatches(t *testing.T, name string, raw []byte, expected any) {
	t.Helper()
	want, err := marshalFixtureJSON(expected, false)
	if err != nil {
		t.Fatalf("marshal expected %s: %v", name, err)
	}
	gotCompact := compactFixtureJSON(t, raw)
	wantCompact := compactFixtureJSON(t, want)
	if gotCompact != wantCompact {
		t.Fatalf("%s drifted from Go implementation:\nfixture: %s\nGo:      %s", name, gotCompact, wantCompact)
	}
}
