package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/hostfiles"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/firstboot"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// firstBootDriver carries a machine through first boot without anyone at it (-first-boot):
// it starts the procedure once, continues it when the agent or the machine restarts, and
// continues a failed one when an outage may be over or the operator publishes something new. It
// decides only WHEN;
// what is done and what is already done are the procedure's business.
type firstBootDriver struct {
	manager *runs.Manager
	// finished says whether first boot is over on this machine, for good.
	finished func() bool
	// published says whether the operator has published something this machine has not used.
	published func(context.Context) (bool, error)
	every     time.Duration
	now       func() time.Time
}

func newFirstBootDriver(manager *runs.Manager) *firstBootDriver {
	return &firstBootDriver{
		manager:   manager,
		finished:  func() bool { return bootstate.Finished(hostfiles.FS{}) },
		published: deliverySource().Changed,
		every:     time.Minute,
		now:       time.Now,
	}
}

// latest is the most recently started or retried first-boot run.
func (d *firstBootDriver) latest() (runs.Snapshot, bool) {
	all := slices.DeleteFunc(d.manager.List(), func(s runs.Snapshot) bool { return s.Procedure != firstboot.Name })
	if len(all) == 0 {
		return runs.Snapshot{}, false
	}
	return slices.MaxFunc(all, func(a, b runs.Snapshot) int { return a.Started.Compare(b.Started) }), true
}

// begin starts first boot, or continues one that failed: a restart is how an operator says
// "try again" from the console, and how a replaced agent picks up where the old one stopped.
// A run that is going was already resumed. One that a person cancelled, or that waits for
// a person, stays as they left it.
func (d *firstBootDriver) begin(ctx context.Context) {
	if d.finished() {
		return
	}
	last, any := d.latest()
	switch {
	case !any || last.State == runs.StateSucceeded:
		// The one destructive step is approved here, and only for a run the agent starts
		// itself: writing media with -first-boot is the operator asking for it.
		_, err := d.manager.Start(ctx, runs.StartRequest{Procedure: firstboot.Name, StartedBy: "boot", Approved: []string{firstboot.BurnStep}})
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot start first boot:", err)
		}
	case last.State == runs.StateFailed:
		d.again(ctx, last, "boot")
	}
}

func (d *firstBootDriver) again(ctx context.Context, run runs.Snapshot, who string) {
	if err := d.manager.Retry(ctx, run.RunID, who); err != nil {
		fmt.Fprintln(os.Stderr, "cannot continue first boot:", err)
	}
}

// watch looks for a reason to continue while first boot is stopped on a failure.
func (d *firstBootDriver) watch(ctx context.Context) {
	ticker := time.NewTicker(d.every)
	defer ticker.Stop()
	for !d.finished() {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.check(ctx)
		}
	}
}

func (d *firstBootDriver) check(ctx context.Context) {
	last, any := d.latest()
	if !any || last.State != runs.StateFailed {
		return
	}
	// The step's own retries ran out, which is what an outage looks like (a provider down, a
	// cable out). Nobody may be there to press Try again, so it is tried again here, ever
	// less often. Any other failure would only repeat itself.
	if pause := min(time.Duration(last.Attempt)*time.Minute, time.Hour); last.Code == runs.CodeRetries && d.now().Sub(last.Finished) >= pause {
		d.again(ctx, last, "outage")
		return
	}
	// Not being able to ask is ordinary here (the network may be what failed), so it is
	// not reported: the run already says what is wrong.
	if changed, err := d.published(ctx); err == nil && changed {
		fmt.Fprintln(os.Stderr, "a new bundle or payload was published; continuing first boot")
		d.again(ctx, last, "published")
	}
}

// start begins and watches in the background, and returns the function that stops it.
func (d *firstBootDriver) start() func() {
	ctx, cancel := context.WithCancel(context.Background())
	d.begin(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.watch(ctx)
	}()
	return func() {
		cancel()
		wg.Wait()
	}
}

// progress is one line for the machine's console. It names the step and never the reason:
// a console is not a private place.
func (d *firstBootDriver) progress() string {
	last, any := d.latest()
	if !any || d.finished() {
		return ""
	}
	done := 0
	current := ""
	for _, step := range last.Steps {
		if step.State == runs.StepDone {
			done++
		} else if current == "" {
			current = step.Name
		}
	}
	switch last.State {
	case runs.StateRunning:
		return fmt.Sprintf("First boot: step %d of %d (%s)", min(done+1, len(last.Steps)), len(last.Steps), current)
	case runs.StateSucceeded:
		return ""
	case runs.StateNeedsHuman:
		return fmt.Sprintf("First boot is waiting for you at %s. Open Runs at the address above.", last.FailedStep)
	case runs.StateCancelled:
		return "First boot was cancelled. Open Runs at the address above to continue it."
	}
	return fmt.Sprintf("First boot stopped at %s. Open Runs at the address above to see why.", last.FailedStep)
}
