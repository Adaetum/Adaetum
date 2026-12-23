package screen

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

const secret = "hunter2"

func screenOf(change func(*Source)) *Screen {
	source := Source{
		Hostname: func() string { return "node-1" }, Addresses: func() []string { return []string{"https://10.0.0.5:28443"} },
		Installing: func() bool { return false }, Run: func() (runs.Snapshot, bool) { return runs.Snapshot{}, false },
		Workloads: func(context.Context) ([]inspect.Workload, error) { return nil, errors.New("no cluster") },
		Collect:   func(context.Context) inspect.Report { return inspect.Report{} }, Now: time.Now,
		Finished: func() time.Time { return time.Time{} },
		Refresh:  func(_ context.Context, last inspect.Report) (inspect.Report, error) { return last, nil },
		Load:     func() (inspect.Load, bool) { return inspect.Load{}, false },
	}
	change(&source)
	return &Screen{Source: source}
}

func ask(t *testing.T, s *Screen, path string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "http://127.0.0.1:28480"+path, nil))
	if recorder.Code != 200 || !strings.HasSuffix(recorder.Body.String(), "</html>\n") {
		t.Fatalf("%s: %d, an unfinished page: %s", path, recorder.Code, recorder.Body)
	}
	return recorder.Body.String()
}

func wants(t *testing.T, body string, words ...string) {
	t.Helper()
	for _, word := range words {
		if !strings.Contains(body, word) {
			t.Errorf("the page does not say %q:\n%s", word, body)
		}
	}
}

func steps(state runs.StepState, names ...string) (out []runs.StepStatus) {
	for _, name := range names {
		out = append(out, runs.StepStatus{Name: name, State: state})
	}
	return out
}

func installing(run runs.Snapshot) *Screen {
	return screenOf(func(source *Source) {
		source.Installing = func() bool { return true }
		source.Run = func() (runs.Snapshot, bool) { return run, true }
		source.Now = func() time.Time { return run.Started.Add(18 * time.Minute) }
		source.Collect = func(context.Context) inspect.Report {
			panic("the cluster was read while it is still being built")
		}
	})
}

func TestDuringFirstBootItShowsTheStageAndNotTheDetail(t *testing.T) {
	run := runs.Snapshot{State: runs.StateRunning, Started: time.Now(), Steps: steps(runs.StepDone, "host-readiness/network", "phases/a-new-step")}
	run.Steps = append(run.Steps, runs.StepStatus{Name: "phases/cluster", State: runs.StepDone},
		runs.StepStatus{Name: "phases/cluster-ready", State: runs.StepWaiting, Detail: secret, Code: runs.CodeImagePulling})
	run.Steps = append(run.Steps, steps(runs.StepPending, "phases/openbao")...)
	body := ask(t, installing(run), "/")
	wants(t, body, "<strong>Build the cluster · </strong>Downloading an image</p>", "60% done", "width:60%", `Running for <span class="tick">18m 00s</span>`, "Stage 2 of 3", "icon working", `<div id="game"></div>`)
	if strings.Contains(body, secret) || strings.Contains(body, "a-new-step") {
		t.Error("free text or an unknown step reached the screen")
	}
	// The unknown step counts towards the stage before it, so that stage is still done.
	if got := stagesOf(run); len(got) != 3 || got[0].State != "done" || len(got[0].steps) != 2 || got[2].State != "pending" {
		t.Errorf("got %+v", got)
	}
}

