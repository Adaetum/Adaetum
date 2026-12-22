package firstboot

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/hostboot"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/delivery"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// machine is a fake host: its files, its Tailscale, and the units that run the bundle's
// steps. What it does not fake is the bundle, which is really downloaded and unpacked.
type machine struct {
	t *testing.T

	mu      sync.Mutex
	route   bool
	files   map[string][]byte
	dirs    map[string]fs.FileMode
	secrets int // files written under the temporary secrets directory

	joined bool
	peers  []hostboot.Peer

	running string          // the unit in progress
	polls   int             // how many more times it is seen running
	hang    map[string]bool // steps that never end by themselves
	kill    map[string]bool // steps that end without leaving a result
	exits   map[string]int  // exit codes other than 0
	started []string        // every step started, in order
	env     map[string]string

	bundleDir string
	server    *httptest.Server
	published []byte // the payload
	archive   []byte
}

func newMachine(t *testing.T) *machine {
	m := &machine{
		t: t, route: true, files: map[string][]byte{}, dirs: map[string]fs.FileMode{},
		hang: map[string]bool{}, kill: map[string]bool{}, exits: map[string]int{},
		bundleDir: filepath.Join(t.TempDir(), "ansible-runner"),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/payload", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-ks-token") != "shared" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		w.Write(m.published)
	})
	mux.HandleFunc("/bundle", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		w.Write(m.archive)
	})
	mux.HandleFunc("/api/v2/oauth/token", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"access_token":"a"}`) })
	mux.HandleFunc("/api/v2/tailnet/-/keys", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"key":"k"}`) })
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	m.files[bootstate.SettingsFile] = []byte(fmt.Sprintf("BOOTSTRAP_RUNTIME_ENV_URL=\"%s/payload\"\nBOOTSTRAP_SHARED_TOKEN=\"shared\"\nTAILSCALE_OAUTH_CLIENT_ID=\"id\"\nKS_BREAKGLASS=\"auto\"\n", m.server.URL))
	m.publish("one")
	return m
}

// publish makes a bundle with content in it, and a payload that names it.
func (m *machine) publish(content string) {
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for name, body := range map[string]string{
		"ansible/ansible-scripts/bundle-bootstrap":                  "#!/bin/bash\n",
		"ansible/ansible-scripts/bootstrap/prepare-runner-host.sh":  "",
		"ansible/ansible-scripts/bootstrap/finish-first-boot.sh":    "",
		"ansible/ansible-scripts/bootstrap/Phase-60/run-phase60.sh": content,
	} {
		_ = archive.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		_, _ = archive.Write([]byte(body))
	}
	_ = archive.Close()
	_ = zipped.Close()
	sum := sha256.Sum256(out.Bytes())
	m.mu.Lock()
	defer m.mu.Unlock()
	m.archive = out.Bytes()
	m.published = []byte(fmt.Sprintf(`BOOTSTRAP_BACKUP_PASSPHRASE=pass
BOOTSTRAP_BACKUP_TO_R2=1
BOOTSTRAP_BACKUP_URL=https://bootstrap.example.cloud/backup
ARGOCD_GITHUB_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789
GITEA_SEED_SOURCE_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz9876543210
TAILSCALE_OAUTH_CLIENT_SECRET=s
BOOTSTRAP_BUNDLE_URL=%s/bundle
BOOTSTRAP_BUNDLE_SHA256=%s
`, m.server.URL, hex.EncodeToString(sum[:])))
}

func (m *machine) HasDefaultRoute(context.Context) (bool, error)     { return m.route, nil }
func (m *machine) ClockSynchronized(context.Context) (bool, bool)    { return true, true }
func (m *machine) FreeBytes(context.Context, string) (uint64, error) { return 100 << 30, nil }

