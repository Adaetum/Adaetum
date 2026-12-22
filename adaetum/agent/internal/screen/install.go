package screen

import (
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// First boot has about thirty steps; a person across the room needs a handful. Each stage
// covers the steps whose names start with one of its prefixes (internal/procedures).
var stageList = []struct {
	label, doing string
	prefixes     []string
}{
	{"Check this machine", "Checking the network, clock and disk", []string{"host-readiness/"}},
	{"Get the settings", "Downloading this cluster's settings", []string{"runtime-payload/", "intake/"}},
	{"Join Tailscale", "Joining the private network", []string{"tailnet/"}},
	{"Get the installer", "Downloading and preparing the install steps", []string{"bundle/", "local-secrets/", "phases/prepare-host", "phases/ansible", "phases/inventory", "phases/tools", "phases/profile-check"}},
	{"Build the cluster", "Installing Kubernetes, storage and networking", []string{"phases/cluster"}},
	{"Secure the secrets", "Moving secrets into OpenBao", []string{"phases/openbao"}},
	{"Start deployments", "Installing Argo CD and Gitea", []string{"phases/control-pair", "phases/handoff"}},
	{"Start the apps", "Waiting for the apps to come up", []string{"phases/applications", "phases/reconcile"}},
	{"Finish and clean up", "Removing the temporary install secrets", []string{"phases/burn", "phases/finish"}},
}

type stage struct {
	Label string
	// State is done, active, stopped or pending.
	State string
	// Status says the same in words, or how far a stage of several steps has come.
	Status string
	note   string
	steps  []runs.StepStatus
}

// Here is whether this is the stage the install is at.
func (s stage) Here() bool { return s.State == "active" || s.State == "stopped" }

var stageWords = map[string]string{"done": "Done", "active": "Working", "stopped": "Stopped", "pending": "Next"}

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
		done, current := 0, -1
		for j, step := range s.steps {
			if step.State == runs.StepDone {
				done++
			} else if current < 0 {
				current = j
			}
		}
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
			if s.note = stepNote(s.steps[current]); s.note == "" {
				s.note = stageList[i].doing
			}
		}
		s.Status = stageWords[s.State]
		if s.Here() && len(s.steps) > 1 {
			s.Status = count(done) + " of " + count(len(s.steps))
		}
		out = append(out, s)
	}
	return out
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
	runs.CodeAlready: "Already in place", runs.CodeApplied: "Done", runs.CodeStarting: "Starting up",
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
		return reason
	}
	return joined(" · ", failures[step.Failure], reason)
}

type installView struct {
	Running  bool
	Headline string
	At, Note string
	Percent  int
	Elapsed  string
	Stages   []stage
	Stopped  *stopped
}

// stopped is what happened and what happens next.
type stopped struct {
	Reason   string
	WillTry  bool
	StepName string
}

var headlines = map[runs.State]string{
	runs.StateRunning: "Installing this server", runs.StateSucceeded: "Installing this server",
	runs.StateFailed: "The install stopped at", runs.StateNeedsHuman: "The install is waiting for you at",
	runs.StateCancelled: "The install was cancelled at",
}

func install(run runs.Snapshot, now time.Time) *installView {
	view := &installView{
		Running: run.State == runs.StateRunning, Headline: headlines[run.State], At: "Almost done", Stages: stagesOf(run),
	}
	for _, s := range view.Stages {
		if s.Here() {
			view.At = s.Label
			if view.Running {
				view.Note = s.note
			}
			break
		}
	}
	done := 0
	for _, step := range run.Steps {
		if step.State == runs.StepDone {
			done++
		}
	}
	view.Percent = done * 100 / max(len(run.Steps), 1)
	end := now
	if !run.Finished.IsZero() {
		end = run.Finished
	}
	view.Elapsed = duration(end.Sub(run.Started))
	if !view.Running && run.State != runs.StateSucceeded {
		view.Stopped = &stopped{WillTry: run.State == runs.StateFailed && run.Code == runs.CodeRetries, StepName: run.FailedStep}
		for _, step := range run.Steps {
			if step.Name == run.FailedStep {
				view.Stopped.Reason = stepNote(step)
			}
		}
	}
	return view
}
