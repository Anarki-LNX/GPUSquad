// Tests that browsers would accept the certificate and that it is renewed.
package cert

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCertificate(t *testing.T) {
	dir := t.TempDir()
	hosts := []string{"rig.local", "127.0.0.1"}
	a, err := Load(dir, "Test", func() []string { return append([]string{}, hosts...) })
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.Certificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(a.PEM())
	for _, name := range hosts {
		if _, err := first.Leaf.Verify(x509.VerifyOptions{DNSName: name, Roots: pool}); err != nil {
			t.Error(name, err)
		}
	}
	if _, err := first.Leaf.Verify(x509.VerifyOptions{DNSName: "other", Roots: pool}); err == nil {
		t.Error("must not be valid for other names")
	}
	hosts = append(hosts, "example.com")
	if c, _ := a.Certificate(nil); slices.Contains(c.Leaf.DNSNames, "example.com") {
		t.Error("must only be valid at home")
	}
	hosts = hosts[:2]
	first, _ = a.Certificate(nil)
	if again, _ := a.Certificate(nil); again != first {
		t.Error("must be reused")
	}
	hosts = append(hosts, "neu.local")
	if next, _ := a.Certificate(nil); next == first {
		t.Error("a new address needs a new certificate")
	}
	b, err := Load(dir, "Test", Hosts)
	if err != nil || b.Fingerprint() != a.Fingerprint() {
		t.Error("the authority must stay the same after a restart", err)
	}
	if info, _ := os.Stat(filepath.Join(dir, "authority.key")); info.Mode().Perm() != 0o600 {
		t.Error("key readable for others")
	}
}
