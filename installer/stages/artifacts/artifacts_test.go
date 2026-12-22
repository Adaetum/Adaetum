package artifacts

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/envfile"
	"github.com/Adaetum/Adaetum/installer/githubapi"
	"github.com/Adaetum/Adaetum/installer/sys"
	"golang.org/x/crypto/nacl/box"
)

const (
	repo    = "alice/Adaetum-cluster"
	ghToken = "gho_secrettoken"
)

// githubServer plays GitHub: environments, encrypted secrets, repository metadata,
// workflow dispatch and runs.
type githubServer struct {
	mu          sync.Mutex
	secrets     map[string]string // name -> scope
	envMissing  bool
	pushAllowed bool
	failing     map[string]bool // workflow file -> conclude "failure"
	runs        map[string][]int64
	next        int64
	fileOf      map[int64]string
	dispatches  []string
	isoInputs   map[string]string
	completed   map[string]bool
	logs        map[string][]byte
	corruptRead bool
}

func newGitHub(t *testing.T) (*githubServer, githubapi.Client) {
	pub, _, _ := box.GenerateKey(rand.Reader)
	g := &githubServer{secrets: map[string]string{}, pushAllowed: true, failing: map[string]bool{}, runs: map[string][]int64{}, fileOf: map[int64]string{}, completed: map[string]bool{}, logs: map[string][]byte{}, next: 100}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		p := r.URL.Path
		switch {
		case p == "/logs" && r.Method == http.MethodPost:
			if r.Header.Get("x-ks-token") != "ks-shared" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			body, _ := io.ReadAll(r.Body)
			if len(body) == 0 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			key := "logs/" + r.URL.Query().Get("host") + "/" + r.URL.Query().Get("file")
			g.logs[key] = body
			w.WriteHeader(http.StatusOK)
		case p == "/logs" && r.Method == http.MethodGet:
			if r.Header.Get("x-ks-token") != "ks-shared" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			prefix := "logs/" + r.URL.Query().Get("host") + "/" + r.URL.Query().Get("name_prefix")
			keys := make([]string, 0)
			for key := range g.logs {
				if strings.HasPrefix(key, prefix) {
					keys = append(keys, key)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"keys": keys})
		case strings.HasPrefix(p, "/logs/") && r.Method == http.MethodGet:
			if r.Header.Get("x-ks-token") != "ks-shared" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			key := strings.TrimPrefix(p, "/")
			body, ok := g.logs[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if g.corruptRead {
				body = []byte("corrupt")
			}
			w.Write(body)
		case r.Method == http.MethodPut && strings.Contains(p, "/environments/") && !strings.Contains(p, "/secrets/"):
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(p, "/secrets/public-key"):
			if g.envMissing && strings.Contains(p, "/environments/") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprintf(w, `{"key":%q,"key_id":"k"}`, base64.StdEncoding.EncodeToString(pub[:]))
		case r.Method == http.MethodPut && strings.Contains(p, "/secrets/"):
			scope := "repo"
			if strings.Contains(p, "/environments/") {
				scope = "env"
			}
			g.secrets[p[strings.LastIndex(p, "/")+1:]] = scope
			w.WriteHeader(http.StatusCreated)
		case p == "/repos/"+repo:
			fmt.Fprintf(w, `{"full_name":%q,"permissions":{"push":%t}}`, repo, g.pushAllowed)
		case r.Method == http.MethodPost && strings.HasSuffix(p, "/dispatches"):
			file := strings.Split(p, "/")[len(strings.Split(p, "/"))-2]
			if file == "ks-publish.yml" && !g.failing["ks-worker.yml"] && !g.completed["ks-worker.yml"] {
				t.Errorf("ks-publish.yml was dispatched before ks-worker.yml completed")
			}
			g.next++
			g.runs[file] = append([]int64{g.next}, g.runs[file]...)
			g.fileOf[g.next] = file
			g.dispatches = append(g.dispatches, file)
			if file == "iso-build.yml" {
				var body struct{ Inputs map[string]string }
				json.NewDecoder(r.Body).Decode(&body)
				g.isoInputs = body.Inputs
			}
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(p, "/runs"):
			file := strings.Split(p, "/")[len(strings.Split(p, "/"))-2]
			var items []string
			for _, id := range g.runs[file] {
				items = append(items, fmt.Sprintf(`{"id":%d}`, id))
			}
			fmt.Fprintf(w, `{"workflow_runs":[%s]}`, strings.Join(items, ","))
		case strings.Contains(p, "/actions/runs/"):
			var id int64
			fmt.Sscanf(p[strings.LastIndex(p, "/")+1:], "%d", &id)
			g.completed[g.fileOf[id]] = true
			conclusion := "success"
			if g.failing[g.fileOf[id]] {
				conclusion = "failure"
			}
			json.NewEncoder(w).Encode(map[string]string{"status": "completed", "conclusion": conclusion, "html_url": "https://example/run"})
		default:
			t.Errorf("unexpected GitHub call: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return g, githubapi.Client{Token: ghToken, Base: srv.URL, Sleep: func(time.Duration) {}}
}

const isoKey = "rocky10/Rocky-10.2-x86_64-minimal-embedded-selector-rocky10.iso"

func fixture(t *testing.T) (*Step, *engine.Env, *sys.Fake, *githubServer) {
	root := t.TempDir()
	g, client := newGitHub(t)
	envfile.Write(filepath.Join(root, ".env"), [][2]string{
		{"R2_ENDPOINT", "https://acct.r2.cloudflarestorage.com"}, {"R2_BUCKET", "iso"},
		{"R2_ACCESS_KEY_ID", "r2-key-id"}, {"R2_SECRET_ACCESS_KEY", "r2-secret-value"},
		{"CLOUDFLARE_API_TOKEN", "cfat_x"}, {"GITHUB_SYNC_TOKEN", ghToken}, {"BOOTSTRAP_BACKUP_PASSPHRASE", "pass"},
		{"KS_BASE_URL", client.Base}, {"KS_SHARED_TOKEN", "ks-shared"},
		{"ARGOCD_GITHUB_REPO_URL", "https://github.com/" + repo + ".git"}, {"ARGOCD_GITHUB_USERNAME", "alice"},
	})
	cache, err := cacheBuster(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := envfile.Upsert(filepath.Join(root, ".env"), "BOOTSTRAP_RUNTIME_ENV_CACHE_BUSTER", cache); err != nil {
		t.Fatal(err)
	}
	recovery, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	f := &sys.Fake{Rules: []sys.Rule{
		{Prefix: "git config --get remote.origin.url", Result: sys.Result{Stdout: "https://github.com/" + repo + ".git\n"}},
		{Prefix: "git rev-parse --abbrev-ref HEAD", Result: sys.Result{Stdout: "main\n"}},
		{Prefix: "git diff", Result: sys.Result{}},
		{Prefix: "git ls-remote", Result: sys.Result{Stdout: "abc\tHEAD\n"}},
		{Prefix: "rclone cat cluster_r2:iso/builds/", Result: sys.Result{Stdout: `{"key":"` + isoKey + `","size":9,"sha256":"ab"}`}},
		{Prefix: "rclone lsjson cluster_r2:iso/" + isoKey, Result: sys.Result{Stdout: `[{"Size":9}]`}},
		{Prefix: "rclone lsjson", Result: sys.Result{Stdout: "[]"}},
		{Prefix: "rclone copyto", Result: sys.Result{}},
		{Prefix: "rclone cat cluster_r2:iso/recovery/", Result: sys.Result{Stdout: string(recovery)}},
		{Prefix: "task ", Result: sys.Result{}},
	}}
	s := New(f, root)
	s.GH = func(string) githubapi.Client { return client }
	s.Sleep = func(time.Duration) {}
	env := &engine.Env{}
	env.SetSecret("github_token", ghToken)
	env.SetValue("media_arch", "x86_64")
	return s, env, f, g
}

func TestTheWholeStagePublishesAndAllWorkflowsSucceed(t *testing.T) {
	s, env, f, g := fixture(t)
	if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"ks-worker.yml", "ks-publish.yml", "iso-build.yml"} {
		found := false
		for _, d := range g.dispatches {
			found = found || d == file
		}
		if !found {
			t.Errorf("%s was not triggered", file)
		}
	}
	if g.secrets["BOOTSTRAP_BACKUP_PASSPHRASE"] != "env" || g.secrets["R2_BUCKET"] != "env" {
		t.Errorf("secrets were not synced to the environment: %v", g.secrets)
	}
	if _, ok := g.secrets["GITEA_PUSH_MIRROR_TOKEN"]; ok {
		t.Error("an empty value was synced")
	}
	if !f.Ran("rclone copyto") || !f.Ran("task bundle:publish:external") {
		t.Errorf("a step did not run: %v", f.Calls)
	}
	if f.Ran("task build-iso") {
		t.Error("the installer was built locally")
	}
	if env.Value("installer_key_x86_64") != isoKey {
		t.Errorf("the verified installer was not recorded: %q", env.Value("installer_key_x86_64"))
	}
	if !f.Ran("rclone copyto "+filepath.Join(s.Root, ".env")+" cluster_r2:iso/recovery/setup-") || !f.Ran("rclone cat cluster_r2:iso/recovery/setup-") {
		t.Error("setup recovery copy was not uploaded and verified")
	}
	if body := g.logs["logs/setup-probe/delivery-probe.log"]; !strings.HasPrefix(string(body), "adaetum log-delivery probe ") {
		t.Fatalf("Worker/R2 delivery probe was not written: %q", body)
	}
}

// The media is built on GitHub, so task init:dev has to reach it as a workflow input.
func TestOnlyDevelopmentSetupAsksForMediaWithACheckoutBuiltAgent(t *testing.T) {
	for setting, want := range map[string]string{"": "", "1": "true"} {
		t.Setenv("ADAETUM_DEV_AGENT", setting)
		s, env, _, g := fixture(t)
		if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
			t.Fatal(err)
		}
		if got := g.isoInputs["dev_agent"]; got != want || g.isoInputs["arches"] == "" {
			t.Errorf("ADAETUM_DEV_AGENT=%q dispatched iso-build with %v", setting, g.isoInputs)
		}
	}
}

func TestWorkerLogDeliveryCheckRejectsWrongReadback(t *testing.T) {
	s, env, _, g := fixture(t)
	g.corruptRead = true
	if err := s.Apply(context.Background(), env, engine.Headless{}); err == nil || !strings.Contains(err.Error(), "did not match") {
		t.Fatalf("err = %v", err)
	}
}

func TestRecoveryBackupFailsWhenReadbackDiffers(t *testing.T) {
	s, env, f, _ := fixture(t)
	f.Rules = append([]sys.Rule{{Prefix: "rclone cat cluster_r2:iso/recovery/", Result: sys.Result{Stdout: "wrong data"}}}, f.Rules...)
	if err := s.Apply(context.Background(), env, engine.Headless{}); err == nil || !strings.Contains(err.Error(), "could not be verified") {
		t.Fatalf("expected recovery verification failure, got %v", err)
	}
}

func TestNoCredentialIsEverOnACommandLine(t *testing.T) {
	s, env, f, _ := fixture(t)
	if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
		t.Fatal(err)
	}
	for _, call := range f.Calls {
		for _, secret := range []string{ghToken, "r2-secret-value", "r2-key-id", "cfat_x"} {
			if strings.Contains(call, secret) {
				t.Errorf("%q appeared on a command line: %s", secret, call)
			}
		}
	}
	// rclone got its credentials through the environment.
	sawR2 := false
	for i, call := range f.Calls {
		if strings.HasPrefix(call, "rclone") {
			for _, e := range f.Envs[i] {
				sawR2 = sawR2 || e == "RCLONE_CONFIG_CLUSTER_R2_SECRET_ACCESS_KEY=r2-secret-value"
			}
		}
	}
	if !sawR2 {
		t.Error("rclone was not given its credentials through the environment")
	}
}

func TestAWorkflowFailureFailsTheStageAfterTheOthersRun(t *testing.T) {
	s, env, _, g := fixture(t)
	g.failing["iso-build.yml"] = true
	err := s.Apply(context.Background(), env, engine.Headless{})
	if err == nil || !strings.Contains(err.Error(), "iso-build.yml") {
		t.Fatalf("err = %v", err)
	}
	if len(g.dispatches) != 3 {
		t.Fatal("a failing workflow stopped the others from being triggered")
	}
}

func TestAFailedWorkerWorkflowIsToleratedOnceTheBundleIsUploaded(t *testing.T) {
	s, env, _, g := fixture(t)
	g.failing["ks-worker.yml"] = true
	if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
		t.Fatalf("the worker failure was not tolerated after a verified bundle upload: %v", err)
	}
}

