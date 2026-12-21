package artifacts

import (
	"context"
	"fmt"

	"github.com/Adaetum/Adaetum/installer/engine"
)

// Simulate reports a successful artifact pipeline without uploading files,
// syncing secrets, dispatching workflows, or
// building an ISO.
func (s *Step) Simulate(ctx context.Context, _ *engine.Env, ui engine.UI) error {
	say := func(message string) { ui.Report(engine.Event{StepID: stepID, Message: message}) }
	percent := func(f float64, label string) {
		ui.Report(engine.Event{StepID: stepID, Kind: engine.Percent, Fraction: f, Message: label})
	}
	say("Break-glass bundle built and published.")
	say("Required secrets synchronized to the private repository.")
	for _, p := range []struct {
		f     float64
		label string
	}{
		{0.08, "ks-worker: Deploy Worker"},
		{0.22, "iso-build: Download Rocky source"},
		{0.41, "iso-build: Verify checksum"},
		{0.58, "iso-build: Build ISO variant"},
		{0.76, "ks-publish: Publish kickstarts"},
		{0.92, "iso-build: Upload ISO to R2"},
		{1, "All workflows finished"},
	} {
		percent(p.f, fmt.Sprintf("%d%% · %s", int(p.f*100), p.label))
	}
	say("ks-worker, ks-publish, and iso-build workflows completed successfully.")
	say("The installer ISO was built by GitHub Actions and verified in the example R2 bucket.")
	say("Worker/R2 log delivery verified with a write, list, and readback probe.")
	say("Setup recovery secrets saved and verified in the example R2 bucket.")
	return nil
}
