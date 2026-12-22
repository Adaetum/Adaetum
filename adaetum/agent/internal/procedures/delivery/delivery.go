// Package delivery brings the operator's published configuration and code to this machine:
// the "runtime-payload" procedure fetches the settings and secrets, and the "bundle"
// procedure installs the playbooks, scripts and manifests they name.
//
// This is what lets a failed first boot be fixed without reinstalling. Both compare what is
// published with what is here on every run, so publishing a corrected bundle
// (`task bundle:publish:external`) and running first boot again continues with the new code
// from the step that failed. Changed tells the agent when that is worth doing by itself.
//
// Neither changes anything while one of the bundle's steps is running: a script must not
// be replaced underneath the shell that is reading it.
//
// Messages never carry an address: the operator's address can include the delivery token.
package delivery

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/envfile"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

const (
	PayloadName = "runtime-payload"
	BundleName  = "bundle"

	maxPayload = 1 << 20
	maxBundle  = 1 << 30
)

// Steps says which of the bundle's steps is running, "" for none.
type Steps interface {
	RunningStep(ctx context.Context) (string, error)
}

// Source fetches what the operator published.
type Source struct {
	Files  bootstate.Files
	Steps  Steps
	Client *http.Client
	// Dir is where the bundle is installed. Default bootstate.BundleDir.
	Dir string
}

// NewClient returns the client for the delivery Worker. HTTP/2 is off because downloads over
// it have stalled on some networks. A redirect is refused: the request carries the shared
// token, and the Worker never sends one.
func NewClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       time.Minute,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("it answered with a redirect") },
	}
}

// open requests one published file. what names it in messages.
func (s Source) open(ctx context.Context, what, address, token string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || req.URL.Scheme != "https" && req.URL.Hostname() != "127.0.0.1" {
		return nil, runs.BrokenBecause(runs.CodeConfig, "the "+what+" address is not an https address")
	}
	if token != "" {
		req.Header.Set("x-ks-token", token)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, runs.Transient(runs.CodeNetwork, fmt.Errorf("the %s cannot be reached: %w", what, withoutAddress(err)))
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	resp.Body.Close()
	switch code := resp.StatusCode; {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return nil, runs.BrokenBecause(runs.CodeAuth, fmt.Sprintf("the %s was refused (HTTP %d); the delivery token on this machine is not the published one", what, code))
	case code == http.StatusTooManyRequests || code >= 500:
		return nil, runs.Transient(runs.CodeNetwork, fmt.Errorf("the %s is not available right now (HTTP %d)", what, code))
	default:
		return nil, runs.BrokenBecause(runs.CodeConfig, fmt.Sprintf("the %s is not published (HTTP %d)", what, code))
	}
}

// withoutAddress drops the address net/http puts in front of an error.
func withoutAddress(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}
	return err
}

// published fetches the payload. It returns nil when no address is configured, which is only
// good enough when a payload is already here.
func (s Source) published(ctx context.Context) ([]byte, error) {
	settings, err := bootstate.Settings(s.Files)
	if err != nil {
		return nil, err
	}
	address := settings["BOOTSTRAP_RUNTIME_ENV_URL"]
	if address == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	body, err := s.open(ctx, "runtime payload", address, settings["BOOTSTRAP_SHARED_TOKEN"])
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxPayload+1))
	if err != nil {
		return nil, runs.Transient(runs.CodeNetwork, fmt.Errorf("downloading the runtime payload: %w", withoutAddress(err)))
	}
	if len(data) > maxPayload {
		return nil, runs.BrokenBecause(runs.CodeConfig, "the published runtime payload is too large to be one")
	}
	// Checked before it replaces a working one: an error page is not a payload.
	values, err := envfile.Parse(data)
	if err != nil {
		return nil, runs.BrokenBecause(runs.CodeConfig, fmt.Sprintf("the published runtime payload cannot be used: %v", err))
	}
	if len(values) == 0 {
		return nil, runs.BrokenBecause(runs.CodeConfig, "the published runtime payload is empty")
	}
	return data, nil
}

