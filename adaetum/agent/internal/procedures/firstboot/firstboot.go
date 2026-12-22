// Package firstboot is the "first-boot" procedure: turning a freshly installed machine
// into a working cluster, or into another machine of one. It is built from chunks, each its
// own procedure that runs and is tested alone, and this package only decides their ORDER:
//
//	host-readiness    a route out, a synchronized clock, enough disk
//	runtime-payload   the operator's current settings and secrets are here
//	intake            they are usable
//	tailnet           on the tailnet, and creating or joining is decided
//	bundle            the published playbooks and scripts are installed
//	local-secrets     the temporary secrets exist
//	phases            the bundle's steps: cluster, OpenBao, GitOps, clean-up
//
// The payload and the bundle come before the work that uses them and are compared with what is
// published on every run. That is what lets a failed first boot continue with corrected
// code: publish, run again, and the finished steps are passed over.
//
// Every chunk checks before it acts, so running first-boot again on a half-built machine
// does only what is missing. On a machine that has finished it does nothing at all.
package firstboot

import (
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/delivery"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/hostready"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/intake"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/localsecrets"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/phases"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/tailnet"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// Name is the procedure's name.
const Name = "first-boot"

// BurnStep is the composite's one destructive step. The agent approves it when it starts
// first boot itself: whoever wrote the installation media asked for a finished cluster, and
// one that still holds its bootstrap credentials is not finished.
const BurnStep = phases.Name + "/" + phases.Burn

// Boot is what first boot does to the machine.
type Boot interface {
	tailnet.Host
	phases.Host
}

// Machine is everything first boot is built from.
type Machine struct {
	Facts  hostready.Host
	Boot   Boot
	Files  bootstate.Files
	Random localsecrets.Random
	Source delivery.Source
	// TailscaleAPI replaces Tailscale's address in tests.
	TailscaleAPI string
}

// Chunks returns the chunks in the order first boot runs them. Each is also usable on its
// own, which is how it is tested.
func Chunks(m Machine) []*runs.Procedure {
	finished := func() bool { return bootstate.Finished(m.Files) }
	// Once the settings have been removed there is nothing to fetch with, and nothing
	// left that needs fetching.
	settled := func() bool { return finished() || bootstate.SettingsRemoved(m.Files) }
	closing := func() bool { return finished() || bootstate.Closing(m.Files) }
	return []*runs.Procedure{
		hostready.New(m.Facts),
		bootstate.SkipWhen(delivery.Payload(m.Source), settled),
		bootstate.SkipWhen(intake.New(m.Files), settled),
		bootstate.SkipWhen(tailnet.New(tailnet.Config{
			Host: m.Boot, Files: m.Files, Client: m.Source.Client, API: m.TailscaleAPI,
			ClusterBuilt: func() bool { return phases.ClusterBuilt(m.Files) },
		}), closing),
		bootstate.SkipWhen(delivery.Bundle(m.Source), settled),
		// The burn destroys these. Making new ones would leave a finished cluster with
		// secrets that open nothing and look like the ones that do.
		bootstate.SkipWhen(localsecrets.New(m.Files, m.Random), closing),
		bootstate.SkipWhen(phases.New(m.Boot, m.Files), finished),
	}
}

// New returns first-boot, the chunks joined in order.
func New(m Machine) (*runs.Procedure, error) {
	return runs.Compose(
		Name,
		"Turns a freshly installed machine into a working cluster, or joins it to one. Finished steps are passed over, so after a fix is published it continues from the step that failed.",
		Chunks(m)...,
	)
}
