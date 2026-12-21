package artifacts

import (
	"context"
	"fmt"
	"sync"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/githubapi"
)

// tracker turns the steps GitHub reports for each workflow run into one measured
// fraction for the stage. A workflow that has not been dispatched counts as zero, so
// the bar does not jump when a later run joins, and the value never goes backwards
// when a matrix adds jobs.
type tracker struct {
	ui       engine.UI
	expected int

	mu       sync.Mutex
	runs     map[string]*runProgress
	reported float64
}

type runProgress struct {
	id       int64
	fraction float64
	current  string
	done     bool
}

func newTracker(ui engine.UI, expected int) *tracker {
	return &tracker{ui: ui, expected: expected, runs: map[string]*runProgress{}}
}

func (t *tracker) add(file string, id int64) {
	t.mu.Lock()
	t.runs[file] = &runProgress{id: id}
	t.mu.Unlock()
}

// skip counts a workflow that will never run as finished, so it cannot hold the bar
// below 100%.
func (t *tracker) skip(file string) {
	t.mu.Lock()
	t.runs[file] = &runProgress{done: true, fraction: 1}
	t.mu.Unlock()
}

// finish marks a run completed, successfully or not: it is no longer moving.
func (t *tracker) finish(file string) {
	t.mu.Lock()
	if r := t.runs[file]; r != nil {
		r.done, r.fraction = true, 1
	}
	t.mu.Unlock()
	t.report()
}

// refresh reads the steps of every run still in flight and reports the new total.
func (t *tracker) refresh(ctx context.Context, gh githubapi.Client, repo string) {
	t.mu.Lock()
	var active []string
	for file, r := range t.runs {
		if !r.done {
			active = append(active, file)
		}
	}
	t.mu.Unlock()
	for _, file := range active {
		t.mu.Lock()
		id := t.runs[file].id
		t.mu.Unlock()
		jobs, err := gh.Jobs(ctx, repo, id)
		if err != nil {
			continue
		}
		fraction, current := stepFraction(jobs)
		t.mu.Lock()
		t.runs[file].fraction, t.runs[file].current = fraction, current
		t.mu.Unlock()
	}
	t.report()
}

// stepFraction is completed steps over all steps. A job that has not started has no
// steps yet, so it counts as one unfinished unit. A run is held just under 1 until
// GitHub marks it completed, because only completion proves it succeeded.
func stepFraction(jobs []githubapi.Job) (float64, string) {
	done, total, current := 0, 0, ""
	for _, j := range jobs {
		if len(j.Steps) == 0 {
			total++
			if j.Status == "completed" {
				done++
			}
			continue
		}
		for _, s := range j.Steps {
			total++
			switch s.Status {
			case "completed":
				done++
			case "in_progress":
				if current == "" {
					current = s.Name
				}
			}
		}
	}
	if total == 0 {
		return 0, ""
	}
	f := float64(done) / float64(total)
	if f > 0.99 {
		f = 0.99
	}
	return f, current
}

func (t *tracker) report() {
	t.mu.Lock()
	sum, label := 0.0, ""
	for file, r := range t.runs {
		sum += r.fraction
		if !r.done && r.current != "" && (label == "" || file == "iso-build.yml") {
			label = fmt.Sprintf("%s: %s", file[:len(file)-len(".yml")], r.current)
		}
	}
	fraction := sum / float64(t.expected)
	// Only move forward, and only when a whole percent changes: the window and the
	// terminal should not be redrawn for noise.
	if fraction < t.reported+0.01 && fraction < 1 || fraction <= t.reported {
		t.mu.Unlock()
		return
	}
	t.reported = fraction
	t.mu.Unlock()
	if label == "" {
		label = "Waiting for GitHub Actions"
	}
	t.ui.Report(engine.Event{StepID: stepID, Kind: engine.Percent, Fraction: fraction, Message: fmt.Sprintf("%d%% · %s", int(fraction*100), label)})
}
