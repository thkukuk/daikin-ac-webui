// Package certgen creates a self-signed TLS server certificate for
// daikin-ac-webui's HTTPS listener. There is no CA involved: a browser either
// warns once and lets the user accept the certificate, or (better) is told
// to trust it directly by its fingerprint. That's adequate for a household
// tool reached over the local network; it's not a substitute for a
// certificate from a real CA if daikin-ac-webui is ever exposed to the
// internet.
package certgen

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	dirMode  = 0o755
	certMode = 0o644
	keyMode  = 0o600
)

// SelfSigned generates a self-signed ECDSA P-256 certificate/key pair valid
// for validDays starting 5 minutes ago (to tolerate clock skew), covering
// hosts (hostnames and/or IP addresses; the first entry becomes the
// certificate's CommonName), and writes them PEM-encoded to certPath and
// keyPath, creating their parent directories as needed. It refuses to
// overwrite either file unless force is set.
func SelfSigned(certPath, keyPath string, hosts []string, validDays int, force bool) error {
	if len(hosts) == 0 {
		return fmt.Errorf("at least one host (hostname or IP address) is required")
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generating key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("generating serial number: %w", err)
	}

	dnsNames, ipAddresses := splitSANs(hosts)
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: hosts[0]},
		DNSNames:              dnsNames,
		IPAddresses:           ipAddresses,
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(0, 0, validDays),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("creating certificate: %w", err)
	}

	if err := writeCert(certPath, der, force); err != nil {
		return err
	}
	return writeKey(keyPath, key, force)
}

func splitSANs(hosts []string) (dnsNames []string, ipAddresses []net.IP) {
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			ipAddresses = append(ipAddresses, ip)
		} else {
			dnsNames = append(dnsNames, h)
		}
	}
	return dnsNames, ipAddresses
}

func writeCert(path string, der []byte, force bool) error {
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return writeFile(path, data, certMode, force)
}

func writeKey(path string, key *ecdsa.PrivateKey, force bool) error {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return fmt.Errorf("marshaling key: %w", err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	return writeFile(path, data, keyMode, force)
}

func writeFile(path string, data []byte, perm os.FileMode, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !force {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, perm)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("%s already exists (use --force to overwrite)", path)
		}
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer f.Close()

	if err := f.Chmod(perm); err != nil {
		return fmt.Errorf("setting permissions on %s: %w", path, err)
	}
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
