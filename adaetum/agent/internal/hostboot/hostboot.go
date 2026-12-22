// Package hostboot is the run engine's adapter for the few things first boot must do to
// THIS machine before Ansible can take over: install and join Tailscale, make the
// optional debug account, and start the bundle's steps.
//
// It is one of the packages allowed to start programs (docs/security-boundary.md), so it is
// deliberately not a way to run "a command". Each method is one operation with typed
// arguments; the programs are a closed set; there is no shell; and a secret goes through
// standard input or a root-only file, never through an argument, which every user of the
// machine can read. It is only used by the first-boot procedures, which only a host agent
// started with -first-boot or -allow-runs can run, and which do nothing once first boot is
// finished.
//
// Two things run outside the agent, as units of their own started through systemd-run:
//
//   - changes the agent's sandbox forbids (its unit cannot see /home);
//   - the bundle's steps, which take minutes. They must outlive the agent, because replacing
//     the agent and continuing is the point: a step in progress is found again by its
//     unit name.
package hostboot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Runner starts one program and returns its standard output. A failure's error carries
// the end of its standard error.
type Runner func(ctx context.Context, stdin []byte, name string, args ...string) (string, error)

// Host is this machine.
type Host struct {
	run Runner
	// runDir holds the auth key for the moment Tailscale needs it. It is memory-backed.
	runDir string
}

// New returns the real machine.
func New() Host { return Host{run: runProgram, runDir: "/run"} }

// programs is every program the agent process itself starts here.
var programs = []string{"tailscale", "systemctl", "systemd-run", "ip", "getent"}

func runProgram(ctx context.Context, stdin []byte, name string, args ...string) (string, error) {
	if !slices.Contains(programs, name) {
		return "", fmt.Errorf("%s is not a program first boot may start", name)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if said := lastLine(stderr.String()); said != "" {
			return stdout.String(), fmt.Errorf("%s: %w: %s", name, err, said)
		}
		return stdout.String(), fmt.Errorf("%s: %w", name, err)
	}
	return stdout.String(), nil
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// outside runs one program to completion as its own unit, free of the agent's sandbox.
func (h Host) outside(ctx context.Context, stdin []byte, args ...string) error {
	_, err := h.run(ctx, stdin, "systemd-run", append([]string{"--wait", "--pipe", "--collect", "--quiet", "--"}, args...)...)
	return err
}

// Peer is another machine on the tailnet, as far as first boot cares.
type Peer struct{ Tags []string }

// Tailnet is this machine's standing with Tailscale.
type Tailnet struct {
	// Running means it is signed in and has an address.
	Running bool
	// Settled is false while the service has only just started and does not know yet
	// whether it has an identity. Joining then would make a second device.
	Settled bool
	Peers   []Peer
}

// ErrNoTailscale means the tailscale program is not installed.
var ErrNoTailscale = errors.New("tailscale is not installed")

// Tailnet asks the Tailscale service. An error means it does not answer.
func (h Host) Tailnet(ctx context.Context) (Tailnet, error) {
	// It exits non-zero when signed out, with the same document, so the document decides.
	out, err := h.run(ctx, nil, "tailscale", "status", "--json")
	if errors.Is(err, exec.ErrNotFound) {
		return Tailnet{}, ErrNoTailscale
	}
	var status struct {
		BackendState string
		TailscaleIPs []string
		Peer         map[string]struct{ Tags []string }
	}
	if jsonErr := json.Unmarshal([]byte(out), &status); jsonErr != nil {
		if err == nil {
			err = errors.New("tailscale status was not understood")
		}
		return Tailnet{}, err
	}
	tailnet := Tailnet{
		Running: status.BackendState == "Running" && len(status.TailscaleIPs) > 0,
		Settled: status.BackendState != "" && status.BackendState != "NoState" && status.BackendState != "Starting",
	}
	for _, peer := range status.Peer {
		tailnet.Peers = append(tailnet.Peers, Peer{Tags: peer.Tags})
	}
	return tailnet, nil
}

// InstallTailscale adds Tailscale's own package source and installs it.
func (h Host) InstallTailscale(ctx context.Context) error {
	for _, args := range [][]string{
		{"dnf", "-y", "install", "dnf-plugins-core"},
		{"dnf", "config-manager", "--add-repo", "https://pkgs.tailscale.com/stable/fedora/tailscale.repo"},
		{"rpm", "--import", "https://pkgs.tailscale.com/stable/fedora/repo.gpg"},
		{"dnf", "-y", "--enablerepo=tailscale-stable", "install", "tailscale"},
	} {
		if err := h.outside(ctx, nil, args...); err != nil {
			return err
		}
	}
	return nil
}

// StartTailscale enables and starts the Tailscale service.
func (h Host) StartTailscale(ctx context.Context) error {
	_, err := h.run(ctx, nil, "systemctl", "enable", "--now", "tailscaled.service")
	return err
}

var tailscaleTag = regexp.MustCompile(`^tag:[A-Za-z0-9-]{1,60}$`)

// JoinTailnet signs this machine in with a one-time key.
func (h Host) JoinTailnet(ctx context.Context, key string, tags []string) (err error) {
	for _, tag := range tags {
		if !tailscaleTag.MatchString(tag) {
			return fmt.Errorf("%q is not a Tailscale tag", tag)
		}
	}
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}
	hostname, _, _ = strings.Cut(hostname, ".")
	file, err := os.CreateTemp(h.runDir, "adaetum-join-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(key)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	_, err = h.run(ctx, nil, "tailscale", "up", "--auth-key=file:"+file.Name(), "--hostname="+hostname,
		"--accept-dns=true", "--ssh=true", "--advertise-tags="+strings.Join(tags, ","))
	return err
}

