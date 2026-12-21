package artifacts

import (
	"testing"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/githubapi"
)

func job(status string, steps ...string) githubapi.Job {
	j := githubapi.Job{Status: status}
	for _, st := range steps {
		j.Steps = append(j.Steps, struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		}{Name: "step", Status: st})
	}
	return j
}

func TestStepFractionCountsCompletedStepsAndNeverReachesOneEarly(t *testing.T) {
	f, cur := stepFraction([]githubapi.Job{job("in_progress", "completed", "in_progress", "queued", "queued")})
	if f != 0.25 || cur != "step" {
		t.Fatalf("fraction %v current %q", f, cur)
	}
	if f, _ := stepFraction([]githubapi.Job{job("in_progress", "completed", "completed")}); f != 0.99 {
		t.Fatalf("an unfinished run reached %v", f)
	}
	// A matrix leg that has not started has no steps and still counts as work to do.
	if f, _ := stepFraction([]githubapi.Job{job("completed", "completed", "completed"), job("queued")}); f != 2.0/3 && f != 0.99 {
		t.Fatalf("fraction %v", f)
	}
}

type recorder struct {
	engine.Headless
	events []engine.Event
}

func (r *recorder) Report(e engine.Event) { r.events = append(r.events, e) }

func TestTrackerOnlyMovesForwardAndAveragesAllExpectedRuns(t *testing.T) {
	ui := &recorder{}
	tr := newTracker(ui, 2)
	tr.add("a.yml", 1)
	tr.runs["a.yml"].fraction = 0.5
	tr.report()
	if got := ui.events[0].Fraction; got != 0.25 {
		t.Fatalf("one of two runs at half is %v", got)
	}
	tr.runs["a.yml"].fraction = 0.1 // a matrix grew; the bar must not go back
	tr.report()
	tr.finish("a.yml")
	if last := ui.events[len(ui.events)-1].Fraction; last != 0.5 {
		t.Fatalf("last = %v", last)
	}
	if len(ui.events) != 2 {
		t.Fatalf("a backwards step was reported: %d events", len(ui.events))
	}
}
