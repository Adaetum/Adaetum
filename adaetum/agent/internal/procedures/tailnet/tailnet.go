// Package tailnet is the "tailnet" procedure: this machine joins the operator's private
// network, and decides from what it sees there whether it creates the cluster or joins one.
//
// It also makes the optional debug account first, because that account exists to look at a
// machine whose first boot stopped, and joining the tailnet is the first step likely to.
package tailnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/hostboot"
	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// Name is the procedure's name.
const Name = "tailnet"

// API is Tailscale's address.
const API = "https://api.tailscale.com"

// Host is what the procedure needs from this machine.
type Host interface {
	Tailnet(ctx context.Context) (hostboot.Tailnet, error)
	InstallTailscale(ctx context.Context) error
	StartTailscale(ctx context.Context) error
	JoinTailnet(ctx context.Context, key string, tags []string) error
	UseExitNode(ctx context.Context, node string, allowLAN bool) error
	ExitNodeActive(ctx context.Context) (bool, error)
	SetUpDebugUser(ctx context.Context, user hostboot.DebugUser) error
}

// Config is what the procedure is built from.
type Config struct {
	Host   Host
	Files  bootstate.Files
	Client *http.Client
	// API defaults to Tailscale's own.
	API string
	// ClusterBuilt says whether the cluster step has succeeded, after which the choice
	// between creating and joining is history and never made again.
	ClusterBuilt func() bool
}

type tailnet struct{ Config }

// New returns the procedure.
func New(cfg Config) *runs.Procedure {
	if cfg.API == "" {
		cfg.API = API
	}
	t := tailnet{cfg}
	locks := []string{bootstate.Lock}
	return &runs.Procedure{
		Name:        Name,
		Description: "Joins this machine to the tailnet, reusing its identity if it has one, and decides whether it creates the cluster or joins an existing one.",
		Steps: []runs.Step{
			{Name: "debug-user", Locks: locks, Check: t.debugUserCheck, Apply: t.debugUserApply, Verify: done},
			{Name: "service", Needs: []string{"debug-user"}, Locks: locks, Check: t.serviceCheck, Apply: t.serviceApply, StallAfter: 3 * time.Minute},
			{Name: "joined", Needs: []string{"service"}, Locks: locks, Check: t.joinedCheck, Apply: t.joinedApply, StallAfter: 3 * time.Minute},
			{Name: "mode", Needs: []string{"joined"}, Locks: locks, Check: t.modeCheck, Apply: t.modeApply, Verify: done},
			{Name: "exit-node", Needs: []string{"mode"}, Locks: locks, Check: t.exitNodeCheck, Apply: t.exitNodeApply, StallAfter: time.Minute},
		},
	}
}

// done is for a step whose Apply either did it or returned an error.
func done(context.Context, runs.Env) (runs.Progress, error) {
	return runs.Progress{State: runs.Ready}, nil
}

func (t tailnet) debugUserCheck(context.Context, runs.Env) (runs.Status, error) {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return runs.Unknown, err
	}
	if settings["BOOTSTRAP_DEBUG_USER"] == "" {
		return runs.Satisfied, nil
	}
	return runs.Unknown, nil // whether its password is the wanted one cannot be read back
}

func (t tailnet) debugUserApply(ctx context.Context, _ runs.Env) error {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return err
	}
	err = t.Host.SetUpDebugUser(ctx, hostboot.DebugUser{
		Name:         settings["BOOTSTRAP_DEBUG_USER"],
		Password:     settings["BOOTSTRAP_DEBUG_PASSWORD"],
		PasswordHash: settings["BOOTSTRAP_DEBUG_PASSWORD_HASH"],
		SSHKey:       settings["BOOTSTRAP_DEBUG_SSH_KEY"],
		Sudo:         bootstate.True(settings["BOOTSTRAP_DEBUG_SUDO"]),
	})
	if err != nil {
		return runs.BrokenBecause(runs.CodeConfig, "the debug user could not be set up: "+err.Error())
	}
	return nil
}

func (t tailnet) serviceCheck(ctx context.Context, _ runs.Env) (runs.Status, error) {
	if state, err := t.Host.Tailnet(ctx); err != nil || !state.Settled {
		return runs.Unsatisfied, nil
	}
	return runs.Satisfied, nil
}

