package finalize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Adaetum/Adaetum/installer/engine"
	"github.com/Adaetum/Adaetum/installer/envfile"
	"github.com/Adaetum/Adaetum/installer/sys"
)

const key = "rocky10/Rocky-10.2-x86_64-minimal-embedded-selector-rocky10.iso"

var payload = []byte("installer-bytes")

// remote stands in for rclone: copyto writes the "downloaded" bytes to its target.
type remote struct {
	sys.Fake
	body []byte
}

func (r *remote) RunEnv(ctx context.Context, dir string, env []string, stdin, name string, args ...string) (sys.Result, error) {
	res, err := r.Fake.RunEnv(ctx, dir, env, stdin, name, args...)
	if name == "rclone" && len(args) == 3 && args[0] == "copyto" {
		os.WriteFile(args[2], r.body, 0o644)
	}
	return res, err
}

func setup(t *testing.T, body []byte) (*Step, *engine.Env, *remote) {
	root := t.TempDir()
	envfile.Write(filepath.Join(root, ".env"), [][2]string{
		{"R2_ENDPOINT", "https://acct.r2.cloudflarestorage.com"}, {"R2_BUCKET", "iso"},
		{"R2_ACCESS_KEY_ID", "id"}, {"R2_SECRET_ACCESS_KEY", "secret"},
	})
	r := &remote{body: body}
	r.Rules = []sys.Rule{{Prefix: "rclone copyto", Result: sys.Result{}}}
	s := &Step{Root: root, Run: r, DownloadDir: filepath.Join(t.TempDir(), "Downloads")}
	sum := sha256.Sum256(payload)
	env := &engine.Env{}
	env.SetValue("media_arch", "x86_64")
	env.SetValue("installer_key_x86_64", key)
	env.SetValue("installer_size_x86_64", "15")
	env.SetValue("installer_sha256_x86_64", hex.EncodeToString(sum[:]))
	return s, env, r
}

func TestFinalizeDownloadsTheVerifiedISOWhenAsked(t *testing.T) {
	s, env, _ := setup(t, payload)
	if err := s.Apply(context.Background(), env, engine.Headless{}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(s.DownloadDir, filepath.Base(key))
	if got, err := os.ReadFile(dest); err != nil || string(got) != string(payload) {
		t.Fatalf("%v %q", err, got)
	}
	if env.Value("installer_iso") != dest {
		t.Fatalf("installer_iso = %q", env.Value("installer_iso"))
	}
	entries, _ := os.ReadDir(s.DownloadDir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".partial") {
			t.Fatal("a partial file was left behind")
		}
	}
}

func TestDecliningTheCopyDownloadsNothing(t *testing.T) {
	s, env, r := setup(t, payload)
	if err := s.Apply(context.Background(), env, engine.Headless{Answers: map[string]string{"download-installer": "no"}}); err != nil {
		t.Fatal(err)
	}
	if r.Ran("rclone") {
		t.Fatal("the installer was downloaded after the operator declined")
	}
	if _, err := os.Stat(s.DownloadDir); err == nil {
		t.Fatal("the downloads folder was created after the operator declined")
	}
}

func TestADownloadThatDoesNotMatchTheBuildIsRejected(t *testing.T) {
	s, env, _ := setup(t, []byte("tampered-bytes!"))
	err := s.Apply(context.Background(), env, engine.Headless{})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(s.DownloadDir, filepath.Base(key))); statErr == nil {
		t.Fatal("a mismatched installer was left in Downloads")
	}
}

func TestNoRecordedInstallerStopsTheStage(t *testing.T) {
	s, env, _ := setup(t, payload)
	env.SetValue("installer_key_x86_64", "")
	if err := s.Apply(context.Background(), env, engine.Headless{}); err == nil {
		t.Fatal("expected an error with no verified installer")
	}
}

func TestHandoffNamesBootCheckpointsBundleSourceAndRecovery(t *testing.T) {
	s := &Step{DownloadDir: "/downloads"}
	screen := s.screen("x86_64: test.iso")
	all := screen.Intro + " " + screen.Prompt
	for _, step := range screen.Steps {
		all += " " + step.Text
	}
	for _, want := range []string{"reboot", "first boot", "same Cloudflare storage bucket", "task fetch-logs", "rebuild the ISO", "clean the cloud-side bundle"} {
		if !strings.Contains(all, want) {
			t.Errorf("handoff does not explain %q", want)
		}
	}
	for _, old := range []string{"attach", "detach"} {
		if strings.Contains(all, old) {
			t.Errorf("handoff still uses old shorthand %q", old)
		}
	}
}

func TestTheLastPageSaysHowToTurnOnHTTPSOnlyWhenItIsOff(t *testing.T) {
	env := &engine.Env{}
	if got := withHTTPSReminder(engine.Screen{}, env); len(got.Steps) != 0 {
		t.Fatalf("a reminder was shown without need: %+v", got.Steps)
	}
	env.SetValue("tailnet_https_off", "true")
	if got := withHTTPSReminder(engine.Screen{}, env); len(got.Steps) != 1 || got.Steps[0].Link == "" {
		t.Fatalf("the reminder is missing: %+v", got.Steps)
	}
}