func TestAStoppedInstallSaysWhyAndWhatHappensNext(t *testing.T) {
	failed := runs.StepStatus{Name: "phases/openbao", State: runs.StepFailed, Code: runs.CodeSealed, Failure: runs.FailBroken, Detail: secret}
	run := runs.Snapshot{
		State: runs.StateFailed, Started: time.Now(), FailedStep: failed.Name, Detail: secret, Inputs: map[string]string{"x": secret},
		Steps: append(steps(runs.StepDone, "phases/cluster"), failed),
	}
	run.Finished = run.Started.Add(17 * time.Minute)
	body := ask(t, installing(run), "/")
	wants(t, body, "The install stopped at", ">Secure the secrets</h2>", "Something needs fixing · OpenBao is sealed.", "It continues from here once this is fixed.", "Step: phases/openbao", `Ran for <span class="tick">17m 00s</span>`)
	if strings.Contains(body, secret) {
		t.Error("free text reached the screen")
	}
	if strings.Contains(body, `id="game"`) {
		t.Error("the game is still there when someone is needed")
	}
	run.Code = runs.CodeRetries
	wants(t, ask(t, installing(run), "/"), "It will try again by itself.")
	run.State = runs.StateNeedsHuman
	wants(t, ask(t, installing(run), "/"), "The install is waiting for you at", "It continues from here once this is fixed.")
}

func workload(namespace, name string, ready, desired int) inspect.Workload {
	return inspect.Workload{Namespace: namespace, Name: name, Ready: ready, Desired: desired}
}

