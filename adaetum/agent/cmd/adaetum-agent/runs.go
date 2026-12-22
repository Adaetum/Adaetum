package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"net/http"
	"os"

	"github.com/Adaetum/Adaetum/agent/internal/hostboot"
	"github.com/Adaetum/Adaetum/agent/internal/hostfacts"
	"github.com/Adaetum/Adaetum/agent/internal/hostfiles"
	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/policy"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/delivery"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/firstboot"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
	"github.com/Adaetum/Adaetum/agent/internal/runsapi"
	"github.com/Adaetum/Adaetum/agent/internal/runstore"
	"github.com/Adaetum/Adaetum/agent/internal/store"
)

// runsConfig is how this agent is set up to run procedures.
type runsConfig struct {
	// allow lets the API start and retry runs. Reading and cancelling do not need it.
	// A host's switches are fixed when it starts, like -allow-ansible.
	allow bool
	// firstBoot makes the agent carry this machine through first boot (firstboot.go).
	firstBoot bool
	// progress is first boot's line for the console, set when firstBoot is on.
	progress func() string
	// firstBootRun is first boot's latest run, for the machine's screen; set with progress.
	firstBootRun func() (runs.Snapshot, bool)
	// clusterRead lets this host's cluster agent list its runs (read-only); nil when this
	// host has no database to join with.
	clusterRead func(http.Handler) http.Handler
}

func addRunsFlags(flags *flag.FlagSet) *runsConfig {
	cfg := &runsConfig{}
	flags.BoolVar(&cfg.allow, "allow-runs", false, "let the web page and API start procedures (needs -data-dir and an access token)")
	flags.BoolVar(&cfg.firstBoot, "first-boot", false, "carry this machine through first boot: start the first-boot procedure, continue it after a restart, and continue a failed one when a new bundle is published. This includes its last, destructive step, which removes the bootstrap credentials. Does nothing once first boot has finished (needs -data-dir)")
	return cfg
}

// deliverySource fetches what the operator published for this machine.
func deliverySource() delivery.Source {
	return delivery.Source{Files: hostfiles.FS{}, Steps: hostboot.New(), Client: delivery.NewClient()}
}

// hostProcedures are the procedures a host agent knows: each first-boot chunk on its own
// (so it can be run and tested alone) and first-boot, which runs them in order (see
// docs/firstboot-rework.md). Each reads or changes the machine only through an adapter.
func hostProcedures(inspector *inspect.Inspector) []*runs.Procedure {
	machine := firstboot.Machine{
		Facts:  hostfacts.Facts{Inspector: inspector},
		Boot:   hostboot.New(),
		Files:  hostfiles.FS{},
		Random: randomBytes,
		Source: deliverySource(),
	}
	procedures := firstboot.Chunks(machine)
	if composite, err := firstboot.New(machine); err != nil {
		// A bug in this build: say so, and still offer the chunks.
		fmt.Fprintln(os.Stderr, "the first-boot procedure could not be built:", err)
	} else {
		procedures = append(procedures, composite)
	}
	return procedures
}

// randomBytes is the machine's cryptographic random source.
func randomBytes(n int) ([]byte, error) {
	out := make([]byte, n)
	_, err := rand.Read(out)
	return out, err
}

// runsLeverKey is the Security page's key for starting runs.
const runsLeverKey = "runs"

// runsOffReason is the standing explanation while starting runs is off.
const runsOffReason = "Starting runs is switched off. Start the agent with -allow-runs."

// runsLever is the Security page's entry for starting runs. Starting a run lets a
// procedure change this machine, so it is a lever like launching playbooks: high risk,
// off unless asked for, and recorded.
func runsLever(available func() (bool, string), startupOn, toggleable bool) policy.Lever {
	return policy.Lever{
		Key:            runsLeverKey,
		Title:          "Start runs",
		Description:    "Lets people start procedures, such as bringing a node up or unsealing OpenBao, from the Runs page, and try them again. Watching and stopping runs is always allowed. Starting needs the access token and every run is recorded.",
		Risk:           "high",
		Toggleable:     toggleable,
		StartupDefault: startupOn,
		OffReason:      runsOffReason,
		Available:      available,
	}
}

