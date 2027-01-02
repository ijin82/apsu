package server

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFingerprintBytes(t *testing.T) {
	got := FingerprintBytes([]byte("abc"))
	want := "BA7816BF8F01CFEA414140DE5DAE2223B00361A396177A9CB410FF61F20015AD"
	if got != want {
		t.Fatalf("FingerprintBytes() = %q, want %q", got, want)
	}
}

func TestEnsureTLSCertificate(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "server.crt")
	keyPath := filepath.Join(dir, "server.key")

	fingerprint, err := EnsureTLSCertificate(certPath, keyPath, []string{"phone.local"}, []string{"192.0.2.10"})
	if err != nil {
		t.Fatalf("EnsureTLSCertificate() failed: %v", err)
	}
	if len(fingerprint) != 64 || strings.ToUpper(fingerprint) != fingerprint {
		t.Fatalf("unexpected fingerprint format: %q", fingerprint)
	}

	fromFile, err := GetCertificateFingerprintFromFile(certPath)
	if err != nil {
		t.Fatalf("GetCertificateFingerprintFromFile() failed: %v", err)
	}
	if fromFile != fingerprint {
		t.Fatalf("fingerprint from file = %q, want %q", fromFile, fingerprint)
	}

	if fi, err := os.Stat(keyPath); err != nil {
		t.Fatalf("private key was not created: %v", err)
	} else if fi.Mode().Perm()&0077 != 0 {
		t.Fatalf("private key has overly broad permissions: %v", fi.Mode().Perm())
	}

	certData, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatalf("failed to read certificate: %v", err)
	}
	block, _ := pem.Decode(certData)
	if block == nil {
		t.Fatal("failed to decode certificate PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("failed to parse certificate: %v", err)
	}
	if cert.NotAfter.Before(time.Now()) {
		t.Fatalf("certificate is already expired: %v", cert.NotAfter)
	}
	if !containsString(cert.DNSNames, "phone.local") || !containsString(cert.DNSNames, "localhost") {
		t.Fatalf("certificate DNS names = %v, want phone.local and localhost", cert.DNSNames)
	}
	if !containsIP(cert.IPAddresses, "127.0.0.1") || !containsIP(cert.IPAddresses, "192.0.2.10") {
		t.Fatalf("certificate IPs = %v, want 127.0.0.1 and 192.0.2.10", cert.IPAddresses)
	}

	// Same inputs should reuse the existing certificate.
	again, err := EnsureTLSCertificate(certPath, keyPath, []string{"phone.local"}, []string{"192.0.2.10"})
	if err != nil {
		t.Fatalf("second EnsureTLSCertificate() failed: %v", err)
	}
	if again != fingerprint {
		t.Fatalf("EnsureTLSCertificate() regenerated a covered certificate: %q != %q", again, fingerprint)
	}

	// An IP change must not rotate the certificate: pinned clients would break.
	sameAfterIPChange, err := EnsureTLSCertificate(certPath, keyPath, []string{"phone.local"}, []string{"192.0.2.10", "192.0.2.11"})
	if err != nil {
		t.Fatalf("EnsureTLSCertificate() after IP change failed: %v", err)
	}
	if sameAfterIPChange != fingerprint {
		t.Fatalf("EnsureTLSCertificate() rotated the certificate on IP change: %q != %q", sameAfterIPChange, fingerprint)
	}

	// A genuinely new stable DNS name requires a new certificate.
	regenerated, err := EnsureTLSCertificate(certPath, keyPath, []string{"phone.local", "other.local"}, []string{"192.0.2.10"})
	if err != nil {
		t.Fatalf("EnsureTLSCertificate() with new hostname failed: %v", err)
	}
	if regenerated == fingerprint {
		t.Fatal("EnsureTLSCertificate() did not regenerate for a new DNS name")
	}
}

func TestEnsureTLSCertificateOverwritesInvalidPEM(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, "server.crt")
	keyPath := filepath.Join(dir, "server.key")
	if err := os.WriteFile(certPath, []byte("not a certificate"), 0644); err != nil {
		t.Fatalf("failed to write invalid certificate: %v", err)
	}
	if err := os.WriteFile(keyPath, []byte("not a key"), 0600); err != nil {
		t.Fatalf("failed to write invalid key: %v", err)
	}

	if _, err := EnsureTLSCertificate(certPath, keyPath, nil, nil); err != nil {
		t.Fatalf("EnsureTLSCertificate() failed to replace invalid PEM: %v", err)
	}
	if _, err := GetCertificateFingerprintFromFile(certPath); err != nil {
		t.Fatalf("certificate is still invalid after replacement: %v", err)
	}
}

func TestGetCertificateFingerprintFromFileErrors(t *testing.T) {
	if _, err := GetCertificateFingerprintFromFile(filepath.Join(t.TempDir(), "missing.crt")); err == nil {
		t.Fatal("GetCertificateFingerprintFromFile() succeeded for a missing file")
	}
	badPath := filepath.Join(t.TempDir(), "bad.crt")
	if err := os.WriteFile(badPath, []byte("not a certificate"), 0644); err != nil {
		t.Fatalf("failed to write invalid certificate: %v", err)
	}
	if _, err := GetCertificateFingerprintFromFile(badPath); err == nil {
		t.Fatal("GetCertificateFingerprintFromFile() succeeded for invalid PEM")
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func containsIP(values []net.IP, want string) bool {
	target := net.ParseIP(want)
	for _, value := range values {
		if value.Equal(target) {
			return true
		}
	}
	return false
}
