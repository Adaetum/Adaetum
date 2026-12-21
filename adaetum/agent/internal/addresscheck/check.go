// Package addresscheck checks an address only after the caller has established
// that it belongs to the cluster's own ingress or certificate configuration.
package addresscheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrBusy = fmt.Errorf("address checks are busy")

var probeSlots = make(chan struct{}, 4)

func acquireProbeSlot() bool {
	select {
	case probeSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

// Limiter keeps one quiet request per identity for each interval. Stale entries
// are pruned on each accepted check so this map stays bounded by active users.
type Limiter struct {
	mu       sync.Mutex
	last     map[string]time.Time
	interval time.Duration
	now      func() time.Time
}

func NewLimiter(interval time.Duration) *Limiter {
	return &Limiter{last: map[string]time.Time{}, interval: interval, now: time.Now}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for name, at := range l.last {
		if now.Sub(at) >= l.interval {
			delete(l.last, name)
		}
	}
	if at, ok := l.last[key]; ok && now.Sub(at) < l.interval {
		return false
	}
	l.last[key] = now
	return true
}

type Result struct {
	Host        string       `json:"host"`
	Vantage     string       `json:"vantage"`
	CheckedAt   time.Time    `json:"checkedAt"`
	DNS         DNSResult    `json:"dns"`
	Reachable   Reachability `json:"reachable"`
	Certificate CertResult   `json:"certificate"`
}
type DNSResult struct {
	Addresses []string `json:"addresses,omitempty"`
	Error     string   `json:"error,omitempty"`
}
type Reachability struct {
	OK     bool   `json:"ok"`
	Status int    `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}
type CertResult struct {
	Names               []string  `json:"names,omitempty"`
	Issuer              string    `json:"issuer,omitempty"`
	NotAfter            time.Time `json:"notAfter,omitempty"`
	DaysLeft            int       `json:"daysLeft,omitempty"`
	MatchesHost         bool      `json:"matchesHost"`
	Trusted             bool      `json:"trusted"`
	PrivateOrSelfSigned bool      `json:"privateOrSelfSigned"`
	Error               string    `json:"error,omitempty"`
}

func Check(ctx context.Context, host string, allowed []string, now time.Time) (Result, error) {
	return check(ctx, host, allowed, now, net.DefaultResolver, nil)
}

type resolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}
type dialFunc func(context.Context, string, string) (net.Conn, error)

func check(ctx context.Context, host string, allowed []string, now time.Time, lookup resolver, dialOverride dialFunc) (Result, error) {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || net.ParseIP(host) != nil {
		return Result{}, fmt.Errorf("host is not allowed")
	}
	found := false
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSuffix(candidate, "."), host) {
			found = true
			break
		}
	}
	if !found {
		return Result{}, fmt.Errorf("host is not allowed")
	}
	if !acquireProbeSlot() {
		return Result{}, ErrBusy
	}
	defer func() { <-probeSlots }()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out := Result{Host: host, Vantage: "cluster", CheckedAt: now.UTC()}
	probeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	ips, err := lookup.LookupIPAddr(probeCtx, host)
	stop()
	for _, ip := range ips {
		out.DNS.Addresses = append(out.DNS.Addresses, ip.IP.String())
	}
	if err != nil {
		out.DNS.Error = shortError(err)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var addresses []string
	for _, ip := range ips {
		addresses = append(addresses, net.JoinHostPort(ip.IP.String(), "443"))
	}
	var leaf *x509.Certificate
	tr := &http.Transport{DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
		var last error
		for _, address := range addresses {
			var conn net.Conn
			if dialOverride != nil {
				conn, last = dialOverride(c, "tcp", address)
			} else {
				conn, last = dialer.DialContext(c, "tcp", address)
			}
			if last == nil {
				return conn, nil
			}
		}
		if last == nil {
			last = fmt.Errorf("DNS returned no addresses")
		}
		return nil, last
	}, TLSClientConfig: &tls.Config{ServerName: host, InsecureSkipVerify: true}, TLSHandshakeTimeout: 5 * time.Second, DisableKeepAlives: true}
	tr.TLSClientConfig.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) > 0 {
			leaf = state.PeerCertificates[0]
		}
		return nil
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 2 || !strings.EqualFold(req.URL.Hostname(), host) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	defer tr.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/", nil)
	resp, reqErr := client.Do(req)
	if resp != nil {
		out.Reachable.OK = true
		out.Reachable.Status = resp.StatusCode
		resp.Body.Close()
	}
	if reqErr != nil {
		out.Reachable.Error = shortError(reqErr)
	}
	if leaf != nil {
		out.Certificate.Names = append(append([]string{}, leaf.DNSNames...), leaf.Subject.CommonName)
		out.Certificate.Issuer = leaf.Issuer.String()
		out.Certificate.NotAfter = leaf.NotAfter.UTC()
		out.Certificate.DaysLeft = int(leaf.NotAfter.Sub(now).Hours() / 24)
		out.Certificate.MatchesHost = leaf.VerifyHostname(host) == nil
		evaluateCertificate(&out.Certificate, leaf, host, systemRoots(), now)
	}
	return out, nil
}

func evaluateCertificate(result *CertResult, leaf *x509.Certificate, host string, roots *x509.CertPool, now time.Time) {
	result.Names = append(append([]string{}, leaf.DNSNames...), leaf.Subject.CommonName)
	result.Issuer = leaf.Issuer.String()
	result.NotAfter = leaf.NotAfter.UTC()
	result.DaysLeft = int(leaf.NotAfter.Sub(now).Hours() / 24)
	if now.After(leaf.NotAfter) && result.DaysLeft == 0 {
		result.DaysLeft = -1
	}
	result.MatchesHost = leaf.VerifyHostname(host) == nil
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, CurrentTime: now})
	result.Trusted = err == nil
	if err != nil {
		var unknown x509.UnknownAuthorityError
		if errors.As(err, &unknown) {
			result.PrivateOrSelfSigned = true
			result.Error = "private or self-signed"
		} else {
			result.Error = shortError(err)
		}
	}
}
func systemRoots() *x509.CertPool {
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		return x509.NewCertPool()
	}
	return roots
}
func shortError(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if u, e := url.Parse(s); e == nil && u.User != nil {
		s = strings.ReplaceAll(s, u.User.String(), "[redacted]")
	}
	if len(s) > 180 {
		s = s[:180]
	}
	return s
}