// setupRuns starts the run engine on the agent's own database and mounts its API. It
// returns whether starting runs is possible at all (for the Security page's lever)
// and the function that stops the engine. Runs the agent was working on when it last
// stopped are resumed here.
//
// Starting a run is a powerful lever (a procedure can change this machine as root),
// so it follows the playbook launcher: off unless the agent was started with
// -allow-runs or the Security page switches it on, never without an access token, and
// always behind a login.
func setupRuns(mux *http.ServeMux, db *store.Store, cfg *runsConfig, tokenFile string, guard func(http.Handler) http.Handler, procedures []*runs.Procedure, board func() *policy.Switchboard) (availability func() (bool, string), stop func()) {
	noop := func() {}
	unavailable := func(reason string) func() (bool, string) {
		return func() (bool, string) { return false, reason }
	}
	if db == nil {
		if cfg.firstBoot {
			fmt.Fprintln(os.Stderr, "-first-boot needs -data-dir; first boot will not run")
		}
		reason := "Runs keep their history in the agent's local database. Start the agent with -data-dir."
		(&runsapi.API{Reason: reason, RequireUser: guard}).Register(mux)
		return unavailable(reason), noop
	}
	manager, err := runs.NewManager(runs.Options{
		Journal: runstore.Journal{Store: db},
		// One greppable line per record on stderr, which systemd sends to the journal.
		// While first boot is unfinished the host uploads that journal with the rest of
		// its logs, so a run can be read back with `task fetch-logs`.
		OnRecord: func(rec runs.Record) { fmt.Fprintln(os.Stderr, rec.Line()) },
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot start the run engine:", err)
		reason := "The run engine could not start: " + err.Error()
		(&runsapi.API{Reason: reason, RequireUser: guard}).Register(mux)
		return unavailable(reason), noop
	}
	for _, procedure := range procedures {
		if err := manager.Register(procedure); err != nil {
			// A malformed procedure is a bug in this build. Say so loudly, keep the others.
			fmt.Fprintf(os.Stderr, "procedure %s is not usable and was left out: %v\n", procedure.Name, err)
		}
	}
	if err := manager.Resume(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "cannot resume unfinished runs:", err)
	}
	stop = manager.Close
	if cfg.firstBoot {
		driver := newFirstBootDriver(manager)
		stopDriver := driver.start()
		cfg.progress, cfg.firstBootRun = driver.progress, driver.latest
		stop = func() {
			stopDriver() // first, so it cannot start a run on a closing engine
			manager.Close()
		}
	}

	// Whether runs CAN be started: the database is open and an access token is set up.
	// Checked on every request, so fixing the token file takes effect at once.
	availability = func() (bool, string) {
		if _, why := checkToken(tokenFile, realSystem()); why != "" {
			return false, "Starting runs needs an access token, but " + why
		}
		return true, ""
	}

	// Starting is never open: even on a loopback agent with no other login it needs the
	// token, whichever way it was switched on. This is decided here and not from the
	// switch, because the switchboard is built after this API and a gap in between
	// would leave starting open. (The playbook launcher does the same.)
	if guard == nil {
		if value, why := checkToken(tokenFile, realSystem()); why == "" {
			guard = bearerGuard(value)
		}
	}
	api := &runsapi.API{
		Manager: manager, RequireUser: guard, Who: personName, ClusterRead: cfg.clusterRead,
		// Asked on every request: the Security page's switch when there is one, else
		// the startup flag. Reading and cancelling are never gated by it.
		Enabled: func() (bool, string) {
			if b := board(); b != nil {
				return b.Enabled(runsLeverKey)
			}
			if !cfg.allow {
				return false, runsOffReason
			}
			return availability()
		},
	}
	api.Register(mux)
	return availability, stop
}