func (m *machine) Tailnet(context.Context) (hostboot.Tailnet, error) {
	return hostboot.Tailnet{Running: m.joined, Settled: true, Peers: m.peers}, nil
}
func (m *machine) InstallTailscale(context.Context) error { return nil }
func (m *machine) StartTailscale(context.Context) error   { return nil }
func (m *machine) JoinTailnet(context.Context, string, []string) error {
	m.joined = true
	return nil
}
func (m *machine) UseExitNode(context.Context, string, bool) error          { return nil }
func (m *machine) ExitNodeActive(context.Context) (bool, error)             { return true, nil }
func (m *machine) SetUpDebugUser(context.Context, hostboot.DebugUser) error { return nil }
func (m *machine) ClusterReady(context.Context, bool) bool                  { return true }

func (m *machine) StartStep(_ context.Context, step string, env map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running != "" {
		m.t.Errorf("%s was started while %s is running", step, m.running)
	}
	m.running, m.polls, m.env = step, 3, env
	m.started = append(m.started, step)
	return nil
}

func (m *machine) RunningStep(context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running == "" || m.hang[m.running] {
		return m.running, nil
	}
	if m.polls--; m.polls > 0 {
		return m.running, nil
	}
	m.end()
	return "", nil
}

// end finishes the running step the way the bundle's script would.
func (m *machine) end() {
	step, exit := m.running, m.exits[m.running]
	m.running = ""
	if m.kill[step] {
		return
	}
	if exit == 0 && step == "phase99" {
		for _, gone := range []string{bootstate.SettingsFile, bootstate.PayloadFile} {
			delete(m.files, gone)
		}
		for name := range m.files {
			if strings.HasPrefix(name, "/var/lib/bootstrap-secrets") {
				delete(m.files, name)
			}
		}
	}
	if exit == 0 && step == "finish" {
		delete(m.files, bootstate.SettingsFile)
		delete(m.files, bootstate.PayloadFile)
		m.files[bootstate.DoneFile] = nil
	}
	m.files[m.env["BOOTSTRAP_RESULT_FILE"]] = []byte(fmt.Sprintf("run=%s\nexit=%d\nbundle=%s\n", m.env["BOOTSTRAP_RUN_ID"], exit, m.env["BOOTSTRAP_RESULT_BUNDLE"]))
}

type info struct {
	name string
	size int64
	mode fs.FileMode
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.mode.IsDir() }
func (i info) Sys() any           { return nil }

func (m *machine) MkdirAll(p string, mode fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dirs[p] = mode
	return nil
}
func (m *machine) Stat(p string) (fs.FileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mode, ok := m.dirs[p]; ok {
		return info{path.Base(p), 0, mode | fs.ModeDir}, nil
	}
	if data, ok := m.files[p]; ok {
		return info{path.Base(p), int64(len(data)), 0o600}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrNotExist}
}
func (m *machine) Read(p string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(p, bootstate.BundleDir); ok {
		return os.ReadFile(m.bundleDir + rest)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if data, ok := m.files[p]; ok {
		return append([]byte(nil), data...), nil
	}
	return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
}
func (m *machine) WriteAtomic(p string, data []byte, _ fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[p] = append([]byte(nil), data...)
	if strings.HasPrefix(p, "/var/lib/bootstrap-secrets") {
		m.secrets++
	}
	return nil
}
func (m *machine) Remove(p string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, p)
	return nil
}

func (m *machine) parts() Machine {
	return Machine{
		Facts: m, Boot: m, Files: m, TailscaleAPI: m.server.URL,
		Random: func(n int) ([]byte, error) { return make([]byte, n), nil },
		Source: delivery.Source{Files: m, Steps: m, Client: m.server.Client(), Dir: m.bundleDir},
	}
}

// take returns what was started since the last call.
func (m *machine) take() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := strings.Join(m.started, " ")
	m.started = nil
	return out
}

// clk moves forward when something sleeps, so a wait that should stall actually reaches
// its stall window instead of polling forever.
type clk struct {
	mu   sync.Mutex
	now  time.Time
	hold func() bool // time stands still while this is true
}

