package media

import (
	"context"
	"strings"

	"github.com/Adaetum/Adaetum/installer/engine"
)

// Simulate draws the target question and does not contact anything.
func (s *Step) Simulate(ctx context.Context, env *engine.Env, ui engine.UI) error {
	options := s.TargetOptions()
	choice, err := engine.Choose(ctx, ui, "media-arch", "Target machine architecture", options, options[0])
	if err != nil {
		return err
	}
	arch := strings.Fields(choice)[0]
	env.SetValue("media_arch", arch)
	ui.Report(engine.Event{StepID: stepID, Message: "Installer target: " + arch + ". GitHub Actions would build it; nothing is downloaded here."})
	ui.Report(engine.Event{StepID: stepID, Message: "Setup readiness check passed."})
	return nil
}