func TestAFailedWorkerWorkflowCountsWhenTheBundleFailed(t *testing.T) {
	s, env, f, g := fixture(t)
	g.failing["ks-worker.yml"] = true
	f.Rules = append([]sys.Rule{{Prefix: "task bundle:publish:external", Result: sys.Result{ExitCode: 1}}}, f.Rules...)
	if err := s.Apply(context.Background(), env, engine.Headless{}); err == nil {
		t.Fatal("expected the worker failure to count when the bundle was not uploaded")
	}
}

func TestATokenWithoutPushAccessStopsBeforeAnythingIsPublished(t *testing.T) {
	s, env, f, g := fixture(t)
	g.pushAllowed = false
	err := s.Apply(context.Background(), env, engine.Headless{})
	if err == nil || !strings.Contains(err.Error(), "push access") {
		t.Fatalf("err = %v", err)
	}
	if f.Ran("task bundle") || len(g.dispatches) != 0 {
		t.Fatal("something was published after the credential check failed")
	}
}

func TestSecretsFallBackToTheRepositoryWhenEnvironmentsAreUnavailable(t *testing.T) {
	s, env, _, g := fixture(t)
	g.envMissing = true
	if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
		t.Fatal(err)
	}
	if g.secrets["R2_BUCKET"] != "repo" {
		t.Fatalf("scope = %q, want a repo-level fallback", g.secrets["R2_BUCKET"])
	}
}

