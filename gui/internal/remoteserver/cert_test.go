package remoteserver

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoadOrCreateCertStable(t *testing.T) {
	dir := t.TempDir()
	hosts := []string{"100.101.102.103", "fabrik.example.ts.net"}

	cert1, fp1, err := LoadOrCreateCert(dir, hosts)
	if err != nil {
		t.Fatalf("first LoadOrCreateCert: %v", err)
	}
	cert2, fp2, err := LoadOrCreateCert(dir, hosts)
	if err != nil {
		t.Fatalf("second LoadOrCreateCert: %v", err)
	}
	if fp1 != fp2 {
		t.Fatalf("fingerprint changed across loads: %s vs %s", fp1, fp2)
	}
	if len(cert1.Certificate) == 0 || len(cert2.Certificate) == 0 {
		t.Fatal("empty certificate chain")
	}
	if Fingerprint(cert2.Certificate[0]) != fp2 {
		t.Fatal("returned fingerprint does not match leaf DER")
	}

	if runtime.GOOS != "windows" {
		for _, name := range []string{"cert.pem", "key.pem"} {
			info, err := os.Stat(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("stat %s: %v", name, err)
			}
			if mode := info.Mode().Perm(); mode != 0o600 {
				t.Errorf("%s mode = %o, want 600", name, mode)
			}
		}
	}
}

func TestLoadOrCreateCertSANsAndProperties(t *testing.T) {
	dir := t.TempDir()
	_, _, err := LoadOrCreateCert(dir, []string{"100.101.102.103", "fabrik.example.ts.net"})
	if err != nil {
		t.Fatalf("LoadOrCreateCert: %v", err)
	}
	pemBytes, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		t.Fatalf("read cert.pem: %v", err)
	}
	leaf := parseFirstCertPEM(t, pemBytes)

	if leaf.Subject.CommonName != "fabrik-server" {
		t.Errorf("CN = %q", leaf.Subject.CommonName)
	}
	if !hasIPSAN(leaf, "100.101.102.103") {
		t.Errorf("missing IP SAN 100.101.102.103: %v", leaf.IPAddresses)
	}
	if !hasDNSSAN(leaf, "fabrik.example.ts.net") || !hasDNSSAN(leaf, "localhost") {
		t.Errorf("missing DNS SANs: %v", leaf.DNSNames)
	}
	if leaf.KeyUsage != x509.KeyUsageDigitalSignature {
		t.Errorf("KeyUsage = %v, want DigitalSignature", leaf.KeyUsage)
	}
	if len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth {
		t.Errorf("ExtKeyUsage = %v, want ServerAuth", leaf.ExtKeyUsage)
	}
	if leaf.PublicKeyAlgorithm != x509.ECDSA {
		t.Errorf("public key algorithm = %v, want ECDSA", leaf.PublicKeyAlgorithm)
	}
	if span := leaf.NotAfter.Sub(leaf.NotBefore); span < 9*365*24*time.Hour || span > 11*365*24*time.Hour {
		t.Errorf("validity span = %v, want about 10 years", span)
	}
	if leaf.SerialNumber.BitLen() < 120 {
		t.Errorf("serial looks too small: %d bits", leaf.SerialNumber.BitLen())
	}
}

func TestRotateCertChangesFingerprint(t *testing.T) {
	dir := t.TempDir()
	hosts := []string{"100.101.102.103"}
	_, fp1, err := LoadOrCreateCert(dir, hosts)
	if err != nil {
		t.Fatalf("LoadOrCreateCert: %v", err)
	}
	fp2, err := RotateCert(dir, hosts)
	if err != nil {
		t.Fatalf("RotateCert: %v", err)
	}
	if fp2 == fp1 {
		t.Fatal("RotateCert did not change the fingerprint")
	}
	_, fp3, err := LoadOrCreateCert(dir, hosts)
	if err != nil {
		t.Fatalf("LoadOrCreateCert after rotate: %v", err)
	}
	if fp3 != fp2 {
		t.Fatal("LoadOrCreateCert after rotate did not load the rotated cert")
	}
}

func TestFingerprintFormat(t *testing.T) {
	fp := Fingerprint([]byte("der-bytes"))
	if len(fp) != 64 {
		t.Fatalf("fingerprint length = %d, want 64", len(fp))
	}
	if strings.ToLower(fp) != fp {
		t.Fatalf("fingerprint not lowercase: %s", fp)
	}
}