func (t tailnet) serviceApply(ctx context.Context, _ runs.Env) error {
	if _, err := t.Host.Tailnet(ctx); errors.Is(err, hostboot.ErrNoTailscale) {
		if err := t.Host.InstallTailscale(ctx); err != nil {
			return runs.Transient(runs.CodeNetwork, fmt.Errorf("installing Tailscale: %w", err))
		}
	}
	if err := t.Host.StartTailscale(ctx); err != nil {
		return runs.Transient(runs.CodeStarting, fmt.Errorf("starting Tailscale: %w", err))
	}
	return nil
}

func (t tailnet) joinedCheck(ctx context.Context, _ runs.Env) (runs.Status, error) {
	state, err := t.Host.Tailnet(ctx)
	if err != nil {
		return runs.Unknown, runs.Transient(runs.CodeUnknown, fmt.Errorf("asking Tailscale: %w", err))
	}
	if state.Running {
		return runs.Satisfied, nil
	}
	return runs.Unsatisfied, nil
}

func (t tailnet) joinedApply(ctx context.Context, _ runs.Env) error {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return err
	}
	release, _ := t.Files.Read("/etc/os-release")
	tags := Tags(settings, string(release))
	key := settings["TAILSCALE_AUTHKEY"]
	if id, secret := settings["TAILSCALE_OAUTH_CLIENT_ID"], settings["TAILSCALE_OAUTH_CLIENT_SECRET"]; id != "" && secret != "" {
		if key, err = t.mintKey(ctx, id, secret, settings["TAILSCALE_OAUTH_TTL"], tags); err != nil {
			return err
		}
	}
	if key == "" {
		return runs.BrokenBecause(runs.CodeConfig, "there is no Tailscale OAuth client and no auth key in the runtime payload")
	}
	if err := t.Host.JoinTailnet(ctx, key, tags); err != nil {
		return runs.Transient(runs.CodeNetwork, fmt.Errorf("joining the tailnet: %w", err))
	}
	return nil
}

func role(settings map[string]string) string {
	if on := settings["KS_BREAKGLASS"]; on == "1" || strings.EqualFold(on, "true") {
		return "server" // the machine that creates a cluster is always a server
	}
	for _, value := range []string{settings["KS_ROLE"], settings["TAILSCALE_NODE_ROLE"]} {
		if value == "server" || value == "agent" {
			return value
		}
	}
	return "server"
}

func clusterTag(settings map[string]string) string {
	tag := settings["TAILSCALE_CLUSTER_TAG"]
	if tag == "" {
		tag = "cluster"
	}
	return "tag:" + strings.TrimPrefix(tag, "tag:")
}

// Tags are the tags this machine asks for: its operating system, its role (or the tags the
// operator listed instead), and its cluster. Other machines find the cluster by them.
func Tags(settings map[string]string, osRelease string) []string {
	var tags []string
	add := func(tag string) {
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	about := map[string]string{}
	for _, line := range strings.Split(osRelease, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			about[key] = strings.Trim(value, `"'`)
		}
	}
	if major, _, _ := strings.Cut(about["VERSION_ID"], "."); about["ID"] != "" && major != "" {
		add("tag:" + about["ID"] + major)
	}
	listed := strings.FieldsFunc(settings["TAILSCALE_ADVERTISE_TAGS"], func(r rune) bool { return r == ',' || r == ' ' })
	for _, tag := range listed {
		add(tag)
	}
	if len(listed) == 0 {
		add("tag:" + role(settings))
	}
	add(clusterTag(settings))
	return tags
}

// mintKey turns the operator's OAuth client into a key that joins one machine, once.
func (t tailnet) mintKey(ctx context.Context, id, secret, ttl string, tags []string) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"auth_keys"}}
	req, err := http.NewRequest(http.MethodPost, t.API+"/api/v2/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(id, secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		Value string `json:"access_token"`
	}
	if err := t.call(ctx, req, "the OAuth client", &token); err != nil {
		return "", err
	}

	seconds := int(time.Hour.Seconds())
	if life, err := time.ParseDuration(ttl); err == nil && life >= time.Minute {
		seconds = int(life.Seconds())
	}
	body, err := json.Marshal(map[string]any{
		"capabilities": map[string]any{"devices": map[string]any{"create": map[string]any{
			"reusable": false, "ephemeral": false, "preauthorized": true, "tags": tags,
		}}},
		"expirySeconds": seconds,
		"description":   "cluster firstboot",
	})
	if err != nil {
		return "", err
	}
	req, err = http.NewRequest(http.MethodPost, t.API+"/api/v2/tailnet/-/keys", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token.Value)
	req.Header.Set("Content-Type", "application/json")
	var key struct {
		Value string `json:"key"`
	}
	if err := t.call(ctx, req, "a key for "+strings.Join(tags, ", "), &key); err != nil {
		return "", err
	}
	if key.Value == "" {
		return "", runs.BrokenBecause(runs.CodeAuth, "Tailscale answered without a key")
	}
	return key.Value, nil
}

