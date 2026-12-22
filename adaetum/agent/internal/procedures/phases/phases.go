// Package phases is the "phases" procedure: the bundle's steps, from preparing the host to
// removing the bootstrap credentials, each started, followed and recorded by the agent.
//
// The work of a phase is still the script or playbook in the bundle (docs/firstboot-rework.md
// says which are left). That is deliberate: it is why a fix to a phase ships by publishing
// the bundle. What this package owns is everything around it: the order, what is already
// done, what a failure means, and continuing after a restart.
//
// A step runs as a unit of its own (hostboot), so this package can lose track of it and find
// it again. Three facts say where a step stands, and all of them are on the machine:
//
//   - its unit is running: wait for it, whoever started it;
//   - it left a result file: it ended, and this is how;
//   - neither: it never ran, or was killed.
//
// The result file is the scripts' own word that they succeeded, which is weaker than checking
// the system itself. It is what makes a retry start at the failed step; as each phase is
// rebuilt here, a real check replaces it.
package phases

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

const (
	// Name is the procedure's name.
	Name = "phases"
	// Burn is the one destructive step: it exports the recovery kit and destroys the
	// temporary secrets.
	Burn = "burn"
	// InputRedo names finished steps to run again, separated by commas. It is for a fix
	// to a step that had already succeeded.
	InputRedo = "redo"

	statusFile = "/run/bootstrap-phase-status.env"
	sealedExit = 3
)

// Host starts the bundle's steps on this machine.
type Host interface {
	RunningStep(ctx context.Context) (string, error)
	StartStep(ctx context.Context, step string, settings map[string]string) error
	ClusterReady(ctx context.Context, creates bool) bool
}

type step struct {
	name   string
	script string // the bundle's name for it
	// everyBundle steps act on the bundle itself, so a new bundle undoes them.
	everyBundle bool
	// creatorOnly steps build what a joining machine finds already there.
	creatorOnly bool
}

// steps are in the order first boot runs them. The bundle knows the same names
// (BOOTSTRAP_STEP in ansible/ansible-scripts/bundle-bootstrap).
var steps = []step{
	{name: "prepare-host", script: "prepare-host", everyBundle: true},
	{name: "ansible", script: "bundle-ansible-core"},
	{name: "inventory", script: "bundle-inventory", everyBundle: true},
	{name: "tools", script: "bundle-phase10-tooling"},
	{name: "profile-check", script: "phase10", everyBundle: true},
	{name: "cluster", script: "bundle-playbook"},
	{name: "openbao", script: "phase40", creatorOnly: true},
	{name: "control-pair", script: "phase50", creatorOnly: true},
	{name: "handoff", script: "phase60", creatorOnly: true},
	{name: "applications", script: "phase70", creatorOnly: true},
	{name: "reconcile", script: "phase90", creatorOnly: true},
	{name: Burn, script: "phase99", creatorOnly: true},
	{name: "finish", script: "finish"},
}

type phases struct {
	host  Host
	files bootstate.Files
}

// New returns the procedure.
func New(host Host, files bootstate.Files) *runs.Procedure {
	p := phases{host, files}
	procedure := &runs.Procedure{
		Name:        Name,
		Description: "Runs the bundle's steps in order: host preparation, the cluster (Ansible), OpenBao, Argo CD and Gitea, the GitOps handoff, and the removal of the bootstrap credentials. A step that already succeeded is not run again; name it in the \"redo\" input to change that.",
	}
	previous := ""
	add := func(s runs.Step) {
		if previous != "" {
			s.Needs = []string{previous}
		}
		procedure.Steps = append(procedure.Steps, s)
		previous = s.Name
	}
	for _, s := range steps {
		kind := runs.Convergent
		if s.name == Burn {
			kind = runs.Destructive
		}
		add(runs.Step{
			Name: s.name, Kind: kind, Locks: []string{bootstate.Lock},
			Check:  func(ctx context.Context, env runs.Env) (runs.Status, error) { return p.check(ctx, env, s) },
			Apply:  func(ctx context.Context, env runs.Env) error { return p.apply(ctx, env, s) },
			Verify: func(ctx context.Context, env runs.Env) (runs.Progress, error) { return p.verify(ctx, s) },
			// The marker is the script's current activity, and one activity (a large image
			// pull, a package install) can honestly take this long.
			StallAfter: 45 * time.Minute, Ceiling: 3 * time.Hour,
		})
		if s.name == "cluster" {
			// Not only after building it: a machine that was restarted halfway continues
			// from a later step, and Kubernetes needs a while to come back.
			add(runs.Step{Name: "cluster-ready", Check: p.clusterReady, StallAfter: 15 * time.Minute})
		}
	}
	return procedure
}