func TestServerTLSMin13(t *testing.T) {
	cert, _, err := LoadOrCreateCert(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("LoadOrCreateCert: %v", err)
	}
	cfg := ServerTLSConfig(cert)
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Fatalf("server MinVersion = %x, want TLS 1.3", cfg.MinVersion)
	}
	if len(cfg.Certificates) != 1 {
		t.Fatalf("server certificates = %d, want 1", len(cfg.Certificates))
	}
}

func TestPinnedClientTLS(t *testing.T) {
	cert, fp, err := LoadOrCreateCert(t.TempDir(), []string{"127.0.0.1"})
	if err != nil {
		t.Fatalf("LoadOrCreateCert: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = ServerTLSConfig(cert)
	srv.StartTLS()
	defer srv.Close()

	doGet := func(pin string) error {
		client := &http.Client{
			Timeout:   5 * time.Second,
			Transport: &http.Transport{TLSClientConfig: PinnedClientTLSConfig(pin)},
		}
		defer client.CloseIdleConnections()
		resp, err := client.Get(srv.URL)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}

	if err := doGet(fp); err != nil {
		t.Fatalf("correct pin failed: %v", err)
	}
	if err := doGet(strings.ToUpper(fp)); err != nil {
		t.Fatalf("uppercase pin failed: %v", err)
	}

	wrong := strings.Repeat("0", 64)
	err = doGet(wrong)
	if err == nil {
		t.Fatal("wrong pin succeeded")
	}
	if !errors.Is(err, ErrPinMismatch) {
		t.Fatalf("wrong pin error = %v, want ErrPinMismatch", err)
	}
}

func parseFirstCertPEM(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("no PEM block in cert.pem")
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	return c
}

func hasIPSAN(c *x509.Certificate, ip string) bool {
	for _, got := range c.IPAddresses {
		if got.String() == ip {
			return true
		}
	}
	return false
}

func hasDNSSAN(c *x509.Certificate, name string) bool {
	for _, got := range c.DNSNames {
		if got == name {
			return true
		}
	}
	return false
}

func TestLoadOrCreateCertIncomplete(t *testing.T) {
	for _, missing := range []string{"key.pem", "cert.pem"} {
		t.Run("missing_"+missing, func(t *testing.T) {
			dir := t.TempDir()
			if _, _, err := LoadOrCreateCert(dir, nil); err != nil {
				t.Fatalf("initial LoadOrCreateCert: %v", err)
			}
			if err := os.Remove(filepath.Join(dir, missing)); err != nil {
				t.Fatalf("remove %s: %v", missing, err)
			}
			_, _, err := LoadOrCreateCert(dir, nil)
			if !errors.Is(err, ErrCertIncomplete) {
				t.Fatalf("error = %v, want ErrCertIncomplete", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, missing)); !os.IsNotExist(statErr) {
				t.Fatalf("%s was regenerated silently", missing)
			}
		})
	}
}

func TestLoadOrCreateCertUnparseableDoesNotRegenerate(t *testing.T) {
	dir := t.TempDir()
	_, fp, err := LoadOrCreateCert(dir, nil)
	if err != nil {
		t.Fatalf("initial LoadOrCreateCert: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "key.pem"), []byte("garbage"), 0o600); err != nil {
		t.Fatalf("corrupt key.pem: %v", err)
	}
	_, _, err = LoadOrCreateCert(dir, nil)
	if err == nil {
		t.Fatal("LoadOrCreateCert accepted an unparseable key pair")
	}
	certPEM, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
	if err != nil {
		t.Fatalf("read cert.pem: %v", err)
	}
	if Fingerprint(parseFirstCertPEM(t, certPEM).Raw) != fp {
		t.Fatal("cert.pem was regenerated over an unparseable pair")
	}
}

func TestRotateCertTightensLooseKeyMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file mode bits are not meaningful on Windows")
	}
	dir := t.TempDir()
	if _, _, err := LoadOrCreateCert(dir, nil); err != nil {
		t.Fatalf("LoadOrCreateCert: %v", err)
	}
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	if _, err := RotateCert(dir, nil); err != nil {
		t.Fatalf("RotateCert: %v", err)
	}
	for _, name := range []string{"cert.pem", "key.pem"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("%s mode = %o, want 600", name, mode)
		}
	}
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	if len(leftovers) != 0 {
		t.Errorf("temp files left behind: %v", leftovers)
	}
}
