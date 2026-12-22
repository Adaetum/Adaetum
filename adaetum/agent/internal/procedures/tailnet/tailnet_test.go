package tailnet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Adaetum/Adaetum/agent/internal/hostboot"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

type machine struct {
	files map[string]string
	state hostboot.Tailnet
	err   error
	calls []string
}

func (m *machine) Read(p string) ([]byte, error) {
	if data, ok := m.files[p]; ok {
		return []byte(data), nil
	}
	return nil, fs.ErrNotExist
}
func (m *machine) Stat(string) (fs.FileInfo, error)   { return nil, fs.ErrNotExist }
func (m *machine) MkdirAll(string, fs.FileMode) error { return nil }
func (m *machine) WriteAtomic(p string, data []byte, _ fs.FileMode) error {
	m.files[p] = string(data)
	return nil
}
func (m *machine) Remove(string) error { return nil }

func (m *machine) call(name string) error { m.calls = append(m.calls, name); return nil }

func (m *machine) Tailnet(context.Context) (hostboot.Tailnet, error)        { return m.state, m.err }
func (m *machine) InstallTailscale(context.Context) error                   { return m.call("install") }
func (m *machine) StartTailscale(context.Context) error                     { return m.call("start") }
func (m *machine) ExitNodeActive(context.Context) (bool, error)             { return false, nil }
func (m *machine) UseExitNode(_ context.Context, n string, _ bool) error    { return m.call("exit " + n) }
func (m *machine) SetUpDebugUser(context.Context, hostboot.DebugUser) error { return m.call("user") }
func (m *machine) JoinTailnet(_ context.Context, key string, tags []string) error {
	return m.call("join " + key + " " + strings.Join(tags, ","))
}

func TestTheTagsAMachineAsksFor(t *testing.T) {
	const rocky = "NAME=\"Rocky Linux\"\nID=\"rocky\"\nVERSION_ID=\"10.1\"\n"
	for want, settings := range map[string]map[string]string{
		"tag:rocky10 tag:server tag:cluster":  {},
		"tag:rocky10 tag:agent tag:home":      {"TAILSCALE_NODE_ROLE": "agent", "TAILSCALE_CLUSTER_TAG": "home"},
		"tag:rocky10 tag:agent tag:cluster":   {"TAILSCALE_NODE_ROLE": "server", "KS_ROLE": "agent"},
		"tag:rocky10 tag:server tag:one":      {"KS_BREAKGLASS": "1", "KS_ROLE": "agent", "TAILSCALE_CLUSTER_TAG": "tag:one"},
		"tag:rocky10 tag:a tag:b tag:cluster": {"TAILSCALE_ADVERTISE_TAGS": "tag:a, tag:b,tag:a"},
	} {
		if got := strings.Join(Tags(settings, rocky), " "); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestCreateOrJoin(t *testing.T) {
	server := hostboot.Peer{Tags: []string{"tag:cluster", "tag:server"}}
	for name, c := range map[string]struct {
		choice, recorded string
		peers            []hostboot.Peer
		want             bootstate.Mode
	}{
		"nobody else":           {"auto", "", nil, bootstate.Start},
		"a server":              {"auto", "", []hostboot.Peer{server}, bootstate.Join},
		"another cluster's":     {"auto", "", []hostboot.Peer{{Tags: []string{"tag:other", "tag:server"}}}, bootstate.Start},
		"only a worker":         {"auto", "", []hostboot.Peer{{Tags: []string{"tag:cluster", "tag:agent"}}}, bootstate.Start},
		"chosen: create":        {"1", "", []hostboot.Peer{server}, bootstate.Start},
		"chosen: join":          {"0", "", nil, bootstate.Join},
		"already creating":      {"auto", "start", []hostboot.Peer{server}, bootstate.Start},
		"the server went away":  {"auto", "join", nil, bootstate.Start},
		"no choice is the auto": {"", "", []hostboot.Peer{server}, bootstate.Join},
	} {
		m := &machine{files: map[string]string{bootstate.SettingsFile: "KS_BREAKGLASS=\"" + c.choice + "\"\n", bootstate.Dir + "/mode": c.recorded}, state: hostboot.Tailnet{Peers: c.peers}}
		if got, err := (tailnet{Config{Host: m, Files: m}}).decide(context.Background()); got != c.want || err != nil {
			t.Errorf("%s: %s %v, want %s", name, got, err, c.want)
		}
	}
	// Not being able to look is not the same as nobody being there.
	m := &machine{files: map[string]string{}, err: errors.New("no answer")}
	if mode, err := (tailnet{Config{Host: m, Files: m}}).decide(context.Background()); err == nil {
		t.Errorf("decided %s without an answer", mode)
	}
}

func TestJoiningWithTheOperatorsOAuthClient(t *testing.T) {
	var asked map[string]any
	tokenCode, keyCode := 200, 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/oauth/token") {
			if id, secret, _ := r.BasicAuth(); id != "id" || secret != "s3" {
				t.Errorf("signed in as %s", id)
			}
			w.WriteHeader(tokenCode)
			io.WriteString(w, `{"access_token":"access"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Error("no access token")
		}
		_ = json.NewDecoder(r.Body).Decode(&asked)
		w.WriteHeader(keyCode)
		io.WriteString(w, `{"key":"once"}`)
	}))
	defer server.Close()
	m := &machine{files: map[string]string{bootstate.PayloadFile: "TAILSCALE_OAUTH_CLIENT_ID=id\nTAILSCALE_OAUTH_CLIENT_SECRET=s3\nTAILSCALE_OAUTH_TTL=30m\n"}}
	join := tailnet{Config{Host: m, Files: m, Client: server.Client(), API: server.URL}}
	if err := join.joinedApply(context.Background(), runs.Env{}); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 1 || m.calls[0] != "join once tag:server,tag:cluster" {
		t.Errorf("calls %v", m.calls)
	}
	create := asked["capabilities"].(map[string]any)["devices"].(map[string]any)["create"].(map[string]any)
	if create["reusable"] != false || asked["expirySeconds"] != 1800.0 {
		t.Errorf("asked for %v", asked)
	}
	for _, c := range []struct {
		token, key int
		want       runs.FailureKind
	}{{401, 200, runs.FailBroken}, {200, 400, runs.FailBroken}, {503, 200, runs.FailTransient}, {200, 429, runs.FailTransient}} {
		tokenCode, keyCode = c.token, c.key
		var failure *runs.Failure
		if err := join.joinedApply(context.Background(), runs.Env{}); !errors.As(err, &failure) || failure.Kind != c.want {
			t.Errorf("%d/%d gave %v", c.token, c.key, err)
		}
	}
	m.files[bootstate.PayloadFile] = ""
	if err := join.joinedApply(context.Background(), runs.Env{}); err == nil {
		t.Error("joined without credentials")
	}
}

func TestTailscaleIsInstalledOnlyWhenMissing(t *testing.T) {
	for err, want := range map[error]string{hostboot.ErrNoTailscale: "install start", errors.New("not running"): "start"} {
		m := &machine{err: err}
		if e := (tailnet{Config{Host: m, Files: m}}).serviceApply(context.Background(), runs.Env{}); e != nil {
			t.Fatal(e)
		}
		if got := strings.Join(m.calls, " "); got != want {
			t.Errorf("%v: %s", err, got)
		}
	}
}