func (c *clk) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}
func (c *clk) Sleep(ctx context.Context, d time.Duration) error {
	if c.hold != nil && c.hold() {
		<-ctx.Done()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
	return nil
}

func newManager(t *testing.T, journal runs.Journal, hold func() bool, register ...*runs.Procedure) *runs.Manager {
	t.Helper()
	mgr, err := runs.NewManager(runs.Options{
		Journal: journal, Clock: &clk{now: time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC), hold: hold},
		Policy: runs.Policy{PollEvery: time.Second, StallAfter: 10 * time.Second, Ceiling: time.Hour},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)
	for _, p := range register {
		if err := mgr.Register(p); err != nil {
			t.Fatalf("%s is malformed: %v", p.Name, err)
		}
	}
	return mgr
}

func (m *machine) manager(journal runs.Journal) *runs.Manager {
	m.t.Helper()
	whole, err := New(m.parts())
	if err != nil {
		m.t.Fatal(err)
	}
	return newManager(m.t, journal, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.hang[m.running]
	}, whole)
}

func start(t *testing.T, mgr *runs.Manager, req runs.StartRequest) runs.Snapshot {
	t.Helper()
	if req.Procedure == "" {
		req.Procedure, req.Approved = Name, []string{BurnStep}
	}
	id, err := mgr.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return wait(mgr, id)
}

func wait(mgr *runs.Manager, id string) runs.Snapshot {
	_ = mgr.Wait(context.Background(), id)
	snap, _ := mgr.Get(id)
	return snap
}

func retry(t *testing.T, mgr *runs.Manager, snap runs.Snapshot) runs.Snapshot {
	t.Helper()
	if err := mgr.Retry(context.Background(), snap.RunID, "test"); err != nil {
		t.Fatal(err)
	}
	return wait(mgr, snap.RunID)
}

func want(t *testing.T, snap runs.Snapshot, state runs.State, step string) {
	t.Helper()
	if snap.State != state || snap.FailedStep != step {
		t.Fatalf("got %s at %q (%s), want %s at %q", snap.State, snap.FailedStep, snap.Detail, state, step)
	}
}

const everything = "prepare-host bundle-ansible-core bundle-inventory bundle-phase10-tooling phase10 bundle-playbook phase40 phase50 phase60 phase70 phase90 phase99 finish"

func TestFirstBootRunsEveryChunkInOrderOnAHealthyMachine(t *testing.T) {
	m := newMachine(t)
	snap := start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{})
	want(t, snap, runs.StateSucceeded, "")
	var chunks []string
	for _, step := range snap.Steps {
		if step.State != runs.StepDone {
			t.Errorf("%s is %s", step.Name, step.State)
		}
		chunk, _, _ := strings.Cut(step.Name, "/")
		chunks = append(chunks, chunk)
	}
	if got := strings.Join(slices.Compact(chunks), " "); got != "host-readiness runtime-payload intake tailnet bundle local-secrets phases" {
		t.Errorf("chunks ran as %s", got)
	}
	if got := m.take(); got != everything {
		t.Errorf("steps ran as\n%s\nwant\n%s", got, everything)
	}
	if m.env["BOOTSTRAP_BREAKGLASS"] != "1" {
		t.Error("an empty tailnet should make this machine create the cluster")
	}
}

func TestFirstBootAgainDoesNothing(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	want(t, start(t, mgr, runs.StartRequest{}), runs.StateSucceeded, "")
	m.take()
	before := m.secrets
	want(t, start(t, mgr, runs.StartRequest{}), runs.StateSucceeded, "")
	if got := m.take(); got != "" || m.secrets != before {
		t.Fatalf("a finished machine ran %q and wrote %d secrets", got, m.secrets-before)
	}
}

// This is the reason first boot moved into the agent.
func TestAFixIsPublishedAndTheRunContinuesFromTheStepThatFailed(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	m.exits["phase60"] = 1
	failed := start(t, mgr, runs.StartRequest{})
	want(t, failed, runs.StateFailed, "phases/handoff")
	if !strings.Contains(failed.Detail, "/var/log/bootstrap-phases/phase60.log") {
		t.Errorf("the failure does not say where the log is: %s", failed.Detail)
	}
	m.take()
	secrets := m.secrets

	want(t, retry(t, mgr, failed), runs.StateFailed, "phases/handoff")
	if got := m.take(); got != "phase60" {
		t.Errorf("with nothing new published a retry ran %q", got)
	}

	m.publish("fixed")
	delete(m.exits, "phase60")
	want(t, retry(t, mgr, failed), runs.StateSucceeded, "")
	if got := m.take(); got != "prepare-host bundle-inventory phase10 phase60 phase70 phase90 phase99 finish" {
		t.Errorf("after the fix it ran %q", got)
	}
	if m.secrets != secrets {
		t.Error("continuing made the secrets again")
	}
	if code, _ := os.ReadFile(m.bundleDir + "/ansible/ansible-scripts/bootstrap/Phase-60/run-phase60.sh"); string(code) != "fixed" {
		t.Errorf("the installed script is %q", code)
	}
}

