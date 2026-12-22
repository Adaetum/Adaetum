package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/procedures/firstboot"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// driver returns one over a stand-in procedure with the same name and destructive step.
func driver(t *testing.T, apply func() error) *firstBootDriver {
	t.Helper()
	manager, err := runs.NewManager(runs.Options{Journal: &runs.MemoryJournal{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	burned := false
	err = manager.Register(&runs.Procedure{Name: firstboot.Name, Steps: []runs.Step{
		{
			Name:  "work",
			Check: func(context.Context, runs.Env) (runs.Status, error) { return runs.Unsatisfied, nil },
			Apply: func(context.Context, runs.Env) error { return apply() },
			Verify: func(context.Context, runs.Env) (runs.Progress, error) {
				return runs.Progress{State: runs.Ready}, nil
			},
		},
		{
			Name: firstboot.BurnStep, Kind: runs.Destructive, Needs: []string{"work"},
			Check: func(context.Context, runs.Env) (runs.Status, error) {
				if burned {
					return runs.Satisfied, nil
				}
				return runs.Unsatisfied, nil
			},
			Apply: func(context.Context, runs.Env) error { burned = true; return nil },
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return &firstBootDriver{
		manager: manager, finished: func() bool { return burned },
		published: func(context.Context) (bool, error) { return false, nil },
		now:       time.Now,
	}
}

func TestAnOutageIsTriedAgainLessAndLessOften(t *testing.T) {
	d := driver(t, func() error { return runs.BrokenBecause(runs.CodeRetries, "gave up after 5 attempts") })
	d.begin(context.Background())
	for attempt := 1; attempt <= 3; attempt++ {
		last := d.settle(t)
		if last.Attempt != attempt {
			t.Fatalf("attempt %d, want %d", last.Attempt, attempt)
		}
		d.now = func() time.Time { return last.Finished.Add(time.Duration(attempt)*time.Minute - time.Second) }
		d.check(context.Background())
		if early := d.settle(t); early.Attempt != attempt {
			t.Fatalf("tried again too soon after attempt %d", attempt)
		}
		d.now = func() time.Time { return last.Finished.Add(time.Duration(attempt) * time.Minute) }
		d.check(context.Background())
	}
}

func (d *firstBootDriver) settle(t *testing.T) runs.Snapshot {
	t.Helper()
	last, ok := d.latest()
	if !ok {
		t.Fatal("no first-boot run")
	}
	_ = d.manager.Wait(context.Background(), last.RunID)
	last, _ = d.latest()
	return last
}

func TestFirstBootIsStartedOnceAndCarriedToTheEnd(t *testing.T) {
	d := driver(t, func() error { return nil })
	d.begin(context.Background())
	if last := d.settle(t); last.State != runs.StateSucceeded {
		t.Fatalf("got %s: %s", last.State, last.Detail)
	}
	d.begin(context.Background())
	if n := len(d.manager.List()); n != 1 {
		t.Fatalf("a finished machine has %d runs", n)
	}
}

func TestAFailureContinuesWhenSomethingIsPublishedAndNotBefore(t *testing.T) {
	broken := true
	d := driver(t, func() error {
		if broken {
			return errors.New("bad script")
		}
		return nil
	})
	d.begin(context.Background())
	if last := d.settle(t); last.State != runs.StateFailed {
		t.Fatalf("got %s", last.State)
	}
	if line := d.progress(); !strings.Contains(line, "stopped at work") || strings.Contains(line, "bad script") {
		t.Errorf("the console says %q", line)
	}
	broken = false
	d.check(context.Background())
	d.published = func(context.Context) (bool, error) { return true, errors.New("cannot ask") }
	d.check(context.Background())
	if last := d.settle(t); last.Attempt != 1 {
		t.Fatal("it tried again with nothing new")
	}
	d.published = func(context.Context) (bool, error) { return true, nil }
	d.check(context.Background())
	last := d.settle(t)
	if last.State != runs.StateSucceeded || last.Attempt != 2 || len(d.manager.List()) != 1 {
		t.Fatalf("got %s after %d attempts", last.State, last.Attempt)
	}
	if line := d.progress(); line != "" {
		t.Errorf("the console still says %q", line)
	}
}

func TestARestartContinuesAFailureAndRespectsAStop(t *testing.T) {
	d := driver(t, func() error { return errors.New("no") })
	d.begin(context.Background())
	d.settle(t)
	d.begin(context.Background())
	if last := d.settle(t); last.Attempt != 2 {
		t.Fatalf("%d attempts", last.Attempt)
	}

	stopped := make(chan struct{})
	started := make(chan struct{}, 1)
	d = driver(t, func() error { started <- struct{}{}; <-stopped; return nil })
	d.begin(context.Background())
	<-started
	last, _ := d.latest()
	d.manager.Cancel(last.RunID)
	close(stopped)
	if last = d.settle(t); last.State != runs.StateCancelled {
		t.Fatalf("got %s", last.State)
	}
	d.published = func(context.Context) (bool, error) { return true, nil }
	d.begin(context.Background())
	d.check(context.Background())
	if last = d.settle(t); last.Attempt != 1 {
		t.Fatal("a run a person cancelled was started again")
	}
}