// ClusterBuilt says whether the cluster step has succeeded on this machine.
func ClusterBuilt(files bootstate.Files) bool {
	result := readResult(files, "bundle-playbook")
	return result.found && result.exit == 0
}

type result struct {
	found       bool
	exit        int
	run, bundle string
}

func resultFile(script string) string { return bootstate.Dir + "/" + script + ".result" }

func readResult(files bootstate.Files, script string) result {
	values, err := bootstate.ReadEnv(files, resultFile(script))
	if err != nil {
		return result{}
	}
	exit, err := strconv.Atoi(values["exit"])
	if err != nil {
		return result{}
	}
	return result{found: true, exit: exit, run: values["run"], bundle: values["bundle"]}
}

func (p phases) bundle() string {
	data, _ := p.files.Read(bootstate.BundleMarker)
	return strings.TrimSpace(string(data))
}

// redo reads the "redo" input. A name that is not a step is an error, because ignoring it
// would look like the step had been run again.
func redo(env runs.Env) ([]string, error) {
	names := strings.FieldsFunc(env.Inputs[InputRedo], func(r rune) bool { return r == ',' || r == ' ' })
	for i, name := range names {
		names[i] = strings.TrimPrefix(name, Name+"/")
		if !slices.ContainsFunc(steps, func(s step) bool { return s.name == names[i] }) {
			return nil, runs.BrokenBecause(runs.CodeConfig, fmt.Sprintf("%s names %q, which is not one of the bundle's steps", InputRedo, name))
		}
	}
	return names, nil
}

func (p phases) check(ctx context.Context, env runs.Env, s step) (runs.Status, error) {
	again, err := redo(env)
	if err != nil {
		return runs.Unknown, err
	}
	mode := bootstate.ReadMode(p.files)
	if mode == "" {
		return runs.Unknown, runs.BrokenBecause(runs.CodeConfig, "it has not been decided whether this machine creates or joins a cluster; run tailnet first")
	}
	if s.creatorOnly && mode == bootstate.Join {
		return runs.Satisfied, nil
	}
	running, err := p.host.RunningStep(ctx)
	if err != nil {
		return runs.Unknown, runs.Transient(runs.CodeUnknown, fmt.Errorf("asking which step is running: %w", err))
	}
	if running == s.script {
		return runs.Unsatisfied, nil // started before a restart; Apply joins it
	}
	last := readResult(p.files, s.script)
	switch {
	case !last.found || last.exit != 0:
		return runs.Unsatisfied, nil
	case s.everyBundle && last.bundle != p.bundle():
		return runs.Unsatisfied, nil
	case slices.Contains(again, s.name) && last.run != env.RunID && !bootstate.Closing(p.files):
		return runs.Unsatisfied, nil // once per run: a retry does not repeat it
	}
	return runs.Satisfied, nil
}