// UseExitNode sends this machine's outgoing traffic through another one.
func (h Host) UseExitNode(ctx context.Context, node string, allowLAN bool) error {
	_, err := h.run(ctx, nil, "tailscale", "set", "--exit-node="+node, "--exit-node-allow-lan-access="+strconv.FormatBool(allowLAN))
	return err
}

// ExitNodeActive says whether traffic to the internet leaves through Tailscale.
func (h Host) ExitNodeActive(ctx context.Context) (bool, error) {
	out, err := h.run(ctx, nil, "ip", "route", "get", "1.1.1.1")
	if err != nil {
		return false, err
	}
	return strings.Contains(out, "dev tailscale0"), nil
}

// DebugUser is the optional account an operator asked for to look at a failed first boot.
type DebugUser struct {
	Name         string
	Password     string
	PasswordHash string // used instead of Password when set
	SSHKey       string
	Sudo         bool
}

var userName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// SetUpDebugUser makes the account, or brings an existing one to what was asked.
func (h Host) SetUpDebugUser(ctx context.Context, user DebugUser) error {
	if !userName.MatchString(user.Name) {
		return errors.New("the debug user's name is not a plain Linux user name")
	}
	if strings.ContainsAny(user.Password+user.PasswordHash, "\r\n") {
		return errors.New("the debug user's password spans more than one line")
	}
	if _, err := h.run(ctx, nil, "getent", "passwd", user.Name); err != nil {
		if err := h.outside(ctx, nil, "useradd", "-m", "-s", "/bin/bash", user.Name); err != nil {
			return err
		}
	}
	switch {
	case user.PasswordHash != "":
		if err := h.outside(ctx, []byte(user.Name+":"+user.PasswordHash+"\n"), "chpasswd", "-e"); err != nil {
			return err
		}
	case user.Password != "":
		if err := h.outside(ctx, []byte(user.Name+":"+user.Password+"\n"), "chpasswd"); err != nil {
			return err
		}
	}
	if user.SSHKey != "" {
		entry, err := h.run(ctx, nil, "getent", "passwd", user.Name)
		if err != nil {
			return err
		}
		fields := strings.Split(strings.TrimSpace(entry), ":")
		if len(fields) < 6 || !filepath.IsAbs(fields[5]) || filepath.Clean(fields[5]) == "/" {
			return errors.New("the debug user has no home directory")
		}
		ssh := filepath.Join(fields[5], ".ssh")
		if err := h.outside(ctx, nil, "install", "-d", "-m", "0700", "-o", user.Name, "-g", user.Name, ssh); err != nil {
			return err
		}
		if err := h.outside(ctx, []byte(user.SSHKey+"\n"), "install", "-m", "0600", "-o", user.Name, "-g", user.Name, "/dev/stdin", filepath.Join(ssh, "authorized_keys")); err != nil {
			return err
		}
		// Without the right label sshd cannot read it. Not every machine has SELinux tools.
		_ = h.outside(ctx, nil, "restorecon", "-R", ssh)
	}
	if user.Sudo {
		return h.outside(ctx, []byte(user.Name+" ALL=(ALL) NOPASSWD:ALL\n"), "install", "-m", "0440", "/dev/stdin", "/etc/sudoers.d/"+user.Name)
	}
	return nil
}

// ClusterReady says whether Kubernetes is up on this machine. RKE2 tells systemd when it is
// ready, so an active unit is an API that answers, not merely a process. The machine that
// creates the cluster runs the server; one that joins may run either.
func (h Host) ClusterReady(ctx context.Context, creates bool) bool {
	units := []string{"is-active", "rke2-server.service"}
	if !creates {
		units = append(units, "rke2-agent.service")
	}
	_, err := h.run(ctx, nil, "systemctl", units...) // succeeds when any one is active
	return err == nil
}

const (
	unitPrefix   = "adaetum-firstboot-"
	bundleScript = "/opt/ansible-runner/ansible/ansible-scripts/bundle-bootstrap"
	// StepLog collects the output of every step. The host's log uploader follows it.
	StepLog = "/var/log/ansible-bundle-bootstrap.log"
)

var (
	stepName    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	settingName = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// RunningStep returns the bundle step in progress, or "" when there is none.
func (h Host) RunningStep(ctx context.Context) (string, error) {
	out, err := h.run(ctx, nil, "systemctl", "list-units", "--plain", "--no-legend", "--full",
		"--state=active,activating,deactivating,reloading", unitPrefix+"*.service")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", nil
	}
	return strings.TrimSuffix(strings.TrimPrefix(fields[0], unitPrefix), ".service"), nil
}

// StartStep starts one of the bundle's steps and returns once it is running. settings are
// visible to every user of the machine, so they must not be secret; the bundle reads its
// secrets from its own files.
func (h Host) StartStep(ctx context.Context, step string, settings map[string]string) error {
	if !stepName.MatchString(step) {
		return fmt.Errorf("%q is not a step name", step)
	}
	args := []string{
		"--collect", "--quiet", "--service-type=exec",
		"--unit=" + unitPrefix + step + ".service",
		"--description=Adaetum first boot: " + step,
		"--property=EnvironmentFile=-/etc/tailscale-firstboot.env",
		"--property=StandardOutput=append:" + StepLog,
		"--property=StandardError=append:" + StepLog,
		// env, because an EnvironmentFile overrides variables systemd-run sets itself.
		"--", "/usr/bin/env",
	}
	names := make([]string, 0, len(settings))
	for name := range settings {
		if !settingName.MatchString(name) {
			return fmt.Errorf("%q is not a setting name", name)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		args = append(args, name+"="+settings[name])
	}
	args = append(args, "BOOTSTRAP_STEP="+step, "/bin/bash", bundleScript)
	_, err := h.run(ctx, nil, "systemd-run", args...)
	return err
}