func TestItNamesTheAppsThatAreStarting(t *testing.T) {
	step := runs.StepStatus{Name: "phases/applications", State: runs.StepWaiting, Code: runs.CodeStarting}
	run := runs.Snapshot{State: runs.StateRunning, Started: time.Now(), Steps: append(steps(runs.StepDone, "phases/cluster"), step)}
	middle := -1
	up := []inspect.Workload{workload("openbao", "openbao", 1, 1), workload("argocd", "argocd-server", 1, 1), workload("gitea", "gitea", 0, 0), workload("shop", secret, 0, 1)}
	for _, test := range []struct {
		want  string
		found []inspect.Workload
	}{
		{"Bringing up the apps and checking them", nil}, // also when the cluster cannot be asked
		{"Bringing up the apps and checking them · 2 apps running", up},
		{"Starting Gitea · 2 apps running", append(slices.Clone(up), workload("gitea", "gitea-postgresql", 1, 1), workload("gitea", "gitea", 0, 1))},
		{"Starting Authentik and Prometheus", []inspect.Workload{workload("observability", "kube-prometheus-stack-operator", 0, 1), workload("authentik", "authentik-worker", 0, 1)}},
		{"Starting OpenBao, Argo CD and 2 more", []inspect.Workload{workload("gitea", "a", 0, 1), workload("authentik", "a", 0, 1), workload("argocd", "a", 0, 1), workload("openbao", "a", 0, 1)}},
	} {
		if got := install(run, test.found, time.Now(), &middle).Note; got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
	run.State, run.FailedStep = runs.StateFailed, step.Name
	if got := install(run, []inspect.Workload{workload("authentik", "authentik-worker", 0, 1)}, time.Now(), &middle).Stopped.NotUp; got != "Authentik" {
		t.Errorf("a stopped install does not say what had not come up: %q", got)
	}
}

func TestItSaysHowLongTheWholeInstallStillTakes(t *testing.T) {
	start := time.Now()
	run := runs.Snapshot{State: runs.StateRunning, Started: start.Add(-time.Hour), Steps: []runs.StepStatus{
		{Name: "phases/openbao", State: runs.StepDone, Started: start.Add(-12 * time.Minute)},
		{Name: "phases/control-pair", State: runs.StepDone, Started: start},
		{Name: "phases/handoff", State: runs.StepApplying, Started: start.Add(5 * time.Minute)},
		{Name: "phases/applications", State: runs.StepPending},
		{Name: "phases/finish", State: runs.StepPending},
	}}
	middle := -1
	left := func(after time.Duration) string { return install(run, nil, start.Add(after), &middle).Left }
	// Deployments take 8 minutes, the apps 15 and the end 1. What is behind it does not count.
	for after, want := range map[time.Duration]string{
		0: "About 25 min left", 6 * time.Minute: "About 20 min left",
		10 * time.Minute: "About 15 min left", 13 * time.Minute: "Slower than usual",
	} {
		if got := left(after); got != want {
			t.Errorf("after %s: got %q, want %q", after, got, want)
		}
	}
	run.Steps[2].State, run.Steps[3].State = runs.StepDone, runs.StepDone
	if got := left(0); got != "About 1 min left" {
		t.Errorf("at the end it says %q", got)
	}
	run.State = runs.StateFailed
	if got := left(0); got != "" {
		t.Errorf("a stopped install says %q", got)
	}
}

func TestTheClusterIsAskedOnlyOnceThereCanBeOne(t *testing.T) {
	asked := make(chan struct{}, 10)
	run := runs.Snapshot{State: runs.StateRunning, Started: time.Now(), Steps: append(steps(runs.StepWaiting, "phases/tools"), steps(runs.StepPending, "phases/cluster")...)}
	s := installing(run)
	s.Run = func() (runs.Snapshot, bool) { return run, true }
	s.Workloads = func(context.Context) ([]inspect.Workload, error) {
		asked <- struct{}{}
		return []inspect.Workload{workload("calico-system", "calico-node", 0, 1)}, nil
	}
	ask(t, s, "/")
	if len(asked) > 0 {
		t.Fatal("asked before there was a cluster")
	}
	run.Steps = append(steps(runs.StepDone, "phases/tools"), steps(runs.StepApplying, "phases/cluster")...)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(ask(t, s, "/"), "Starting the network") {
		if time.Now().After(deadline) {
			t.Fatal("what starts was never shown")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(asked) != 1 {
		t.Fatalf("the cluster was asked %d times", len(asked))
	}
}

func TestTheWheelTurnsOnceWhenAStageIsFinished(t *testing.T) {
	run := runs.Snapshot{State: runs.StateRunning, Steps: steps(runs.StepPending, "host-readiness/network", "tailnet/joined", "phases/cluster")}
	middle := -1
	see := func(moved bool, distance, before int) {
		t.Helper()
		view := install(run, nil, time.Now(), &middle)
		want := place(distance, "") + place(before, "-before")
		if got := string(view.Stages[2].Place); view.Moved != moved || got != want {
			t.Errorf("moved %v, the last stage at %s, want %v and %s", view.Moved, got, moved, want)
		}
	}
	see(false, 2, 2) // the first page has nothing to come from
	run.Steps[0].State = runs.StepDone
	see(true, 1, 2)
	see(false, 1, 1)
	run.Steps[1].State, run.Steps[2].State = runs.StepDone, runs.StepDone
	see(true, 0, 1)
	see(false, 0, 0) // everything is done, and the last one stays in the middle
}

func TestTheRunningTimeMovesWithTheClock(t *testing.T) {
	start := time.Date(2026, 12, 22, 13, 4, 5, 900_000_000, time.UTC)
	for after, want := range map[time.Duration]string{
		-time.Minute: "0s", 100 * time.Millisecond: "1s", 65 * time.Second: "1m 05s", 26*time.Hour + 3*time.Second: "26h 00m 03s",
	} {
		if got := stopwatch(start, start.Add(after)); got != want {
			t.Errorf("after %s: %q, want %q", after, got, want)
		}
	}
	wants(t, ask(t, screenOf(func(source *Source) { source.Now = func() time.Time { return start } }), "/"), `<span class="tick">01:04:05 PM</span>`)
}

func TestBeforeTheFirstRunItStillSaysItIsInstalling(t *testing.T) {
	wants(t, ask(t, screenOf(func(source *Source) { source.Installing = func() bool { return true } }), "/"), "Getting ready to install", "node-1")
}

func example(t *testing.T) (report inspect.Report) {
	t.Helper()
	read(t, "testdata/report.json", &report)
	return report
}

func read(t *testing.T, path string, into any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// The full interface's answer to the same report, written by .validator/validate-screen-rules.mjs.
func TestItJudgesAReportAsTheFullInterfaceDoes(t *testing.T) {
	var want struct {
		Attention []item
		Apps      []card
	}
	read(t, "testdata/answer.json", &want)
	report := example(t)
	if got := attention(report); !reflect.DeepEqual(got, want.Attention) {
		t.Errorf("what needs attention:\n got %+v\nwant %+v", got, want.Attention)
	}
	got := appCards(report.RKE2)
	for i := range got {
		got[i].system = false // only decides the order
	}
	if !reflect.DeepEqual(got, want.Apps) {
		t.Errorf("apps:\n got %+v\nwant %+v", got, want.Apps)
	}
}

func monitoring(report inspect.Report) *Screen {
	s := screenOf(func(source *Source) {
		source.Now = func() time.Time { return report.CollectedAt.Add(20 * time.Second) }
	})
	s.report.value, s.report.readAt = &report, s.Now()
	return s
}

func TestEveryTabIsAPageOfItsOwn(t *testing.T) {
	s := monitoring(example(t))
	wants(t, ask(t, s, "/"), `<a href="/" class="active">Overview</a>`, `<a href="/?tab=apps">Apps</a>`, "things need attention",
		"2 of 3 servers ready", ">Servers<", "Low on resources", "91% · 29 GiB of 32 GiB", "To manage this server, open <strong>https://10.0.0.5:28443</strong> on another device.")
	wants(t, ask(t, s, "/?tab=apps"), `class="active">Apps</a>`, "Fewer copies running than wanted", ">photos<", "Working")
	wants(t, ask(t, s, "/?tab=storage"), `class="active">Storage</a>`, "This server&#39;s disks", "41% · 41 GiB of 100 GiB", "photos · 200Gi", "Waiting for storage")
	wants(t, ask(t, s, "/?tab=nonsense"), `class="active">Overview</a>`)
}

func TestTheDisplayIsSentEverySecond(t *testing.T) {
	server := httptest.NewServer(monitoring(example(t)).Handler())
	defer server.Close()
	answer, err := http.Get(server.URL + "/live?tab=apps")
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	pages, start := bufio.NewReader(answer.Body), time.Now()
	for range 3 {
		page, err := pages.ReadString(0)
		if err != nil {
			t.Fatal(err)
		}
		wants(t, page, `class="active">Apps</a>`, "</html>\n\x00")
	}
	if took := time.Since(start); took < time.Second || took > 3*time.Second {
		t.Errorf("three pages took %s", took)
	}
}

func TestAServerWithoutAClusterDoesNotSayAllIsWell(t *testing.T) {
	report := example(t)
	report.RKE2, report.Host.FailedUnits = inspect.RKE2{}, nil
	wants(t, ask(t, monitoring(report), "/"), "The cluster can&#39;t be seen from here", "26%", "56% · 18 GiB of 32 GiB")
	report.Metrics = nil
	wants(t, ask(t, monitoring(report), "/"), "could not be read")
	wants(t, ask(t, monitoring(report), "/?tab=apps"), "No apps can be seen from this server.")
}

func TestNamesFromTheClusterCannotBecomeMarkup(t *testing.T) {
	report := inspect.Report{}
	report.RKE2.Nodes = []inspect.Node{{Name: "<script>x</script>"}}
	if body := ask(t, monitoring(report), "/"); strings.Contains(body, "<script>") {
		t.Fatal(body)
	}
}

func TestAfterFirstBootASlowReportNeverHoldsUpTheScreen(t *testing.T) {
	release := make(chan struct{})
	reads := make(chan struct{}, 10)
	s := screenOf(func(source *Source) {
		source.Collect = func(context.Context) inspect.Report {
			reads <- struct{}{}
			<-release
			report := inspect.Report{CollectedAt: time.Now(), Host: inspect.Host{Hostname: "node-1"}, Errors: []string{secret}}
			report.RKE2.Nodes = []inspect.Node{{Name: "node-1", Ready: true}}
			report.RKE2.Pods = []inspect.Pod{{Namespace: "shop", Name: "p", Reason: secret, Calls: []string{secret}}}
			report.RKE2.ArgoApps = []inspect.ArgoApp{{Name: "a", Message: secret, Operation: secret}}
			report.RKE2.Certificates = []inspect.Certificate{{Name: "c", Message: secret}}
			report.RKE2.Events = []inspect.Event{{Message: secret}}
			return report
		}
	})
	for range 3 { // answers at once, and asks only once
		wants(t, ask(t, s, "/"), "Reading this server's state")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(ask(t, s, "/"), "shop") {
		if time.Now().After(deadline) {
			t.Fatal("the report never arrived")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for _, path := range []string{"/", "/?tab=apps", "/?tab=storage"} {
		if strings.Contains(ask(t, s, path), secret) {
			t.Errorf("free text reached %s", path)
		}
	}
	if len(reads) != 1 {
		t.Fatalf("the cluster was read %d times", len(reads))
	}
}

func TestItAnswersOnlyUnderItsOwnAddressAndOnlyToReads(t *testing.T) {
	handler := screenOf(func(*Source) {}).Handler()
	status := func(method, url string) int {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(method, url, nil))
		return recorder.Code
	}
	for url, want := range map[string]int{
		"http://127.0.0.1:28480/": 200, "http://localhost:28480/": 200, "http://[::1]:28480/": 200,
		"http://evil.example/": 403, "http://10.0.0.5:28480/": 403, "http://127.0.0.1:28480/api/v1/report": 404,
	} {
		if got := status("GET", url); got != want {
			t.Errorf("%s: %d, want %d", url, got, want)
		}
	}
	if status("POST", "http://127.0.0.1:28480/") == 200 {
		t.Error("a write was accepted")
	}
}

// The display program fetches only from this agent, so everything the page names must be here.
func TestEveryFileThePageNamesIsServed(t *testing.T) {
	s := screenOf(func(*Source) {})
	named := append(regexp.MustCompile(`(?:src|href)="([^"]+)"`).FindAllStringSubmatch(ask(t, s, "/"), -1),
		regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(string(stylesheet), -1)...)
	if len(named) < 2 {
		t.Fatalf("got %q", named)
	}
	for _, name := range named {
		recorder := httptest.NewRecorder()
		s.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "http://127.0.0.1:28480"+name[1], nil))
		if recorder.Code != 200 || recorder.Body.Len() == 0 {
			t.Errorf("%s: %d", name[1], recorder.Code)
		}
	}
}

// TestPreview is for working on the page, not a test. It serves example states until stopped:
//
//	SCREEN_PREVIEW=127.0.0.1:28480 go test ./internal/screen -run TestPreview -timeout 0
//
// Open http://127.0.0.1:28480/watch. Its buttons open /as/run, /as/next, /as/fail, /as/monitor,
// /as/calm and /as/settling, which change what is shown. / is the page as the display program first gets it.
func TestPreview(t *testing.T) {
	address := os.Getenv("SCREEN_PREVIEW")
	if address == "" {
		t.Skip("SCREEN_PREVIEW is not set")
	}
	report := example(t)
	started, state, at := time.Now().Add(-18*time.Minute), "run", 4
	busy := 0.0 // changes with every page, as a real processor does
	run := func() (runs.Snapshot, bool) {
		out := runs.Snapshot{State: runs.StateRunning, Started: started}
		for i, stage := range stageList {
			for _, name := range stage.prefixes {
				step := runs.StepStatus{Name: name, State: runs.StepDone}
				if i > at {
					step.State = runs.StepPending
				} else if i == at {
					step.State = runs.StepApplying
				}
				out.Steps = append(out.Steps, step)
			}
		}
		if state == "fail" {
			out.State, out.FailedStep, out.Finished = runs.StateFailed, "phases/cluster", started.Add(17*time.Minute)
			for i := range out.Steps {
				if out.Steps[i].Name == out.FailedStep {
					out.Steps[i].State, out.Steps[i].Failure, out.Steps[i].Code = runs.StepFailed, runs.FailBroken, runs.CodeNetwork
				}
			}
		}
		return out, true
	}
	handler := screenOf(func(source *Source) {
		source.Installing, source.Run = func() bool { return state != "monitor" && state != "calm" && state != "settling" }, run
		source.Finished = func() time.Time {
			if state == "settling" {
				return time.Now().Add(-time.Minute)
			}
			return time.Time{}
		}
		source.Hostname = func() string { return "node-a" } // one of the example's servers, so it is live
		source.Load = func() (inspect.Load, bool) {
			busy = math.Mod(busy+0.37, 0.7)
			load := inspect.Load{Processor: 0.1 + busy, MemoryUsed: 9 << 30, MemTotal: 23 << 30, Model: "Intel Xeon Gold 6248"}
			// SCREEN_CORES, SCREEN_SOCKETS and SCREEN_STICKS show how another machine looks.
			many := func(name string, normal int) int {
				if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
					return n
				}
				return normal
			}
			for i := range many("SCREEN_CORES", 8) {
				load.Cores = append(load.Cores, inspect.Core{Socket: i * many("SCREEN_SOCKETS", 1) / many("SCREEN_CORES", 8), Share: math.Mod(busy+0.23*float64(i), 1)})
			}
			for i := range many("SCREEN_STICKS", 2) {
				load.Sticks = append(load.Sticks, inspect.Stick{Bytes: []uint64{16 << 30, 8 << 30}[i%2], Type: "DDR5"})
			}
			return load, true
		}
		// The apps come up in the order of their stages; the last one started is not up yet.
		source.Workloads = func(context.Context) ([]inspect.Workload, error) {
			var out []inspect.Workload
			for i, app := range known[:min(max(at-3, 0)*5, len(known))] {
				ready := 1
				if i >= (at-3)*5-2 && at < len(stageList)-1 {
					ready = 0
				}
				out = append(out, inspect.Workload{Namespace: app.namespace, Name: app.prefix + "-main", Ready: ready, Desired: 1})
			}
			return out, nil
		}
		source.Collect = func(context.Context) inspect.Report {
			if report.CollectedAt = time.Now(); state != "calm" {
				return report
			}
			calm := inspect.Report{CollectedAt: report.CollectedAt} // one server without problems
			calm.RKE2.Nodes = []inspect.Node{{Name: "node-a", Ready: true}}
			for _, app := range known {
				calm.RKE2.Workloads = append(calm.RKE2.Workloads, inspect.Workload{Namespace: app.namespace, Name: app.prefix, Ready: 1, Desired: 1})
			}
			return calm
		}
	}).Handler()
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	mux.HandleFunc("GET /watch", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "testdata/watch.html")
	})
	mux.HandleFunc("GET /as/{state}", func(w http.ResponseWriter, r *http.Request) {
		if state = r.PathValue("state"); state == "next" {
			state, at = "run", (at+1)%len(stageList)
		}
		http.Redirect(w, r, "/", http.StatusFound)
	})
	t.Fatal(http.ListenAndServe(address, mux))
}

func TestTheProcessorAndMemoryOfThisServerAreLive(t *testing.T) {
	node := func(name string) inspect.Node {
		return inspect.Node{Name: name, Ready: true, HasUsage: true, UsageCPUMillis: 100, AllocatableCPUMillis: 1000, UsageMemoryBytes: 1, AllocatableMemoryBytes: 10}
	}
	load := inspect.Load{Processor: 0.42, MemoryUsed: 6 << 30, MemTotal: 8 << 30}
	report := inspect.Report{RKE2: inspect.RKE2{Nodes: []inspect.Node{node("node-1"), node("node-2")}}}
	servers := monitor(report, &load, "node-1", "", "", time.Now()).Overview.Servers
	if got := servers[0].Meters; got[0].Percent != 42 || got[1].Percent != 75 {
		t.Errorf("this server shows %+v, not what the kernel says now", got)
	}
	if got := servers[1].Meters; got[0].Percent != 10 || got[1].Percent != 10 {
		t.Errorf("the other server shows %+v, not its own numbers", got)
	}
	if got := monitor(inspect.Report{}, &load, "node-1", "", "", time.Now()).Overview.Servers; len(got) != 1 || got[0].Meters[0].Percent != 42 {
		t.Errorf("a server that cannot see the cluster shows %+v", got)
	}
}

func TestEveryCoreAndStickIsShownUnlessTheSimpleStyleIsChosen(t *testing.T) {
	load := inspect.Load{Processor: 0.4, MemoryUsed: 6 << 30, MemTotal: 23 << 30, Model: "Example 9",
		Cores: []inspect.Core{{Share: 0.7}, {Share: 0.1}}, Sticks: []inspect.Stick{{Bytes: 16 << 30, Type: "DDR5"}, {Bytes: 8 << 30}}}
	report := example(t)
	screenWith := func(load inspect.Load) *Screen {
		s := monitoring(report)
		s.Hostname, s.Load = func() string { return "node-a" }, func() (inspect.Load, bool) { return load, true }
		return s
	}
	s := screenWith(load)
	detailed := ask(t, s, "/")
	wants(t, detailed, "2 cores", `<i style="width:40%">`, "<b></b><b></b></div>", `<span>16 GB</span>`, `<span>8 GB</span>`,
		"Example 9", "DDR5",
		"6 GB used of 24 GB", `href="/?style=simple">Simple view</a>`, `<a href="/?tab=apps">`)
	// The display program fills the bars it finds with ".bar i" in the order of these.
	if fills, bars := strings.Count(detailed, `<i style="width:`), strings.Count(detailed, `<div class="bar `); fills != bars {
		t.Errorf("%d fills in %d bars", fills, bars)
	}
	plain := ask(t, s, "/?style=simple")
	wants(t, plain, "26% · 6.0 GiB of 23 GiB", `href="/">Detailed view</a>`, `<a href="/?tab=apps&amp;style=simple">Apps</a>`)
	if strings.Contains(plain, `class="outline`) {
		t.Error("the simple style shows cores or sticks")
	}
	load.Cores, load.Sticks = nil, nil
	if body := ask(t, screenWith(load), "/"); strings.Contains(body, `class="outline`) || strings.Contains(body, "Simple view") {
		t.Error("a machine that does not tell its parts offers a style that shows them")
	}
}

func TestCoresAreOnTheirProcessor(t *testing.T) {
	cores := func(sockets ...int) (load inspect.Load) {
		for _, socket := range sockets {
			load.Cores = append(load.Cores, inspect.Core{Socket: socket, Share: float64(socket) / 4})
		}
		return load
	}
	for _, test := range []struct {
		load inspect.Load
		want int
	}{{cores(0, 0), 1}, {cores(0, 1, 0, 1), 2}, {cores(0, 1, 2, 3), 1}, {cores(0), 1}} {
		shown, total := processors(test.load), 0
		for at, p := range shown {
			total += len(p.Cores)
			if test.want == 2 && p.Percent != 25*at {
				t.Errorf("processor %d is %d%% busy, not as its own cores", at, p.Percent)
			}
		}
		if len(shown) != test.want || total != len(test.load.Cores) {
			t.Errorf("%v shows %d processors with %d cores", test.load.Cores, len(shown), total)
		}
	}
}

func TestOneServerIsNamedOnceUnlessItHasATrouble(t *testing.T) {
	report := inspect.Report{RKE2: inspect.RKE2{Nodes: []inspect.Node{{Name: "node-a", Ready: true}}}}
	page := func() string {
		s := monitoring(report)
		s.Hostname = func() string { return "node-a" }
		return ask(t, s, "/")
	}
	if body := page(); strings.Count(body, "node-a") != 1 || strings.Contains(body, ">Servers<") || strings.Contains(body, "badge") {
		t.Error("the page says things about its only server twice")
	}
	report.RKE2.Nodes[0].Cordoned = true
	wants(t, page(), "Set aside")
}

func TestCoresGetTheMostRoom(t *testing.T) {
	for n, want := range map[int]int{1: 1, 4: 2, 6: 2, 8: 3, 16: 4, 32: 6, 64: 8, 128: 11} {
		if got := columns(n); got != want {
			t.Errorf("%d cores in %d columns, want %d", n, got, want)
		}
	}
}

func TestTheRestIsReadEveryFewSeconds(t *testing.T) {
	now := time.Unix(1000, 0)
	var whole, quick int
	var broken error
	s := screenOf(func(source *Source) {
		source.Now = func() time.Time { return now }
		source.Collect = func(context.Context) inspect.Report { whole++; return inspect.Report{CollectedAt: now} }
		source.Refresh = func(_ context.Context, last inspect.Report) (inspect.Report, error) {
			quick++
			if broken == nil {
				last.CollectedAt = now
			}
			return last, broken
		}
	})
	after := func(wait time.Duration, wantWhole, wantQuick int, age time.Duration) {
		t.Helper()
		now = now.Add(wait)
		s.latestReport()
		for reading := true; reading; time.Sleep(time.Millisecond) {
			s.report.mu.Lock()
			reading = s.report.reading
			s.report.mu.Unlock()
		}
		if got := now.Sub(s.report.newest().CollectedAt); whole != wantWhole || quick != wantQuick || got != age {
			t.Fatalf("%d whole and %d quick readings, %s old; want %d, %d, %s", whole, quick, got, wantWhole, wantQuick, age)
		}
	}
	after(0, 1, 0, 0)
	after(4*time.Second, 1, 0, 4*time.Second)
	after(time.Second, 1, 1, 0)
	after(5*time.Second, 1, 2, 0)
	broken = errors.New("the API server is away")
	after(5*time.Second, 1, 3, 5*time.Second) // says its real age
	after(20*time.Second, 2, 4, 0)            // and soon a whole report says what is wrong
	broken = nil
	after(5*time.Second, 2, 5, 0)
	after(2*time.Minute, 3, 5, 0)
}

func TestProblemsAreHeldBackWhileTheAppsStartForTheFirstTime(t *testing.T) {
	now, finished := time.Unix(100000, 0), time.Unix(100000, 0)
	broken := inspect.Report{CollectedAt: now, RKE2: inspect.RKE2{
		Nodes:     []inspect.Node{{Name: "node-1", Ready: true}},
		Workloads: []inspect.Workload{{Namespace: "shop", Name: "shop", Desired: 1}},
	}}
	s := screenOf(func(source *Source) {
		source.Now = func() time.Time { return now }
		source.Finished = func() time.Time { return finished }
	})
	s.report.value, s.report.readAt = &broken, now.Add(time.Hour) // nothing is read again
	const problem, settling = "1 app isn&#39;t working as expected", "Apps are finalizing rollout"
	for _, check := range []struct {
		since time.Duration
		says  string
		not   string
	}{
		{0, "in about 5 min", problem},
		{4*time.Minute + 59*time.Second, "in about 1 min", problem},
		{5 * time.Minute, problem, settling},
		{-time.Minute, problem, settling}, // the clock was set back
	} {
		now = finished.Add(check.since)
		body := ask(t, s, "/")
		wants(t, body, check.says, "0 of 1 app working")
		if strings.Contains(body, check.not) {
			t.Errorf("%s after first boot it says %q", check.since, check.not)
		}
	}
	now, finished = time.Unix(100000, 0), time.Time{}
	wants(t, ask(t, s, "/"), problem)
}