func (p phases) apply(ctx context.Context, env runs.Env, s step) error {
	running, err := p.host.RunningStep(ctx)
	switch {
	case err != nil:
		return runs.Transient(runs.CodeUnknown, fmt.Errorf("asking which step is running: %w", err))
	case running == s.script:
		return nil
	case running != "":
		// Left by a run that was cancelled: cancelling stops following a step, not the step.
		return runs.BrokenBecause(runs.CodeConfig, fmt.Sprintf("the step %s is still running on this machine; try again when it has ended", running))
	}
	// A step found running by check may have ended since. Its work is done; starting it
	// again would throw that result away.
	if status, err := p.check(ctx, env, s); err != nil || status == runs.Satisfied {
		return err
	}
	if s.name == Burn || s.name == "finish" {
		if err := bootstate.BeginClosing(p.files); err != nil {
			return err
		}
	}
	settings, err := bootstate.Settings(p.files)
	if err != nil {
		return err
	}
	if err := p.files.MkdirAll(bootstate.Dir, 0o700); err != nil {
		return err
	}
	// Before starting, so an old result can never be read as this attempt's. The status
	// file too: it still describes the step before this one.
	for _, path := range []string{resultFile(s.script), statusFile} {
		if err := p.files.Remove(path); err != nil {
			return err
		}
	}
	creates := "0"
	if bootstate.ReadMode(p.files) == bootstate.Start {
		creates = "1"
	}
	tag := settings["TAILSCALE_CLUSTER_TAG"]
	if tag == "" {
		tag = "cluster"
	}
	err = p.host.StartStep(ctx, s.script, map[string]string{
		"BOOTSTRAP_BREAKGLASS":    creates,
		"BOOTSTRAP_RUN_ID":        env.RunID, // ties the scripts' own logs to this run
		"BOOTSTRAP_RESULT_FILE":   resultFile(s.script),
		"BOOTSTRAP_RESULT_BUNDLE": p.bundle(),
		"TAILSCALE_CLUSTER_TAG":   "tag:" + strings.TrimPrefix(tag, "tag:"),
	})
	if err != nil {
		return runs.BrokenBecause(runs.CodeOther, "the step could not be started: "+err.Error())
	}
	return nil
}

func (p phases) verify(ctx context.Context, s step) (runs.Progress, error) {
	// The unit is asked before the file is read. The other way round, a step ending in
	// between would show neither and look killed.
	running, err := p.host.RunningStep(ctx)
	if err != nil {
		return runs.Progress{}, runs.Transient(runs.CodeUnknown, fmt.Errorf("asking which step is running: %w", err))
	}
	if running == s.script {
		activity := p.activity()
		return runs.Progress{State: runs.Slow, Code: runs.CodeStarting, Detail: activity, Marker: activity}, nil
	}
	last := readResult(p.files, s.script)
	log := s.log()
	switch {
	case !last.found:
		return runs.Progress{State: runs.Broken, Code: runs.CodeOther, Detail: "the step was stopped before it finished (a restart, or not enough memory); log: " + log}, nil
	case last.exit == 0:
		return runs.Progress{State: runs.Ready}, nil
	case last.exit == sealedExit && s.name == "openbao":
		return runs.Progress{}, runs.NeedsHuman(runs.CodeSealed, "OpenBao is sealed. Unseal it, then try this run again.")
	}
	return runs.Progress{State: runs.Broken, Code: runs.CodeOther, Detail: fmt.Sprintf("the step ended with exit code %d; log: %s", last.exit, log)}, nil
}

func (s step) log() string { return "/var/log/bootstrap-phases/" + s.script + ".log" }

// activity is what the running script last said it is doing. The bundle chooses these
// sentences from a fixed set, so they never carry command output (which could be secret).
func (p phases) activity() string {
	values, err := bootstate.ReadEnv(p.files, statusFile)
	if err != nil || values["BOOTSTRAP_PROGRESS_PHASE_DETAIL"] == "" {
		return "running"
	}
	return strings.TrimSpace(values["BOOTSTRAP_PROGRESS_PHASE_DETAIL"])
}

func (p phases) clusterReady(ctx context.Context, _ runs.Env) (runs.Status, error) {
	if p.host.ClusterReady(ctx, bootstate.ReadMode(p.files) == bootstate.Start) {
		return runs.Satisfied, nil
	}
	return runs.Unsatisfied, nil
}