func (s Source) local() ([]byte, error) {
	data, err := s.Files.Read(bootstate.PayloadFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// Changed says whether what the operator has published differs from what this machine last
// used. The payload names the bundle's checksum, so a new bundle is a new payload.
func (s Source) Changed(ctx context.Context) (bool, error) {
	published, err := s.published(ctx)
	if err != nil || published == nil {
		return false, err
	}
	local, err := s.local()
	return !bytes.Equal(published, local), err
}

// busy says whether a step is running, so nothing may be replaced.
func (s Source) busy(ctx context.Context) (bool, error) {
	step, err := s.Steps.RunningStep(ctx)
	if err != nil {
		return false, runs.Transient(runs.CodeUnknown, fmt.Errorf("asking which step is running: %w", err))
	}
	return step != "", nil
}

// Payload returns the runtime-payload procedure.
func Payload(s Source) *runs.Procedure {
	return &runs.Procedure{
		Name:        PayloadName,
		Description: "Fetches the operator's current first-boot settings and secrets. Publishing new ones and running this again is how a fix reaches a machine that is already installed.",
		Steps: []runs.Step{{
			Name:  "current",
			Locks: []string{bootstate.Lock},
			Check: func(ctx context.Context, _ runs.Env) (runs.Status, error) {
				local, err := s.local()
				if err != nil {
					return runs.Unknown, err
				}
				if local != nil {
					if busy, err := s.busy(ctx); err != nil || busy {
						return runs.Satisfied, err
					}
				}
				published, err := s.published(ctx)
				switch {
				case err != nil:
					return runs.Unknown, err
				case published == nil && local == nil:
					return runs.Unknown, runs.BrokenBecause(runs.CodeConfig, "there is no runtime payload on this machine and no address to fetch one from (BOOTSTRAP_RUNTIME_ENV_URL)")
				case published == nil || bytes.Equal(published, local):
					return runs.Satisfied, nil
				}
				return runs.Unsatisfied, nil
			},
			Apply: func(ctx context.Context, _ runs.Env) error {
				published, err := s.published(ctx)
				if err != nil {
					return err
				}
				return s.Files.WriteAtomic(bootstate.PayloadFile, published, 0o600)
			},
			// Not Check: the operator may publish again between the two, and that is not a
			// failure of this step.
			Verify: func(context.Context, runs.Env) (runs.Progress, error) {
				local, err := s.local()
				if err == nil && local == nil {
					return runs.Progress{State: runs.Broken, Code: runs.CodeOther, Detail: "the runtime payload was written but is not there"}, nil
				}
				return runs.Progress{State: runs.Ready}, err
			},
		}},
	}
}

var checksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Bundle returns the bundle procedure.
func Bundle(s Source) *runs.Procedure {
	if s.Dir == "" {
		s.Dir = bootstate.BundleDir
	}
	return &runs.Procedure{
		Name:        BundleName,
		Description: "Installs the published recovery bundle (playbooks, scripts and manifests) after checking its checksum. Nothing happens when that exact bundle is already installed.",
		Steps: []runs.Step{{
			Name:  "installed",
			Locks: []string{bootstate.Lock},
			Check: func(ctx context.Context, _ runs.Env) (runs.Status, error) {
				_, want, err := s.wanted()
				if err != nil {
					return runs.Unknown, err
				}
				if s.installed() == want {
					return runs.Satisfied, nil
				}
				if busy, err := s.busy(ctx); err != nil || busy {
					return runs.Satisfied, err
				}
				return runs.Unsatisfied, nil
			},
			Apply: s.install,
		}},
	}
}

// wanted is the bundle the payload names. The checksum is required: this code runs as root.
func (s Source) wanted() (settings map[string]string, sum string, err error) {
	settings, err = bootstate.Settings(s.Files)
	if err != nil {
		return nil, "", err
	}
	sum = strings.ToLower(settings["BOOTSTRAP_BUNDLE_SHA256"])
	if settings["BOOTSTRAP_BUNDLE_URL"] == "" || !checksum.MatchString(sum) {
		return nil, "", runs.BrokenBecause(runs.CodeConfig, "the runtime payload does not name a bundle and its SHA-256 (BOOTSTRAP_BUNDLE_URL, BOOTSTRAP_BUNDLE_SHA256)")
	}
	return settings, sum, nil
}

func (s Source) installed() string {
	data, _ := os.ReadFile(s.Dir + "/.bundle-sha256")
	return strings.TrimSpace(string(data))
}

func (s Source) install(ctx context.Context, _ runs.Env) error {
	settings, want, err := s.wanted()
	if err != nil {
		return err
	}
	// A separate token may be configured for the bundle; it is usually the shared one.
	token := settings["BOOTSTRAP_BUNDLE_TOKEN"]
	if token == "" {
		token = settings["BOOTSTRAP_SHARED_TOKEN"]
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	body, err := s.open(ctx, "bundle", settings["BOOTSTRAP_BUNDLE_URL"], token)
	if err != nil {
		return err
	}
	defer body.Close()
	return install(body, s.Dir, want)
}
