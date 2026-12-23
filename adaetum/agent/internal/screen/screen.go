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
	// Finished is when first boot finished, or no time if that is not known.
	Finished func() time.Time
	// Run is first boot's latest run, if it has one.
	Run func() (runs.Snapshot, bool)
	// Workloads is what the cluster runs. It is asked during first boot, as soon as there can
	// be a cluster.
	Workloads func(context.Context) ([]inspect.Workload, error)
	// Collect reads the machine and its cluster. It can take many seconds.
	Collect func(context.Context) inspect.Report
	// Refresh reads only what changes quickly, and fails if it could not read all of that.
	Refresh func(context.Context, inspect.Report) (inspect.Report, error)
	// Load is how busy this machine is right now, if that is known.
	Load func() (inspect.Load, bool)
	Now  func() time.Time
}

// Finishing first boot lets go of most apps at once, and they fail and try again until what
// they need is up. For this long that is expected, and not shown as problems.
const settlingTime = 5 * time.Minute

const (
	// People expect a monitor to be live. All of a report costs too much to read this often, so
	// most readings only refresh the last one.
	reportAge     = 5 * time.Second
	wholeAge      = 2 * time.Minute
	retryAge      = 30 * time.Second // the same, while refreshing fails
	reportTimeout = 45 * time.Second
	// During first boot people watch for what changes, and this is one small query.
	workloadsAge     = 5 * time.Second
	workloadsTimeout = 20 * time.Second
)

// Screen answers the page's requests.
type Screen struct {
	Source

	report recent[inspect.Report]
	// whole is when the last whole report was read. Only the one reading at a time uses it.
	whole     time.Time
	workloads recent[[]inspect.Workload]
}

// recent is the newest answer to a question that can take long.
type recent[T any] struct {
	mu      sync.Mutex
	value   *T
	readAt  time.Time
	reading bool
}

// latest returns the newest answer at once and starts reading the next when it is old. So a
// slow or broken cluster never leaves the screen waiting, and nothing is read while no screen
// is asking. No answer yet, or a failed read, is nil.
func (r *recent[T]) latest(now func() time.Time, age, timeout time.Duration, read func(context.Context) (T, error)) *T {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.reading && (r.readAt.IsZero() || now().Sub(r.readAt) >= age) {
		r.reading = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			value, err := read(ctx)
			r.mu.Lock()
			defer r.mu.Unlock()
			r.value, r.readAt, r.reading = &value, now(), false
			if err != nil {
				r.value = nil
			}
		}()
	}
	return r.value
}

func (r *recent[T]) newest() *T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.value
}

func (s *Screen) latestReport() *inspect.Report {
	return s.report.latest(s.Now, reportAge, reportTimeout, func(ctx context.Context) (inspect.Report, error) {
		if last := s.report.newest(); last != nil && s.Now().Sub(s.whole) < wholeAge {
			report, err := s.Refresh(ctx, *last)
			if err == nil {
				return report, nil
			}
			// The last one stays, with its own age. A whole report then tells what is wrong.
			if s.Now().Sub(s.whole) < retryAge {
				return *last, nil
			}
		}
		report := s.Collect(ctx)
		s.whole = s.Now()
		return report, nil
	})
}

func (s *Screen) latestWorkloads() *[]inspect.Workload {
	return s.workloads.latest(s.Now, workloadsAge, workloadsTimeout, s.Workloads)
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

// page makes one. middle is for the wheel of first boot; see install.
func (s *Screen) page(tab, style string, middle *int) page {
	now := s.Now()
	out := page{
		Stylesheet: "/screen.css?" + stylesheetVersion, Hostname: s.Hostname(), Addresses: s.Addresses(),
		Time: now.Format("03:04:05 PM"), Date: now.Format("Monday, January 2"),
	}
	if out.Hostname == "" {
		out.Hostname = "This server"
	}
	if s.Installing() {
		if run, ok := s.Run(); ok {
			var workloads []inspect.Workload
			if buildsApps(run) {
				if found := s.latestWorkloads(); found != nil {
					workloads = *found
				}
			}
			out.Install = install(run, workloads, now, middle)
		} else {
			out.NothingStarted = true
		}
		return out
	}
	if report := s.latestReport(); report != nil {
		var load *inspect.Load
		if read, ok := s.Load(); ok {
			load = &read
		}
		out.Monitor = monitor(*report, load, out.Hostname, tab, style, now)
		// A time that is still to come means the clock was changed; it says nothing.
		if since := now.Sub(s.Finished()); out.Monitor.Overview != nil && since >= 0 && since < settlingTime {
			out.Monitor.Overview.settle(settlingTime - since)
		}
	} else {
		out.NoReport = true
	}
	return out
}

var stylesheetVersion = func() string {
	sum := sha256.Sum256(stylesheet)
	return hex.EncodeToString(sum[:6])
}()

func (s *Screen) render(r *http.Request, middle *int) ([]byte, error) {
	var out bytes.Buffer
	query := r.URL.Query()
	err := pageTemplate.Execute(&out, s.page(query.Get("tab"), query.Get("style"), middle))
	return out.Bytes(), err
}

// live is how the display program follows the page: one answer that never ends, with the whole
// page again just after every second of the clock and a zero byte after each. The template
// lets no zero byte into a page. Silence tells the program that the agent is in trouble.
func (s *Screen) live(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/octet-stream")
	control := http.NewResponseController(w)
	middle := -1
	for {
		body, err := s.render(r, &middle)
		if err != nil {
			return
		}
		// A program that stopped reading must not hold this forever.
		_ = control.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := w.Write(append(body, 0)); err != nil || control.Flush() != nil {
			return
		}
		now := time.Now()
		select {
		case <-r.Context().Done():
			return
		case <-time.After(now.Truncate(time.Second).Add(time.Second + 5*time.Millisecond).Sub(now)):
		}
	}
}

// Handler serves the page and the two files it needs, and nothing else of the agent.
func (s *Screen) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		middle := -1
		body, err := s.render(r, &middle)
		if err != nil {
			http.Error(w, "the page could not be made", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	})
	mux.HandleFunc("GET /live", s.live)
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
