// Package finalize is the last setup stage: tell the operator how to use the
// installer ISO that GitHub Actions built and published to their R2 bucket, and
// download it to their Downloads folder only if they ask for a local copy.
package finalize

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/stages/artifacts"
	"github.com/Adaetum/Adaetum/installer/stages/media"
	"github.com/Adaetum/Adaetum/installer/sys"
)

const stepID = "finalize"

// Step is the finalize stage.
type Step struct {
	Root       string
	OutputRoot string // persistent output location when setup uses a temporary checkout
	Run        sys.Runner
	// DownloadDir is where the optional copy goes. New sets ~/Downloads, or
	// ADAETUM_INSTALLER_DOWNLOAD_DIR when that is set.
	DownloadDir string
}

// New returns the stage for the checkout at root.
func New(run sys.Runner, root, home string) *Step {
	dir := os.Getenv("ADAETUM_INSTALLER_DOWNLOAD_DIR")
	if dir == "" {
		dir = filepath.Join(home, "Downloads")
	}
	return &Step{Root: root, Run: run, DownloadDir: dir}
}

func (s *Step) ID() string    { return stepID }
func (s *Step) Title() string { return "Finalize installer" }

func (s *Step) Check(context.Context, *engine.Env) (engine.Finding, error) {
	return engine.Finding{Status: engine.Needed, Detail: "runs after the installer is built and published"}, nil
}

func (s *Step) Plan(context.Context, *engine.Env) ([]string, error) {
	return []string{
		"Show where the installer ISO is stored in your R2 bucket and how to use it: attach it to the target machine or VM, boot once, and detach it when the installer reboots.",
		"Download it to your Downloads folder only if you ask for a local copy.",
	}, nil
}

// installer is one verified ISO recorded by the artifacts stage.
type installer struct {
	arch, key, sum string
	size           int64
}

func installers(env *engine.Env) ([]installer, error) {
	var out []installer
	for _, arch := range media.Targets(env.Value("media_arch")) {
		key := env.Value("installer_key_" + arch)
		size, _ := strconv.ParseInt(env.Value("installer_size_"+arch), 10, 64)
		if key == "" || size <= 0 {
			return nil, fmt.Errorf("no verified %s installer was recorded; run setup from the start", arch)
		}
		out = append(out, installer{arch, key, env.Value("installer_sha256_" + arch), size})
	}
	return out, nil
}

func (s *Step) Apply(ctx context.Context, env *engine.Env, ui engine.UI) error {
	say := func(msg string) { ui.Report(engine.Event{StepID: stepID, Message: msg}) }

	isos, err := installers(env)
	if err != nil {
		return err
	}
	intro := ""
	for _, i := range isos {
		intro += "R2: " + i.key + "\n"
	}
	say("Installer ISO built and verified in R2.")

	err = engine.ApproveScreen(ctx, ui, s.screen(intro))
	if errors.Is(err, engine.ErrDeclined) {
		say("The installer stays in your R2 bucket; nothing was downloaded.")
		return nil
	}
	if err != nil {
		return err
	}
	var first string
	for _, i := range isos {
		dest := filepath.Join(s.DownloadDir, path.Base(i.key))
		say("Downloading " + path.Base(i.key) + " from R2...")
		if err := artifacts.DownloadISO(ctx, s.Run, s.Root, i.key, i.size, i.sum, dest); err != nil {
			return err
		}
		say("Installer saved to " + dest + ".")
		if first == "" {
			first = dest
		}
	}
	env.SetValue("installer_iso", first)
	return nil
}

// screen is shared with the rehearsal so both show the same handoff.
func (s *Step) screen(intro string) engine.Screen {
	return engine.Screen{
		ID: "download-installer", Title: "Your installer is ready",
		Intro: intro,
		Steps: []engine.Instruction{
			{Text: "Connect the machine to the internet before you boot it, and keep it connected through install and first boot. Setup stops without it: the machine joins Tailscale on first boot so it is never left reachable without that protection, and the install reports its progress to your own storage"},
			{Text: "Attach this ISO to your target machine or VM, and boot from it once"},
			{Text: "The Rocky Linux install then runs on its own"},
			{Text: "Detach the ISO when it reboots. First boot continues by itself (about 30 minutes)"},
		},
		Prompt:   "Download a copy to " + s.DownloadDir + "?",
		YesLabel: "Download", NoLabel: "Not now",
	}
}
