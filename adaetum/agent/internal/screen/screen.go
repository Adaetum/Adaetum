// Package screen is the page on the machine's own attached screen: first boot while it runs,
// then the state of the machine and its cluster.
//
// A small program on the machine (adaetum/screen, installed by the kickstart) draws it. It
// runs no script, so everything is finished here: this package sends plain HTML, a new page
// whenever something changed. Anyone standing at the machine sees it without signing in, so
// it follows three rules:
//   - It only reads. There is nothing here to change the machine with; that is the full
//     interface, which asks for a login.
//   - It is served on this machine's loopback address only, on a port of its own, and answers
//     only requests that name that address, so a web page elsewhere cannot read it through a
//     browser that happens to run here.
//   - It carries no free text a script or a cluster wrote (failure details, event and
//     deployment messages), because that is where a secret would be. A failure is named by its
//     step and one of the run engine's fixed reasons.
package screen

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"html/template"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

var (
	//go:embed screen.html
	pageSource string
	//go:embed screen.css
	stylesheet []byte
	// Inter, the interface's font (SIL Open Font License, inter.LICENSE). It is served here
	// because the screen has no fonts of its own.
	//go:embed inter.woff2
	font []byte
)

var pageTemplate = template.Must(template.New("screen").Parse(pageSource))

// Source is where the screen gets its facts.
type Source struct {
	Hostname func() string
	// Addresses are where the full interface answers.
	Addresses func() []string
	// Installing says whether this machine is still in first boot.
	Installing func() bool
	// Run is first boot's latest run, if it has one.
	Run func() (runs.Snapshot, bool)
	// Collect reads the machine and its cluster. It can take many seconds.
	Collect func(context.Context) inspect.Report
	Now     func() time.Time
}

const (
	// A report costs a round of commands, so it is reused for this long.
	reportAge     = 30 * time.Second
	reportTimeout = 45 * time.Second
)

// Screen answers the page's requests.
type Screen struct {
	Source

	mu      sync.Mutex
	report  *inspect.Report
	readAt  time.Time
	reading bool
}

// latest returns the newest report at once and starts reading the next when it is old. So a
// slow or broken cluster never leaves the screen waiting, and nothing is read while no screen
// is asking.
func (s *Screen) latest() *inspect.Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.reading && (s.report == nil || s.Now().Sub(s.readAt) >= reportAge) {
		s.reading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
			defer cancel()
			report := s.Collect(ctx)
			s.mu.Lock()
			defer s.mu.Unlock()
			s.report, s.readAt, s.reading = &report, s.Now(), false
		}()
	}
	return s.report
}

// page is what the template shows. Every field is a finished word, number or list: the
// template decides nothing.
type page struct {
	// Stylesheet changes its address with its content. That is how the display program knows
	// that a new agent brought a new design.
	Stylesheet     string
	Hostname       string
	Time, Date     string
	Addresses      []string
	Install        *installView
	Monitor        *monitorView
	NoReport       bool
	NothingStarted bool
}

func (s *Screen) page(tab string) page {
	now := s.Now()
	out := page{
		Stylesheet: "/screen.css?" + stylesheetVersion, Hostname: s.Hostname(), Addresses: s.Addresses(),
		Time: now.Format("03:04 PM"), Date: now.Format("Monday, January 2"),
	}
	if out.Hostname == "" {
		out.Hostname = "This server"
	}
	if s.Installing() {
		if run, ok := s.Run(); ok {
			out.Install = install(run, now)
		} else {
			out.NothingStarted = true
		}
		return out
	}
	if report := s.latest(); report != nil {
		out.Monitor = monitor(*report, tab, now)
	} else {
		out.NoReport = true
	}
	return out
}

var stylesheetVersion = func() string {
	sum := sha256.Sum256(stylesheet)
	return hex.EncodeToString(sum[:6])
}()

// Handler serves the page and the two files it needs, and nothing else of the agent.
func (s *Screen) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		var out bytes.Buffer
		if err := pageTemplate.Execute(&out, s.page(r.URL.Query().Get("tab"))); err != nil {
			http.Error(w, "the page could not be made", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(out.Bytes())
	})
	file := func(contentType string, body []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(body)
		}
	}
	mux.HandleFunc("GET /screen.css", file("text/css; charset=utf-8", stylesheet))
	mux.HandleFunc("GET /inter.woff2", file("font/woff2", font))
	return onlyByAddress(mux)
}

// onlyByAddress refuses a request that reached loopback under another name. That is how a
// web page elsewhere would read this one: by pointing its own name at 127.0.0.1.
func onlyByAddress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "this page is only for this machine's own screen", http.StatusForbidden)
			return
		}
		// The page has no script, form or outside file. Bar widths are inline styles.
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
