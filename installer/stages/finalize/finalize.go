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
		"Show the verified installer ISO and plain-language install and first-boot checkpoints, including where to find host logs if setup fails.",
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
	say("Installer ISO built and verified in your Cloudflare storage bucket.")

	err = engine.ApproveScreen(ctx, ui, withHTTPSReminder(s.screen(intro), env))
	if errors.Is(err, engine.ErrDeclined) {
		say("The installer stays in your Cloudflare storage bucket; nothing was downloaded.")
		return nil
	}
	if err != nil {
		return err
	}
	var first string
	for _, i := range isos {
		dest := filepath.Join(s.DownloadDir, path.Base(i.key))
		say("Downloading " + path.Base(i.key) + " from your Cloudflare storage bucket...")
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

// withHTTPSReminder adds how to turn on Tailscale HTTPS when the providers stage found it
// off and could not change it.
// The cluster works without it, so this is a suggestion and holds nothing up.
func withHTTPSReminder(screen engine.Screen, env *engine.Env) engine.Screen {
	if env.Value("tailnet_https_off") == "true" {
		screen.Steps = append(screen.Steps, engine.Instruction{
			Text: "HTTPS certificates are off for your tailnet. Open the Tailscale DNS page, enable MagicDNS and then HTTPS Certificates. Until then the cluster's private links open with http://, and signing in to Rancher and Gitea through them does not work.",
			Link: "https://login.tailscale.com/admin/dns",
		})
	}
	return screen
}

// screen is shared with the rehearsal so both show the same handoff.
func (s *Step) screen(intro string) engine.Screen {
	return engine.Screen{
		ID: "download-installer", Title: "Your installer is ready",
		Intro: "ISO in your Cloudflare R2 storage bucket (R2 is Cloudflare's file storage): " + intro,
		Steps: []engine.Instruction{
			{Text: "Keep the machine online through setup. Boot from the ISO; the Rocky installer screens take roughly 10–30 minutes, depending on the machine. You should see the installer finish and the machine reboot."},
			{Text: "After that reboot, remove/eject the ISO so it boots from its disk. First boot downloads its setup bundle from the same Cloudflare storage bucket where this ISO was built, then configures the machine; allow about 30 minutes."},
			{Text: "Progress is reported in the installer screens and then in host logs uploaded to your Cloudflare storage bucket. If a screen makes no progress for about 15 minutes, or first boot has no new log for about 30 minutes, treat it as stalled rather than repeatedly rebooting."},
			{Text: "If it fails, note or photograph the last screen and error. Check the host's uploaded logs with `task fetch-logs` from the recovery checkout, then ask for help in the Adaetum repository's issue tracker with the failed step and logs (remove secrets first). If you changed installer code after building this ISO, rebuild the ISO; otherwise clean the cloud-side bundle before reinstalling. First boot downloads that bundle separately, so an old cloud bundle can run with a new ISO."},
		},
		Prompt:   "Download a copy to " + s.DownloadDir + "?",
		YesLabel: "Download", NoLabel: "Not now",
	}
}