func TestAReplacedAgentFindsTheRunningStepAgain(t *testing.T) {
	m := newMachine(t)
	journal := &runs.MemoryJournal{}
	m.hang["bundle-playbook"] = true
	old := m.manager(journal)
	id, err := old.Start(context.Background(), runs.StartRequest{Procedure: Name, Approved: []string{BurnStep}})
	if err != nil {
		t.Fatal(err)
	}
	for running := ""; running != "bundle-playbook"; time.Sleep(time.Millisecond) {
		running, _ = m.RunningStep(context.Background())
	}
	old.Close()
	m.publish("new code, which must wait")

	m.mu.Lock()
	delete(m.hang, "bundle-playbook")
	m.polls = 8 // still running when the new agent looks
	m.mu.Unlock()
	mgr := m.manager(journal)
	if err := mgr.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	want(t, wait(mgr, id), runs.StateSucceeded, "")
	if got := m.take(); got != everything {
		t.Errorf("steps ran as\n%s\nwant each once", got)
	}
}

func TestAMachineThatFindsAClusterJoinsIt(t *testing.T) {
	m := newMachine(t)
	m.peers = []hostboot.Peer{{Tags: []string{"tag:rocky10", "tag:server", "tag:cluster"}}}
	want(t, start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{}), runs.StateSucceeded, "")
	if got := m.take(); got != "prepare-host bundle-ansible-core bundle-inventory bundle-phase10-tooling phase10 bundle-playbook finish" {
		t.Errorf("a joining machine ran %q", got)
	}
	if m.env["BOOTSTRAP_BREAKGLASS"] != "0" {
		t.Error("the bundle was told to create a cluster")
	}
}

func TestCreatingTheClusterIsNotReconsideredWhenAnotherServerAppears(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	m.exits["bundle-playbook"] = 2
	failed := start(t, mgr, runs.StartRequest{})
	want(t, failed, runs.StateFailed, "phases/cluster")
	m.peers = []hostboot.Peer{{Tags: []string{"tag:server", "tag:cluster"}}}
	delete(m.exits, "bundle-playbook")
	want(t, retry(t, mgr, failed), runs.StateSucceeded, "")
	if bootstate.ReadMode(m) != bootstate.Start {
		t.Fatal("it turned into a joining machine")
	}
}

func TestAStepThatWasKilledIsNotTakenForSuccess(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	m.kill["phase50"] = true
	failed := start(t, mgr, runs.StartRequest{})
	want(t, failed, runs.StateFailed, "phases/control-pair")
	delete(m.kill, "phase50")
	want(t, retry(t, mgr, failed), runs.StateSucceeded, "")
}

func TestASealedOpenBaoWaitsForAPerson(t *testing.T) {
	m := newMachine(t)
	m.exits["phase40"] = 3
	snap := start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{})
	want(t, snap, runs.StateNeedsHuman, "phases/openbao")
	if snap.Code != runs.CodeSealed {
		t.Errorf("code %s", snap.Code)
	}
}

func TestTheCredentialsAreNeverRemovedWithoutApproval(t *testing.T) {
	m := newMachine(t)
	snap := start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{Procedure: Name})
	want(t, snap, runs.StateNeedsHuman, BurnStep)
	if strings.Contains(m.take(), "phase99") || bootstate.Closing(m) {
		t.Fatal("the destructive step ran")
	}
}