func TestAnInvalidBucketNameIsRefusedBeforeSyncing(t *testing.T) {
	_, client := newGitHub(t)
	_, err := syncSecrets(context.Background(), client, repo, "Prod", map[string]string{"R2_BUCKET": "Bad_Bucket!"})
	if err == nil || !strings.Contains(err.Error(), "R2_BUCKET") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingEarlierOutputsAreNamed(t *testing.T) {
	s, env, _, _ := fixture(t)
	os.Remove(filepath.Join(s.Root, ".env"))
	if err := s.Apply(context.Background(), env, engine.Headless{}); err == nil || !strings.Contains(err.Error(), ".env") {
		t.Fatalf("err = %v", err)
	}
}

func TestCacheBusterHashesTheRuntimeEnvWhenPresentAndOtherwiseDotEnv(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, ".env"), []byte("A=1\nBOOTSTRAP_RUNTIME_ENV_CACHE_BUSTER=old\nB=2\n"), 0o600)
	a, err := cacheBuster(root)
	if err != nil || len(a) != 16 {
		t.Fatalf("%q %v", a, err)
	}
	// Its own previous value must not change the result.
	os.WriteFile(filepath.Join(root, ".env"), []byte("A=1\nBOOTSTRAP_RUNTIME_ENV_CACHE_BUSTER=different\nB=2\n"), 0o600)
	if b, _ := cacheBuster(root); b != a {
		t.Fatalf("the buster depends on its own value: %s vs %s", a, b)
	}
	os.MkdirAll(filepath.Join(root, "dist"), 0o755)
	os.WriteFile(filepath.Join(root, "dist", "bootstrap-runtime.env"), []byte("payload"), 0o644)
	if c, _ := cacheBuster(root); c == a {
		t.Fatal("the runtime payload was ignored")
	}
}

func TestAnArchitectureThisRunDidNotBuildFailsTheStage(t *testing.T) {
	s, env, f, _ := fixture(t)
	env.SetValue("media_arch", "both")
	f.Rules = append([]sys.Rule{{Prefix: "rclone cat cluster_r2:iso/builds/", Result: sys.Result{ExitCode: 1}}}, f.Rules...)
	err := s.Apply(context.Background(), env, engine.Headless{})
	if err == nil || !strings.Contains(err.Error(), "did not publish an installer") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnInstallerThatDoesNotMatchTheRunMarkerFailsTheStage(t *testing.T) {
	s, env, f, _ := fixture(t)
	f.Rules = append([]sys.Rule{{Prefix: "rclone lsjson cluster_r2:iso/" + isoKey, Result: sys.Result{Stdout: `[{"Size":4}]`}}}, f.Rules...)
	err := s.Apply(context.Background(), env, engine.Headless{})
	if err == nil || !strings.Contains(err.Error(), "does not match this run's build") {
		t.Fatalf("err = %v", err)
	}
}
