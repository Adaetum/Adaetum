package hostboot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type call struct {
	stdin, line string
}

// fake records what would run and answers from a table keyed by the start of the command.
func fake(t *testing.T, answers map[string]string, fails map[string]error) (Host, *[]call) {
	calls := &[]call{}
	return Host{runDir: t.TempDir(), run: func(_ context.Context, stdin []byte, name string, args ...string) (string, error) {
		line := strings.Join(append([]string{name}, args...), " ")
		*calls = append(*calls, call{string(stdin), line})
		var err error
		for start, e := range fails {
			if strings.HasPrefix(line, start) {
				err = e
			}
		}
		for start, answer := range answers {
			if strings.HasPrefix(line, start) {
				return answer, err
			}
		}
		return "", err
	}}, calls
}

func TestOnlyTheListedProgramsStart(t *testing.T) {
	for _, name := range []string{"sh", "bash", "rm", "/bin/sh", "curl"} {
		if _, err := runProgram(context.Background(), nil, name); err == nil || !strings.Contains(err.Error(), "may start") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNoSecretIsEverAnArgument(t *testing.T) {
	h, calls := fake(t, map[string]string{"getent passwd ops": "ops:x:1000:1000::/home/ops:/bin/bash\n"}, nil)
	var keyFile string
	inner := h.run
	h.run = func(ctx context.Context, stdin []byte, name string, args ...string) (string, error) {
		for _, arg := range args {
			if path, ok := strings.CutPrefix(arg, "--auth-key=file:"); ok {
				keyFile = path
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Errorf("the key file is %v %v", info, err)
				}
				if data, _ := os.ReadFile(path); string(data) != "hunter2-key" {
					t.Errorf("the key file holds %q", data)
				}
			}
		}
		return inner(ctx, stdin, name, args...)
	}
	if err := h.JoinTailnet(context.Background(), "hunter2-key", []string{"tag:server", "tag:cluster"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keyFile); keyFile == "" || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the key file %q is still there", keyFile)
	}
	if err := h.SetUpDebugUser(context.Background(), DebugUser{Name: "ops", Password: "hunter2-pw", SSHKey: "ssh-ed25519 AAAA", Sudo: true}); err != nil {
		t.Fatal(err)
	}
	password := false
	for _, c := range *calls {
		if strings.Contains(c.line, "hunter2") {
			t.Errorf("a secret is on a command line: %s", c.line)
		}
		password = password || c.stdin == "ops:hunter2-pw\n" && strings.HasSuffix(c.line, " chpasswd")
		if strings.Contains(c.line, "useradd") {
			t.Error("an existing user was created again")
		}
	}
	if !password {
		t.Errorf("the password was not set: %v", *calls)
	}
}

func TestADebugUserThatIsNotAPlainNameIsRefused(t *testing.T) {
	for _, user := range []DebugUser{{Name: "-o"}, {Name: "a b"}, {Name: "../x"}, {Name: "a:b"}, {Name: "ops", Password: "a\nroot:x"}} {
		h, calls := fake(t, nil, nil)
		if err := h.SetUpDebugUser(context.Background(), user); err == nil || len(*calls) != 0 {
			t.Errorf("%+v was accepted: %v", user, *calls)
		}
	}
}

func TestReadingTheTailnet(t *testing.T) {
	signedOut := &exec.ExitError{}
	for name, c := range map[string]struct {
		answer           string
		err              error
		running, settled bool
		peers            int
		fails            bool
	}{
		"joined":     {`{"BackendState":"Running","TailscaleIPs":["100.1.1.1"],"Peer":{"a":{"Tags":["tag:server"]},"b":{}}}`, nil, true, true, 2, false},
		"signed out": {`{"BackendState":"NeedsLogin"}`, signedOut, false, true, 0, false},
		"starting":   {`{"BackendState":"Starting"}`, nil, false, false, 0, false},
		"no address": {`{"BackendState":"Running"}`, nil, false, true, 0, false},
		"no service": {"", signedOut, false, false, 0, true},
	} {
		h, _ := fake(t, map[string]string{"tailscale status": c.answer}, map[string]error{"tailscale status": c.err})
		got, err := h.Tailnet(context.Background())
		if got.Running != c.running || got.Settled != c.settled || len(got.Peers) != c.peers || (err != nil) != c.fails {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	h, _ := fake(t, nil, map[string]error{"tailscale": &exec.Error{Name: "tailscale", Err: exec.ErrNotFound}})
	if _, err := h.Tailnet(context.Background()); !errors.Is(err, ErrNoTailscale) {
		t.Errorf("a missing program gave %v", err)
	}
}

func TestAStepIsStartedAsItsOwnUnit(t *testing.T) {
	h, calls := fake(t, nil, nil)
	if err := h.StartStep(context.Background(), "phase60", map[string]string{"BOOTSTRAP_BREAKGLASS": "1", "A": "x"}); err != nil {
		t.Fatal(err)
	}
	line := (*calls)[0].line
	if !strings.HasPrefix(line, "systemd-run ") || !strings.Contains(line, "--unit=adaetum-firstboot-phase60.service") {
		t.Errorf("started as %s", line)
	}
	if strings.Contains(line, "--wait") {
		t.Error("the step would end with the agent")
	}
	if !strings.HasSuffix(line, "-- /usr/bin/env A=x BOOTSTRAP_BREAKGLASS=1 BOOTSTRAP_STEP=phase60 /bin/bash "+bundleScript) {
		t.Errorf("the command is %s", line)
	}
	for _, bad := range []string{"", "a b", "../x", "-x", "a;b"} {
		if err := h.StartStep(context.Background(), bad, nil); err == nil {
			t.Errorf("step %q was accepted", bad)
		}
	}
	if err := h.StartStep(context.Background(), "phase60", map[string]string{"-x": "1"}); err == nil {
		t.Error("a setting that env would read as an option was accepted")
	}
}

func TestTheRunningStepIsFoundByItsUnit(t *testing.T) {
	h, _ := fake(t, map[string]string{"systemctl list-units": "adaetum-firstboot-bundle-playbook.service loaded active running Adaetum first boot\n"}, nil)
	if step, err := h.RunningStep(context.Background()); step != "bundle-playbook" || err != nil {
		t.Errorf("got %q %v", step, err)
	}
	h, _ = fake(t, nil, nil)
	if step, err := h.RunningStep(context.Background()); step != "" || err != nil {
		t.Errorf("got %q %v", step, err)
	}
	h, _ = fake(t, nil, map[string]error{"systemctl": errors.New("no bus")})
	if _, err := h.RunningStep(context.Background()); err == nil {
		t.Error("not being able to ask looked like nothing running")
	}
}
