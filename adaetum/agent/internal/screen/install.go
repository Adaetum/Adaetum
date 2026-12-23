package screen

import (
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// First boot has about thirty steps; a person across the room needs a handful. Each stage
// covers the steps whose names start with one of its prefixes (internal/procedures).
//
// usual is about how many minutes it takes the first time, or 0 if it is over at once. The
// numbers are from one virtual machine, so they tell someone whether to wait or to come back
// later, and no more than that.
var stageList = []struct {
	label, doing string
	usual        int
	prefixes     []string
}{
	{"Check this machine", "Checking the network, clock and disk", 0, []string{"host-readiness/"}},
	{"Get the settings", "Downloading this cluster's settings", 0, []string{"runtime-payload/", "intake/"}},
	{"Join Tailscale", "Joining the private network", 0, []string{"tailnet/"}},
	{"Get the installer", "Downloading and preparing the install steps", 0, []string{"bundle/", "local-secrets/", "phases/prepare-host", "phases/ansible", "phases/inventory", "phases/tools", "phases/profile-check"}},
	{"Build the cluster", "Installing Kubernetes, storage and networking", 5, []string{"phases/cluster"}},
	{"Secure the secrets", "Moving secrets into OpenBao", 12, []string{"phases/openbao"}},
	{"Start deployments", "Installing Argo CD and Gitea", 8, []string{"phases/control-pair", "phases/handoff"}},
	{"Start the apps", "Bringing up the apps and checking them", 15, []string{"phases/applications", "phases/reconcile"}},
	{"Finish and clean up", "Removing the temporary install secrets", 1, []string{"phases/burn", "phases/finish"}},
}

type stage struct {
	Label string
	// State is done, active, stopped or pending.
	State string
	// Place is where the stage is on the wheel, and where it was on the page before.
	Place template.CSS
	// note is why it stopped or what it waits for, if that is known; doing is what it does.
	note, doing string
	usual       time.Duration
	steps       []runs.StepStatus
}

// Here is whether this is the stage the install is at.
func (s stage) Here() bool { return s.State == "active" || s.State == "stopped" }

// timeLeft is about how long the rest of the install takes, or that the stage it is at takes
// clearly longer than usual: there is no telling then, and someone may want to look. A stage that
// was only half left when the run was tried again is timed from there.
func timeLeft(stages []stage, now time.Time) string {
	var left time.Duration
	for _, s := range stages {
		switch s.State {
		case "pending":
			left += s.usual
		case "active":
			var started time.Time
			for _, step := range s.steps {
				if !step.Started.IsZero() && (started.IsZero() || step.Started.Before(started)) {
					started = step.Started
				}
			}
			spent := time.Duration(0)
			if !started.IsZero() {
				spent = now.Sub(started)
			}
			if s.usual > 0 && spent > s.usual*3/2 {
				return "Slower than usual"
			}
			left += max(s.usual-spent, 0)
		}
	}
	// To five minutes while it is long: closer than that would only look exact.
	minutes := max(int(left.Round(time.Minute).Minutes()), 1)
	if minutes > 10 {
		minutes = (minutes + 2) / 5 * 5
	}
	return "About " + count(minutes) + " min left"
}

func stagesOf(run runs.Snapshot) []stage {
	all := make([]stage, len(stageList))
	last := 0
	for _, step := range run.Steps {
		// A step this page does not know yet belongs with the one before it, so it still counts.
		for i, known := range stageList {
			if hasAnyPrefix(step.Name, known.prefixes) {
				last = i
				break
			}
		}
		all[last].steps = append(all[last].steps, step)
	}
	var out []stage
	reached := false
	for i, s := range all {
		if len(s.steps) == 0 {
			continue
		}
		s.Label = stageList[i].label
		s.usual = time.Duration(stageList[i].usual) * time.Minute
		current := slices.IndexFunc(s.steps, func(step runs.StepStatus) bool { return step.State != runs.StepDone })
		switch {
		case current < 0:
			s.State = "done"
		case reached:
			s.State = "pending"
		default:
			reached = true
			s.State = "stopped"
			if run.State == runs.StateRunning {
				s.State = "active"
			}
			s.note, s.doing = stepNote(s.steps[current]), stageList[i].doing
		}
		out = append(out, s)
	}
	return out
}

// wheel is how a stage looks by its distance from the one the install is at, which is in the
// middle and the largest: how far away in rem, its size, and how visible. Those further than
// the last one wait there unseen, so they have somewhere to come from.
var wheel = []struct{ away, size, visible float64 }{
	{0, 1, 1}, {4.2, .74, .8}, {7.3, .6, .62}, {9.8, .5, .34}, {11.8, .42, 0},
}

func place(distance int, suffix string) string {
	at, side := wheel[min(max(distance, -distance), len(wheel)-1)], 1.0
	if distance < 0 {
		side = -1
	}
	return fmt.Sprintf("--y%s:%grem;--size%s:%g;--visible%s:%g;", suffix, side*at.away, suffix, at.size, suffix, at.visible)
}

// turn puts the stage at now in the middle. before was there on the page before this one.
func turn(stages []stage, now, before int) {
	for i := range stages {
		stages[i].Place = template.CSS(place(i-now, "") + place(i-before, "-before"))
	}
}

func hasAnyPrefix(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// The run engine records why as short fixed codes; people get sentences. An unknown code shows
// nothing rather than itself. The full interface has the same words (web/src/lib/runsApi.ts).
var reasons = map[string]string{
	runs.CodeAlready: "Already in place", runs.CodeApplied: "Done",
	runs.CodeImagePull: "An image can't be downloaded", runs.CodeImagePulling: "Downloading an image",
	runs.CodeCrashLoop: "Something keeps crashing", runs.CodeUnschedulable: "There is no room to place it",
	runs.CodeVolume: "Storage isn't ready", runs.CodeNetwork: "Can't reach something it needs",
	runs.CodeAuth: "A login was refused", runs.CodeConfig: "Something is set up wrongly",
	runs.CodeDisk: "There isn't enough free disk space", runs.CodeSealed: "OpenBao is sealed",
	runs.CodeUnknown: "Couldn't tell what state it is in", runs.CodeApproval: "Needs your approval",
	runs.CodeRetries: "Gave up after several tries", runs.CodeJournal: "Couldn't be recorded",
}

var failures = map[runs.FailureKind]string{
	runs.FailTransient: "A temporary problem", runs.FailBroken: "Something needs fixing",
	runs.FailNeedsHuman: "Waiting for you", runs.FailStalled: "It stopped making progress",
	runs.FailTimeout: "It took too long", runs.FailCancelled: "Stopped", runs.FailJournal: "It couldn't be recorded",
}

// stepNote is why a step stopped, or what it is waiting for. The step's own Detail is left
// out on purpose: a script wrote it.
func stepNote(step runs.StepStatus) string {
	reason := reasons[step.Code]
	if step.State != runs.StepFailed {
		if step.Code == runs.CodeStarting {
			return "" // every step of the bundle says this for as long as it runs
		}
		return reason
	}
	return joined(" · ", failures[step.Failure], reason)
}

type installView struct {
	Running bool
	// At is the stage it is at, and Note what is happening there, if it runs.
	At, Note string
	// Left is about how long the whole install still takes.
	Left    string
	Percent int
	Elapsed string
	Stages  []stage
	// Position is "Stage 5 of 9".
	Position string
	// Moved says that the page before this one had another stage in the middle.
	Moved   bool
	Stopped *stopped
}

// stopped is what happened and what happens next.
type stopped struct {
	Headline string
	Reason   string
	WillTry  bool
	StepName string
	// NotUp are the apps that had not come up.
	NotUp string
}

var headlines = map[runs.State]string{
	runs.StateFailed: "The install stopped at", runs.StateNeedsHuman: "The install is waiting for you at",
	runs.StateCancelled: "The install was cancelled at",
}

// install makes the view. workloads are what the cluster runs, if it could be asked. middle is the stage the page before had in the middle of the wheel,
// or -1; it is set to the one this page has.
func install(run runs.Snapshot, workloads []inspect.Workload, now time.Time, middle *int) *installView {
	view := &installView{
		Running: run.State == runs.StateRunning, Stages: stagesOf(run),
	}
	here := len(view.Stages) - 1
	for i, s := range view.Stages {
		if s.Here() {
			here = i
			view.At = s.Label
			if view.Running {
				if view.Note = s.note; view.Note == "" {
					view.Note = activity(s.doing, workloads)
				}
				view.Left = timeLeft(view.Stages, now)
			}
			break
		}
	}
	if view.At == "" {
		view.Note = "Almost done"
	}
	view.Position = "Stage " + count(here+1) + " of " + count(len(view.Stages))
	done := 0
	for _, step := range run.Steps {
		if step.State == runs.StepDone {
			done++
		}
	}
	view.Percent = done * 100 / max(len(run.Steps), 1)
	view.Moved = *middle >= 0 && *middle != here
	before := here
	if view.Moved {
		before = *middle
	}
	turn(view.Stages, here, before)
	*middle = here
	end := now
	if !run.Finished.IsZero() {
		end = run.Finished
	}
	view.Elapsed = stopwatch(run.Started, end)
	if !view.Running && run.State != runs.StateSucceeded {
		view.Stopped = &stopped{Headline: headlines[run.State], WillTry: run.State == runs.StateFailed && run.Code == runs.CodeRetries, StepName: run.FailedStep}
		starting, _ := appsUp(workloads)
		view.Stopped.NotUp = listed(starting)
		for _, step := range run.Steps {
			if step.Name == run.FailedStep {
				view.Stopped.Reason = stepNote(step)
			}
		}
	}
	return view
}