// call makes one request to Tailscale. Its answer is never quoted, because a good one is a
// credential.
func (t tailnet) call(ctx context.Context, req *http.Request, what string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := t.Client.Do(req.WithContext(ctx))
	if err != nil {
		return runs.Transient(runs.CodeNetwork, fmt.Errorf("Tailscale cannot be reached: %w", err))
	}
	defer resp.Body.Close()
	switch code := resp.StatusCode; {
	case code == http.StatusTooManyRequests || code >= 500:
		return runs.Transient(runs.CodeNetwork, fmt.Errorf("Tailscale is not available right now (HTTP %d)", code))
	case code != http.StatusOK && code != http.StatusCreated:
		return runs.BrokenBecause(runs.CodeAuth, fmt.Sprintf("Tailscale refused %s (HTTP %d); check the OAuth client and that it owns these tags", what, code))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into); err != nil {
		return runs.Transient(runs.CodeNetwork, errors.New("Tailscale's answer was not understood"))
	}
	return nil
}

// decide chooses between creating a cluster and joining one. An explicit choice made at the
// installer's boot menu wins. Otherwise any other server with this cluster's tag means
// there is a cluster, even if that machine is offline: treating an outage as "no cluster"
// would create a second one beside it.
func (t tailnet) decide(ctx context.Context) (bootstate.Mode, error) {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(settings["KS_BREAKGLASS"]) {
	case "1", "true", "yes", "on":
		return bootstate.Start, nil
	case "0", "false", "no", "off":
		return bootstate.Join, nil
	}
	// Once this machine has set out to create the cluster it stays the one that does. A second
	// machine may have joined the tailnet since, and must not turn this one into a joiner.
	if bootstate.ReadMode(t.Files) == bootstate.Start {
		return bootstate.Start, nil
	}
	state, err := t.Host.Tailnet(ctx)
	if err != nil {
		return "", runs.Transient(runs.CodeUnknown, fmt.Errorf("asking Tailscale who else is here: %w", err))
	}
	cluster := clusterTag(settings)
	for _, peer := range state.Peers {
		if slices.Contains(peer.Tags, cluster) && slices.Contains(peer.Tags, "tag:server") {
			return bootstate.Join, nil
		}
	}
	return bootstate.Start, nil
}

func (t tailnet) modeCheck(ctx context.Context, _ runs.Env) (runs.Status, error) {
	recorded := bootstate.ReadMode(t.Files)
	if recorded != "" && t.ClusterBuilt() {
		return runs.Satisfied, nil
	}
	mode, err := t.decide(ctx)
	if err != nil {
		return runs.Unknown, err
	}
	if mode == recorded {
		return runs.Satisfied, nil
	}
	return runs.Unsatisfied, nil
}

func (t tailnet) modeApply(ctx context.Context, _ runs.Env) error {
	mode, err := t.decide(ctx)
	if err != nil {
		return err
	}
	return bootstate.WriteMode(t.Files, mode)
}

func (t tailnet) exitNodeCheck(ctx context.Context, _ runs.Env) (runs.Status, error) {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return runs.Unknown, err
	}
	if !bootstate.True(settings["TAILSCALE_ENFORCE_EXIT_NODE"]) {
		return runs.Satisfied, nil
	}
	active, err := t.Host.ExitNodeActive(ctx)
	if err != nil {
		return runs.Unknown, nil
	}
	if active {
		return runs.Satisfied, nil
	}
	return runs.Unsatisfied, nil
}

func (t tailnet) exitNodeApply(ctx context.Context, _ runs.Env) error {
	settings, err := bootstate.Settings(t.Files)
	if err != nil {
		return err
	}
	node := settings["TAILSCALE_EXIT_NODE"]
	if node == "" {
		return runs.BrokenBecause(runs.CodeConfig, "TAILSCALE_ENFORCE_EXIT_NODE is on but TAILSCALE_EXIT_NODE names no machine")
	}
	if err := t.Host.UseExitNode(ctx, node, bootstate.True(settings["TAILSCALE_EXIT_NODE_ALLOW_LAN_ACCESS"])); err != nil {
		return runs.Transient(runs.CodeNetwork, fmt.Errorf("using the exit node: %w", err))
	}
	return nil
}
