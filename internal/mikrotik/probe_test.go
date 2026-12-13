package mikrotik

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestProbeReadsCertificateWithoutLogin(t *testing.T) {
	f := newFakeRouter(t, false)
	host, port := hostPort(t, f.addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := Probe(ctx, Config{Host: host, Port: port})
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if info.FingerprintSHA256 != f.fingerprint() {
		t.Fatalf("fingerprint %s, want %s", info.FingerprintSHA256, f.fingerprint())
	}
	if info.TLSVersion == "" || info.Cipher == "" {
		t.Fatalf("tls details missing: %+v", info)
	}
	if len(f.users) != 0 {
		t.Fatal("probe must not log in or write anything")
	}
}

func TestDescribeTLSFailure(t *testing.T) {
	cases := []struct{ in, want string }{
		{"remote error: tls: protocol version not supported", "TLS 1.2"},
		{"tls: failed to verify certificate: x509: certificate has expired or is not yet valid", "البصمة"},
		{"dial tcp 192.168.88.1:8729: connect: connection refused", "api-ssl"},
		{"dial tcp: lookup router: no such host", "شبكة الإدارة"},
	}
	for _, c := range cases {
		got := DescribeTLSFailure(errString(c.in))
		if !strings.Contains(got, c.want) {
			t.Fatalf("DescribeTLSFailure(%q) = %q, want it to mention %q", c.in, got, c.want)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
