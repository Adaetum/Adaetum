package artifacts

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/githubapi"
)

// workflowWeights say how much of the whole stage each workflow is worth, roughly
// its duration: iso-build is most of the wait. A workflow not listed here is not
// tracked.
var workflowWeights = map[string]float64{"ks-worker.yml": 1, "ks-publish.yml": 1, "iso-build.yml": 5}

// isoStepWeights are the iso-build steps' shares of one leg, roughly their seconds on
// a real run, so a long step moves the bar further than a short one. A step missing
// from here counts 1. They are names in .github/workflows/iso-build.yml; a test
// keeps the two in step.
var isoStepWeights = map[string]float64{
	"Set up job": 1, "Checkout": 3, "Cache pip": 1, "Install dependencies": 8,
	"Validate generated kickstarts": 1, "Resolve KS template + golden ISO key": 1,
	"Install go-task": 2, "Restore golden ISO cache": 20, "Resolve golden ISO path": 1,
	"Prepare required Gum console dependency": 1, "Download golden ISO (if missing)": 40,
	"Build ISO variant": 60, "Upload ISO to R2": 15,
	"Post Restore golden ISO cache": 1, "Post Cache pip": 1, "Post Checkout": 1, "Complete job": 1,
}

// weighting is how a workflow's steps are valued. Unweighted workflows count every
// step as 1.
type weighting struct {
	steps map[string]float64
	// job estimates a job whose steps GitHub has not listed yet (a queued matrix
	// leg), so the total does not grow when it starts.
	job float64
}

func weightingFor(file string) weighting {
	if file != "iso-build.yml" {
		return weighting{job: 1}
	}
	total := 0.0
	for _, w := range isoStepWeights {
		total += w
	}
	return weighting{steps: isoStepWeights, job: total}
}

func (w weighting) of(step string) float64 {
	if v, ok := w.steps[step]; ok {
		return v
	}
	return 1
}

// stepProgress is how far a step that reports its own progress has got.
type stepProgress func(ctx context.Context, file string, runID int64, job githubapi.Job) (step string, fraction float64)

// tracker turns the steps GitHub reports for each workflow run into one measured
// fraction for the stage. A step that reports its own progress (a download) fills
// only its own weight; a workflow that has not been dispatched counts as zero, so
// the bar does not jump when a later one joins; and the value never goes backwards.
type tracker struct {
	ui  engine.UI
	sub stepProgress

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

func newTracker(ui engine.UI, sub stepProgress) *tracker {
	t := &tracker{ui: ui, sub: sub, runs: map[string]*runProgress{}}
	for file := range workflowWeights {
		t.runs[file] = &runProgress{}
	}
	return t
}

func (t *tracker) add(file string, id int64) {
	t.mu.Lock()
	t.runs[file].id = id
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
	type live struct {
		file string
		id   int64
	}
	var active []live
	for file, r := range t.runs {
		if !r.done && r.id != 0 {
			active = append(active, live{file, r.id})
		}
	}
	t.mu.Unlock()
	for _, l := range active {
		jobs, err := gh.Jobs(ctx, repo, l.id)
		if err != nil {
			continue
		}
		fraction, current := weightedFraction(jobs, weightingFor(l.file), func(job githubapi.Job) (string, float64) {
			if t.sub == nil {
				return "", 0
			}
			return t.sub(ctx, l.file, l.id, job)
		})
		t.mu.Lock()
		t.runs[l.file].fraction, t.runs[l.file].current = fraction, current
		t.mu.Unlock()
	}
	t.report()
}

// weightedFraction is the weight of finished steps, plus the share of a running step
// that reports its own progress, over the weight of all steps. A run is held just
// under 1 until GitHub marks it completed, because only completion proves success.
func weightedFraction(jobs []githubapi.Job, w weighting, sub func(githubapi.Job) (string, float64)) (float64, string) {
	done, total, current := 0.0, 0.0, ""
	for _, j := range jobs {
		if len(j.Steps) == 0 {
			total += w.job
			if j.Status == "completed" {
				done += w.job
			}
			continue
		}
		for _, s := range j.Steps {
			weight := w.of(s.Name)
			total += weight
			switch s.Status {
			case "completed":
				done += weight
			case "in_progress":
				if current == "" {
					current = s.Name
				}
				if name, f := sub(j); name == s.Name {
					done += weight * math.Min(1, math.Max(0, f))
				}
			}
		}
	}
	if total == 0 {
		return 0, ""
	}
	return math.Min(0.99, done/total), current
}

func (t *tracker) report() {
	t.mu.Lock()
	sum, weights, label := 0.0, 0.0, ""
	for file, r := range t.runs {
		sum += workflowWeights[file] * r.fraction
		weights += workflowWeights[file]
		if !r.done && r.current != "" && (label == "" || file == "iso-build.yml") {
			label = fmt.Sprintf("%s: %s", file[:len(file)-len(".yml")], r.current)
		}
	}
	fraction := sum / weights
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
