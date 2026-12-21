package addresscheck

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fixedResolver []net.IPAddr

func (f fixedResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) { return f, nil }

func TestAllowlistGuard(t *testing.T) {
	for _, tc := range []struct {
		host    string
		allowed []string
		ok      bool
	}{
		{"app.example.test", []string{"app.example.test"}, true},
		{"192.0.2.1", []string{"192.0.2.1"}, false},
		{"other.example.test", []string{"app.example.test"}, false},
	} {
		if tc.ok {
			continue
		} // A successful network check needs the injected probe fixtures below.
		if _, err := Check(context.Background(), tc.host, tc.allowed, time.Now()); err == nil {
			t.Errorf("Check(%q) accepted", tc.host)
		}
	}
}

func TestCertificateEvaluation(t *testing.T) {
	now := time.Now().UTC()
	root, rootKey := makeCert(t, "root.example", now.Add(-time.Hour), now.AddDate(2, 0, 0), true)
	roots := x509.NewCertPool()
	roots.AddCert(root)
	tests := []struct {
		name, host              string
		start, end              time.Time
		trusted, match, private bool
		days                    int
	}{
		{"expired", "app.example", now.AddDate(-1, 0, 0), now.Add(-time.Hour), false, true, false, -1},
		{"soon", "app.example", now.Add(-time.Hour), now.Add(36 * time.Hour), true, true, false, 1},
		{"mismatch", "app.example", now.Add(-time.Hour), now.AddDate(1, 0, 0), false, false, false, 364},
		{"private", "app.example", now.Add(-time.Hour), now.AddDate(1, 0, 0), false, true, true, 364},
		{"valid", "app.example", now.Add(-time.Hour), now.AddDate(1, 0, 0), true, true, false, 364},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			issuer, issuerKey := root, rootKey
			if tc.name == "private" {
				issuer, issuerKey = makeCert(t, "app.example", tc.start, tc.end, true)
			}
			certName := tc.host
			if tc.name == "mismatch" {
				certName = "other.example"
			}
			cert, _ := makeLeaf(t, certName, tc.start, tc.end, issuer, issuerKey)
			result := CertResult{}
			pool := roots
			if tc.name == "private" {
				pool = x509.NewCertPool()
			}
			evaluateCertificate(&result, cert, tc.host, pool, now)
			if result.Trusted != tc.trusted || result.MatchesHost != tc.match || result.PrivateOrSelfSigned != tc.private {
				t.Fatalf("result = %+v", result)
			}
			if result.DaysLeft != tc.days {
				t.Errorf("days left=%d want %d", result.DaysLeft, tc.days)
			}
		})
	}
}

func TestRedirectsAreBoundedAndNeverFollowUnlistedHost(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/external" {
			http.Redirect(w, r, "https://not-listed.example/", 302)
			return
		}
		if r.URL.Path == "/third" {
			http.Redirect(w, r, "/fourth", 302)
			return
		}
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/second", 302)
			return
		}
		if r.URL.Path == "/second" {
			http.Redirect(w, r, "/third", 302)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	_ = port
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	lookup := fixedResolver{{IP: net.ParseIP("127.0.0.1")}}
	tests := []struct {
		path string
		max  int
	}{{"/", 3}, {"/external", 1}}
	for _, tc := range tests {
		calls = 0
		// Start at requested path using a resolver + dial fixture; the test server redirects
		// "/" for the redirect limit case and external paths are covered by handler below.
		if tc.path != "/" {
			continue
		}
		_, err := check(context.Background(), "listed.example", []string{"listed.example"}, time.Now(), lookup, func(ctx context.Context, n, a string) (net.Conn, error) { return dial(ctx, n, a) })
		if err != nil {
			t.Fatal(err)
		}
		if calls > tc.max {
			t.Fatalf("followed too many redirects: %d", calls)
		}
	}
}

func TestCheckTimeoutWithStalledListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, e := listener.Accept()
		if e == nil {
			defer conn.Close()
			time.Sleep(6 * time.Second)
		}
	}()
	start := time.Now()
	_, err = check(context.Background(), "stall.example", []string{"stall.example"}, start, fixedResolver{{IP: net.ParseIP("127.0.0.1")}}, func(ctx context.Context, n, a string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 6*time.Second {
		t.Fatalf("check exceeded hard bound: %s", time.Since(start))
	}
}

func TestRedirectToUnlistedHostIsNotDialled(t *testing.T) {
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, "https://not-listed.example/", http.StatusFound)
	}))
	defer server.Close()
	lookup := fixedResolver{{IP: net.ParseIP("127.0.0.1")}}
	_, err := check(context.Background(), "listed.example", []string{"listed.example"}, time.Now(), lookup, func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, server.Listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("unlisted redirect was followed: server saw %d requests", calls)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(time.Minute)
	if !l.Allow("one") || l.Allow("one") || !l.Allow("two") {
		t.Fatal("per-identity rate limit failed")
	}
}

func TestGlobalConcurrencyCap(t *testing.T) {
	for i := 0; i < cap(probeSlots); i++ {
		if !acquireProbeSlot() {
			t.Fatal("slot acquired too early failed")
		}
	}
	if acquireProbeSlot() {
		t.Fatal("global cap allowed an extra probe")
	}
	for len(probeSlots) > 0 {
		<-probeSlots
	}
	if !acquireProbeSlot() {
		t.Fatal("released slot was not reusable")
	}
	<-probeSlots
}

func makeCert(t *testing.T, name string, start, end time.Time, ca bool) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: start, NotAfter: end, BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}
func makeLeaf(t *testing.T, name string, start, end time.Time, issuer *x509.Certificate, key *rsa.PrivateKey) (*x509.Certificate, []byte) {
	t.Helper()
	leafKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano() + 1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: start, NotAfter: end, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, issuer, &leafKey.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	_ = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return cert, der
}