func TestSecretsAreNotMadeAgainOnceTheyHaveBeenDestroyed(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	m.exits["finish"] = 1
	failed := start(t, mgr, runs.StartRequest{})
	want(t, failed, runs.StateFailed, "phases/finish")
	before := m.secrets
	m.take()
	delete(m.exits, "finish")
	want(t, retry(t, mgr, failed), runs.StateSucceeded, "")
	if got := m.take(); got != "finish" || m.secrets != before {
		t.Fatalf("it ran %q and wrote %d secrets", got, m.secrets-before)
	}
}

func TestAFinishedStepCanBeRunAgainOnRequestAndOnlyOnce(t *testing.T) {
	m := newMachine(t)
	mgr := m.manager(&runs.MemoryJournal{})
	m.exits["phase60"] = 1
	want(t, start(t, mgr, runs.StartRequest{}), runs.StateFailed, "phases/handoff")
	m.take()
	again := runs.StartRequest{Procedure: Name, Approved: []string{BurnStep}, Inputs: map[string]string{"redo": "openbao"}}
	failed := start(t, mgr, again)
	if got := m.take(); got != "phase40 phase60" {
		t.Errorf("redo ran %q", got)
	}
	retry(t, mgr, failed)
	if got := m.take(); got != "phase60" {
		t.Errorf("a retry repeated the redo: %q", got)
	}
	again.Inputs = map[string]string{"redo": "opnbao"}
	want(t, start(t, mgr, again), runs.StateFailed, "phases/prepare-host")
}

func TestAnEarlyFailureStopsTheLaterChunksAndCreatesNothing(t *testing.T) {
	m := newMachine(t)
	m.published = []byte("BOOTSTRAP_BACKUP_TO_R2=0\n") // intake will reject this
	want(t, start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{}), runs.StateFailed, "intake/payload-contract")
	if m.secrets != 0 || m.joined || m.take() != "" {
		t.Fatal("something ran after intake failed")
	}
}

func TestAMachineWithNoRouteStopsBeforeAnythingElse(t *testing.T) {
	m := newMachine(t)
	m.route = false
	snap := start(t, m.manager(&runs.MemoryJournal{}), runs.StartRequest{})
	want(t, snap, runs.StateFailed, "host-readiness/network")
	if snap.Failure != runs.FailStalled {
		t.Errorf("failure %s", snap.Failure)
	}
}

func TestEachChunkRunsAloneAfterTheOnesBeforeIt(t *testing.T) {
	// Each run has a manager of its own, so nothing passes between chunks in memory.
	m := newMachine(t)
	for _, chunk := range Chunks(m.parts()) {
		req := runs.StartRequest{Procedure: chunk.Name}
		if chunk.Name == "phases" {
			req.Approved = []string{"burn"}
		}
		snap := start(t, newManager(t, &runs.MemoryJournal{}, nil, chunk), req)
		if snap.State != runs.StateSucceeded {
			t.Fatalf("%s alone: %s at %s: %s", chunk.Name, snap.State, snap.FailedStep, snap.Detail)
		}
	}
}

func TestTheChunksAndTheWholeCanBeRegisteredTogether(t *testing.T) {
	m := newMachine(t)
	whole, err := New(m.parts())
	if err != nil {
		t.Fatal(err)
	}
	mgr := newManager(t, &runs.MemoryJournal{}, nil, append(Chunks(m.parts()), whole)...)
	if len(mgr.Procedures()) != 8 {
		t.Fatalf("%d procedures", len(mgr.Procedures()))
	}
}

// The step names are a contract between two languages: a name the bundle does not know
// would only be found out on a machine that is half installed.
func TestTheBundleKnowsEveryStepTheAgentAsksFor(t *testing.T) {
	script, err := os.ReadFile("../../../../../ansible/ansible-scripts/bundle-bootstrap")
	if err != nil {
		t.Skip("the bundle is not beside this checkout")
	}
	_, list, _ := strings.Cut(string(script), `case "${BOOTSTRAP_STEP}" in`)
	list, _, _ = strings.Cut(list, ") ;;")
	known := strings.Split(strings.TrimSpace(list), "|")
	if got := strings.Join(known, " "); got != everything {
		t.Errorf("the bundle accepts\n%s\nthe agent runs\n%s", got, everything)
	}
}
