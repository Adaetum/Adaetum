package media

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/sys"
)

const stepID = "media"

// Architectures are the installer targets the build workflow understands.
// "both" builds each so one setup run serves mixed hardware.
const (
	ArchX86  = "x86_64"
	ArchARM  = "aarch64"
	ArchBoth = "both"
)

// Step is the installer-media stage. The Rocky source image is fetched, verified and
// turned into the installer by the iso-build workflow, so this machine chooses a
// target but never downloads or builds an image.
type Step struct {
	Run sys.Runner
	// Arch is this computer's architecture as Rocky names it, used to suggest the
	// matching target. It is a field so tests do not depend on the machine.
	Arch string
	Root string
}

// New returns the stage for the checkout at root.
func New(run sys.Runner, root string) *Step {
	arch := ArchX86
	if runtime.GOARCH == "arm64" {
		arch = ArchARM
	}
	return &Step{Run: run, Root: root, Arch: arch}
}

func (s *Step) ID() string    { return stepID }
func (s *Step) Title() string { return "Installer target and preflight" }

func (s *Step) Check(context.Context, *engine.Env) (engine.Finding, error) {
	return engine.Finding{Status: engine.Needed, Detail: "you choose the target architecture; the installer is built remotely"}, nil
}

func (s *Step) Plan(context.Context, *engine.Env) ([]string, error) {
	return []string{
		"Choose the target machine architecture: x86_64, aarch64 or both.",
		"Nothing is downloaded or built on this computer: GitHub Actions fetches and verifies Rocky's image and publishes the installer to your R2 bucket.",
		"Run the setup readiness check.",
	}, nil
}

// TargetOptions lists the architecture choices, this computer's first.
func (s *Step) TargetOptions() []string {
	other := ArchARM
	if s.Arch == ArchARM {
		other = ArchX86
	}
	return []string{
		s.Arch + " — detected on this computer (recommended)",
		other + " — build for a different target machine",
		ArchBoth + " — build x86_64 and aarch64",
	}
}

// Targets turns an architecture choice into the architectures to build.
func Targets(arch string) []string {
	if arch == ArchBoth {
		return []string{ArchX86, ArchARM}
	}
	return []string{arch}
}

func (s *Step) Apply(ctx context.Context, env *engine.Env, ui engine.UI) error {
	say := func(msg string) { ui.Report(engine.Event{StepID: stepID, Message: msg}) }

	choice, err := engine.Choose(ctx, ui, "media-arch", "Target machine architecture", s.TargetOptions(), s.TargetOptions()[0])
	if err != nil {
		return err
	}
	arch := strings.Fields(choice)[0]
	env.SetValue("media_arch", arch)
	say("Installer target: " + arch + ". It will be built by GitHub Actions; nothing is downloaded here.")

	say("Checking setup readiness...")
	py := "python3"
	if runtime.GOOS == "windows" {
		py = "python"
	}
	res, err := s.Run.Run(ctx, s.Root, py, "./.validator/validate-setup-readiness.py")
	if err != nil {
		return err
	}
	if !res.OK() {
		return fmt.Errorf("setup readiness is blocked after guided preparation:\n%s", strings.TrimSpace(res.Stdout+res.Stderr))
	}
	say("Setup readiness check passed.")
	return nil
}
