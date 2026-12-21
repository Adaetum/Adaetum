package artifacts

import (
	"os"
	"strings"
	"testing"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/githubapi"
)

func job(name, status string, steps ...[2]string) githubapi.Job {
	j := githubapi.Job{Name: name, Status: status}
	for _, st := range steps {
		j.Steps = append(j.Steps, struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		}{Name: st[0], Status: st[1]})
	}
	return j
}

func none(githubapi.Job) (string, float64) { return "", 0 }

func TestAStepsShareIsItsWeightAndARunningStepFillsOnlyItsOwn(t *testing.T) {
	w := weighting{steps: map[string]float64{"a": 10, "b": 30, "c": 60}, job: 100}
	j := job("leg", "in_progress", [2]string{"a", "completed"}, [2]string{"b", "in_progress"}, [2]string{"c", "queued"})
	if f, cur := weightedFraction([]githubapi.Job{j}, w, none); f != 0.10 || cur != "b" {
		t.Fatalf("no detail: %v %q", f, cur)
	}
	// Half of a 30-weight step is 15 of 100, on top of the 10 already done.
	half := func(githubapi.Job) (string, float64) { return "b", 0.5 }
	if f, _ := weightedFraction([]githubapi.Job{j}, w, half); f != 0.25 {
		t.Fatalf("half way through b: %v", f)
	}
	// Detail that names a different step than the running one is ignored.
	stale := func(githubapi.Job) (string, float64) { return "a", 0.9 }
	if f, _ := weightedFraction([]githubapi.Job{j}, w, stale); f != 0.10 {
		t.Fatalf("stale detail counted: %v", f)
	}
}

func TestAnUnfinishedRunNeverReachesOneAndAQueuedLegCountsAsWork(t *testing.T) {
	w := weighting{steps: map[string]float64{"a": 1}, job: 1}
	if f, _ := weightedFraction([]githubapi.Job{job("x", "in_progress", [2]string{"a", "completed"})}, w, none); f != 0.99 {
		t.Fatalf("f = %v", f)
	}
	f, _ := weightedFraction([]githubapi.Job{job("x", "completed", [2]string{"a", "completed"}), job("y", "queued")}, w, none)
	if f != 0.5 {
		t.Fatalf("a queued leg was not counted: %v", f)
	}
}

type recorder struct {
	engine.Headless
	events []engine.Event
}

func (r *recorder) Report(e engine.Event) { r.events = append(r.events, e) }

func TestTrackerWeighsWorkflowsAndOnlyMovesForward(t *testing.T) {
	ui := &recorder{}
	tr := newTracker(ui, nil)
	tr.add("iso-build.yml", 1)
	tr.runs["iso-build.yml"].fraction = 0.5
	tr.report() // iso-build is 5 of 7 shares: 0.5 * 5/7
	if got := ui.events[0].Fraction; got < 0.357 || got > 0.358 {
		t.Fatalf("weighted total = %v", got)
	}
	tr.runs["iso-build.yml"].fraction = 0.1 // a matrix grew; the bar must not go back
	tr.report()
	tr.finish("iso-build.yml")
	if len(ui.events) != 2 || ui.events[1].Fraction != 5.0/7 {
		t.Fatalf("events = %+v", ui.events)
	}
}

// The weights name steps in the workflow. A renamed step would silently count as 1.
func TestEveryWeightedStepExistsInTheWorkflow(t *testing.T) {
	data, err := os.ReadFile("../../../.github/workflows/iso-build.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for name := range isoStepWeights {
		if strings.HasPrefix(name, "Post ") || name == "Set up job" || name == "Complete job" {
			continue // GitHub adds these itself
		}
		if !strings.Contains(text, "name: "+name+"\n") {
			t.Errorf("step %q is weighted but not in iso-build.yml", name)
		}
	}
}
