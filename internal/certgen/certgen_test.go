package certgen

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestSelfSigned(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "sub", "cert.pem")
	keyPath := filepath.Join(dir, "sub", "key.pem")

	if err := SelfSigned(certPath, keyPath, []string{"localhost", "127.0.0.1"}, 30, false); err != nil {
		t.Fatalf("SelfSigned: %v", err)
	}

	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatalf("reading cert: %v", err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("cert file is not a PEM certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parsing certificate: %v", err)
	}

	if cert.Subject.CommonName != "localhost" {
		t.Errorf("CommonName = %q, want localhost", cert.Subject.CommonName)
	}
	if len(cert.DNSNames) != 1 || cert.DNSNames[0] != "localhost" {
		t.Errorf("DNSNames = %v, want [localhost]", cert.DNSNames)
	}
	if len(cert.IPAddresses) != 1 || !cert.IPAddresses[0].Equal(net.ParseIP("127.0.0.1")) {
		t.Errorf("IPAddresses = %v, want [127.0.0.1]", cert.IPAddresses)
	}

	// The private key must match the certificate's public key.
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err != nil {
		t.Fatalf("certificate/key do not form a valid pair: %v", err)
	}
}

func TestSelfSignedRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")

	if err := SelfSigned(certPath, keyPath, []string{"localhost"}, 30, false); err != nil {
		t.Fatalf("SelfSigned: %v", err)
	}
	if err := SelfSigned(certPath, keyPath, []string{"localhost"}, 30, false); err == nil {
		t.Fatal("expected error when overwriting without force")
	}
	if err := SelfSigned(certPath, keyPath, []string{"localhost"}, 30, true); err != nil {
		t.Fatalf("SelfSigned with force: %v", err)
	}
}

func TestSelfSignedRequiresHost(t *testing.T) {
	dir := t.TempDir()
	err := SelfSigned(filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"), nil, 30, false)
	if err == nil {
		t.Fatal("expected error for empty host list")
	}
}
