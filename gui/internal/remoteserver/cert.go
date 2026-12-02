package remoteserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ErrPinMismatch is returned when the remote certificate does not match the
// fingerprint that was paired.
var ErrPinMismatch = errors.New("remote certificate does not match the paired fingerprint")

// ErrCertIncomplete is returned when exactly one of cert.pem and key.pem
// exists. The pair is never regenerated silently; the operator must rotate.
var ErrCertIncomplete = errors.New("cert.pem/key.pem incomplete; run `fabrik-server cert rotate`")

const (
	certFileName = "cert.pem"
	keyFileName  = "key.pem"
	certValidity = 10 * 365 * 24 * time.Hour
)

// LoadOrCreateCert loads cert.pem and key.pem from dir, creating a new
// self-signed ECDSA P-256 pair if they are missing. It returns the TLS
// certificate and its fingerprint.
//
// If exactly one of the two files exists, it returns ErrCertIncomplete. If
// both exist but do not parse as a matching pair, it returns that error. In
// neither case is the pair regenerated; only RotateCert does that.
func LoadOrCreateCert(dir string, hosts []string) (tls.Certificate, string, error) {
	certPath := filepath.Join(dir, certFileName)
	keyPath := filepath.Join(dir, keyFileName)

	certExists, err := fileExists(certPath)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	keyExists, err := fileExists(keyPath)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	switch {
	case certExists && keyExists:
		return loadCert(certPath, keyPath)
	case certExists || keyExists:
		return tls.Certificate{}, "", ErrCertIncomplete
	}
	if _, err := createCert(dir, hosts); err != nil {
		return tls.Certificate{}, "", err
	}
	return loadCert(certPath, keyPath)
}

func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, fmt.Errorf("stat %s: %w", filepath.Base(path), err)
}

// RotateCert replaces the certificate in dir with a new one and returns the
// new fingerprint. Existing clients pinned to the old fingerprint will refuse
// to connect until they re-pair.
func RotateCert(dir string, hosts []string) (string, error) {
	return createCert(dir, hosts)
}

// Fingerprint returns the lowercase hex SHA-256 of a DER-encoded certificate.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// ServerTLSConfig returns a TLS 1.3-only server config using cert.
func ServerTLSConfig(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}
}

// PinnedClientTLSConfig returns a TLS 1.3 client config that accepts any
// chain as long as the leaf certificate's fingerprint equals fingerprint.
// Chain and hostname verification are skipped because the certificate is
// self-signed; the pin is the trust anchor.
func PinnedClientTLSConfig(fingerprint string) *tls.Config {
	want := []byte(strings.ToLower(fingerprint))
	return &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // #nosec G402 -- verified by VerifyPeerCertificate below
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return ErrPinMismatch
			}
			got := []byte(Fingerprint(rawCerts[0]))
			if subtle.ConstantTimeCompare(got, want) != 1 {
				return ErrPinMismatch
			}
			return nil
		},
	}
}

func loadCert(certPath, keyPath string) (tls.Certificate, string, error) {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("load server certificate: %w", err)
	}
	if len(cert.Certificate) == 0 {
		return tls.Certificate{}, "", errors.New("server certificate file is empty")
	}
	return cert, Fingerprint(cert.Certificate[0]), nil
}

func createCert(dir string, hosts []string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create cert dir: %w", err)
	}
	if runtime.GOOS != "windows" {
		// MkdirAll does not change an existing directory's mode.
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("chmod cert dir: %w", err)
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", fmt.Errorf("generate key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return "", err
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "fabrik-server"},
		NotBefore:    now.Add(-time.Minute),
		NotAfter:     now.Add(certValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		template.DNSNames = append(template.DNSNames, name)
	}
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, h)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return "", fmt.Errorf("create certificate: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", fmt.Errorf("marshal key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	if err := writeSecretFile(filepath.Join(dir, certFileName), certPEM); err != nil {
		return "", err
	}
	if err := writeSecretFile(filepath.Join(dir, keyFileName), keyPEM); err != nil {
		return "", err
	}
	return Fingerprint(der), nil
}

// writeSecretFile atomically replaces path with data. The data goes to a new
// temp file in the same directory, which is fsynced, chmodded 0600 and then
// renamed over path. A pre-existing file with looser permissions never holds
// the new key contents.
func writeSecretFile(path string, data []byte) error {
	return writeFileAtomic(path, data, 0o600)
}

func randomSerial() (*big.Int, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("random serial: %w", err)
	}
	return new(big.Int).SetBytes(buf), nil
}
