package finalize

import (
	"context"

	"github.com/Adaetum/Adaetum/installer/engine"
)

// Simulate presents the final ISO handoff and optional Downloads choice without
// looking for an ISO or copying anything.
func (s *Step) Simulate(ctx context.Context, env *engine.Env, ui engine.UI) error {
	ui.Report(engine.Event{StepID: stepID, Message: "Confirming the example installer ISO is in R2..."})
	out := "R2: rocky10/Rocky-10.3-x86_64-minimal-embedded-selector-rocky10.iso"
	screen := s.screen(out)
	screen.Kind = engine.Confirm
	screen.Default = "no"
	answer, err := ui.Ask(ctx, screen)
	if err != nil {
		return err
	}
	if answer == "yes" || answer == "y" || answer == "true" || answer == "Y" || answer == "YES" || answer == "Yes" {
		ui.Report(engine.Event{StepID: stepID, Message: "Downloads copy selected for the rehearsal; nothing was downloaded."})
	} else {
		ui.Report(engine.Event{StepID: stepID, Message: "The example installer remains in the rehearsal handoff; nothing was downloaded."})
	}
	return nil
}
