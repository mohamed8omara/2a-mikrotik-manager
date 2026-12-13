package mikrotik

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRouter is a minimal RouterOS 6 api-ssl server used to prove the client's
// framing, login and certificate checks without real hardware.
type fakeRouter struct {
	addr  string
	cert  tls.Certificate
	users []string
	challenge bool
}

func newFakeRouter(t *testing.T, challenge bool) *fakeRouter {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "router.local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"router.local"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRouter{addr: ln.Addr().String(), cert: cert, challenge: challenge}
	t.Cleanup(func() { ln.Close() })
	go f.serve(ln)
	return f
}

func (f *fakeRouter) serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeRouter) handle(conn net.Conn) {
	defer conn.Close()
	rd := bufio.NewReader(conn)
	for {
		words, err := readSentence(rd)
		if err != nil {
			return
		}
		if len(words) == 0 {
			continue
		}
		cmd := words[0]
		var reply []string
		switch cmd {
		case "/login":
			hasPass := false
			for _, w := range words {
				if strings.HasPrefix(w, "=password=") {
					hasPass = true
				}
			}
			if f.challenge && hasPass {
				// old RouterOS: hand back a challenge instead of accepting
				reply = []string{"=ret=00112233445566778899aabbccddeeff", "!done"}
			} else if f.challenge {
				reply = []string{"!done"}
			} else {
				reply = []string{"!done"}
			}
		case "/system/identity/print":
			reply = []string{"!re", "=name=2A-Router", "!done"}
		case "/system/resource/print":
			reply = []string{"!re", "=version=6.48.6 (stable)", "=board-name=RB750Gr3", "=uptime=3d4h", "!done"}
		case "/ip/hotspot/user/profile/print":
			reply = []string{"!done"}
		case "/ip/hotspot/user/profile/add":
			reply = []string{"!done"}
		case "/ip/hotspot/user/add":
			for _, w := range words {
				if strings.HasPrefix(w, "=name=") {
					f.users = append(f.users, strings.TrimPrefix(w, "=name="))
				}
			}
			reply = []string{"!done"}
		case "/ip/hotspot/user/print":
			reply = []string{"!re", "=name=EXISTING01", "=.id=*1", "=profile=default", "!done"}
		case "/ip/hotspot/active/print":
			reply = []string{"!done"}
		case "/quit":
			return
		default:
			reply = []string{"!done"}
		}
		for _, w := range reply {
			if err := writeWord(conn, w); err != nil {
				return
			}
		}
		if err := writeSentence(conn); err != nil {
			return
		}
	}
}

func writeWord(conn net.Conn, w string) error {
	buf := append(encodeLength(len(w)), w...)
	_, err := conn.Write(buf)
	return err
}

func (f *fakeRouter) caFile(t *testing.T) string {
	t.Helper()
	der := f.cert.Certificate[0]
	p := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fakeRouter) fingerprint() string {
	sum := sha256.Sum256(f.cert.Certificate[0])
	return hex.EncodeToString(sum[:])
}

func hostPort(t *testing.T, addr string) (string, int) {
	t.Helper()
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	var port int
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	return h, port
}

func TestClientWithCAFile(t *testing.T) {
	f := newFakeRouter(t, false)
	host, port := hostPort(t, f.addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cl, err := Dial(ctx, Config{Host: host, Port: port, User: "2a-cards", Password: "secret", CAFile: f.caFile(t)})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer cl.Close()
	info, err := cl.Test(ctx)
	if err != nil {
		t.Fatalf("test: %v", err)
	}
	if info.Identity != "2A-Router" || info.Version != "6.48.6 (stable)" {
		t.Fatalf("bad info: %+v", info)
	}
	if info.VerifiedBy == "" {
		t.Fatalf("verification note missing")
	}
	if err := cl.EnsureProfile(ctx, "hs-500m-2h", "2M/2M"); err != nil {
		t.Fatalf("profile: %v", err)
	}
	if err := cl.AddUser(ctx, HotspotUser{Name: "K7M2QP4X", Password: "K7M2QP4X", Profile: "hs-500m-2h", LimitBytesTotal: 524288000, LimitUptime: "2h"}); err != nil {
		t.Fatalf("add user: %v", err)
	}
	if len(f.users) != 1 || f.users[0] != "K7M2QP4X" {
		t.Fatalf("router did not receive the user: %v", f.users)
	}
	users, err := cl.ListUsers(ctx)
	if err != nil || len(users) != 1 || users[0].Name != "EXISTING01" {
		t.Fatalf("list users: %v %+v", err, users)
	}
}

func TestClientWithFingerprintPin(t *testing.T) {
	f := newFakeRouter(t, false)
	host, port := hostPort(t, f.addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cl, err := Dial(ctx, Config{Host: host, Port: port, User: "u", Password: "p", FingerprintSHA256: f.fingerprint()})
	if err != nil {
		t.Fatalf("dial with pin: %v", err)
	}
	cl.Close()
}

func TestClientRejectsWrongFingerprint(t *testing.T) {
	f := newFakeRouter(t, false)
	host, port := hostPort(t, f.addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	wrong := strings.Repeat("ab", 32)
	if _, err := Dial(ctx, Config{Host: host, Port: port, User: "u", Password: "p", FingerprintSHA256: wrong}); err == nil {
		t.Fatal("expected certificate mismatch to fail")
	}
}

func TestClientRefusesWithoutVerification(t *testing.T) {
	ctx := context.Background()
	_, err := Dial(ctx, Config{Host: "127.0.0.1", Port: 8729, User: "u", Password: "p"})
	if err == nil || !strings.Contains(err.Error(), "شهادة") {
		t.Fatalf("expected a certificate configuration error, got %v", err)
	}
}

func TestClientLegacyChallengeLogin(t *testing.T) {
	f := newFakeRouter(t, true)
	host, port := hostPort(t, f.addr)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cl, err := Dial(ctx, Config{Host: host, Port: port, User: "u", Password: "p", CAFile: f.caFile(t)})
	if err != nil {
		t.Fatalf("legacy login failed: %v", err)
	}
	cl.Close()
}
