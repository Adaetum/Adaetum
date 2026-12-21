package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/about"
	"github.com/Adaetum/Adaetum/agent/internal/accounts"
	"github.com/Adaetum/Adaetum/agent/internal/agentapi"
	"github.com/Adaetum/Adaetum/agent/internal/assistant"
	"github.com/Adaetum/Adaetum/agent/internal/auditlog"
	"github.com/Adaetum/Adaetum/agent/internal/backups"
	"github.com/Adaetum/Adaetum/agent/internal/catalog"
	"github.com/Adaetum/Adaetum/agent/internal/cluster"
	"github.com/Adaetum/Adaetum/agent/internal/clustertools"
	"github.com/Adaetum/Adaetum/agent/internal/identity"
	"github.com/Adaetum/Adaetum/agent/internal/membership"
	"github.com/Adaetum/Adaetum/agent/internal/memory"
	"github.com/Adaetum/Adaetum/agent/internal/notify"
	"github.com/Adaetum/Adaetum/agent/internal/openbao"
	"github.com/Adaetum/Adaetum/agent/internal/policy"
	"github.com/Adaetum/Adaetum/agent/internal/previews"
	"github.com/Adaetum/Adaetum/agent/internal/releases"
	"github.com/Adaetum/Adaetum/agent/internal/runsapi"
	"github.com/Adaetum/Adaetum/agent/internal/tlscert"
	"github.com/Adaetum/Adaetum/agent/internal/webui"
)

const clusterDatabaseName = "cluster.db"

// runCluster is the cluster-agent role: the cluster's single front door.
//
// SECURITY BOUNDARY (docs/security-boundary.md, enforced by
// .validator/validate-agent-boundary.py): this role has NO host-level access. It
// never runs a command on a server. It changes servers only by launching Ansible
// playbooks (internal/ansiblerun), which do the work over SSH. The one exception is
// the explicit, off-by-default override -allow-host-ssh (internal/hostaccess), which
// lives only here and never in the host agent.
//
// INTENT. Once Kubernetes is up with two or more nodes, the same binary runs as a
// pod. Host agents stay independent and directly reachable (that is the point of
// having both); this only adds the cluster-wide view. It:
//
//   - enrolls hosts (one-time join tokens; a host that is already a Kubernetes node
//     is approved at once, any other waits for a person) and accepts their signed
//     events, in internal/cluster;
//   - keeps its own Turso database and derives the cluster view from the events;
//   - compares Kubernetes' server list with the check-ins to show the servers that
//     are not running the agent, are quiet, or are out of date (membership.Assess);
//   - always serves HTTPS with its own certificate and requires the access token for
//     every person-facing endpoint (hosts authenticate by signature instead).
//
// NOT BUILT YET: running it as a pod (image, manifest in pods/, a volume for the
// database, the Lease for more than one replica), listing nodes from inside the
// cluster (today only `-ssh` dev mode can list nodes), and serving the web UI.
func runCluster(args []string) {
	flags := flag.NewFlagSet("cluster", flag.ExitOnError)
	listen := flags.String("listen", "127.0.0.1:8444", "address to listen on (always HTTPS)")
	dataDir := flags.String("data-dir", filepath.Join(stateDir, "cluster"), "directory for the cluster agent's database and certificate")
	tokenFile := flags.String("token-file", "", "file holding the access token people use (make one with `token create`)")
	ansible := addAnsibleFlags(flags)
	// THE SECURITY BOUNDARY: by default the cluster agent has no host-level access.
	// It changes servers only by launching Ansible. This flag is the explicit
	// override; see docs/security-boundary.md.
	allowHostSSH := flags.Bool("allow-host-ssh", false, "OVERRIDE: let people run commands on servers over SSH, skipping Ansible (off by default; needs a token and a writable -host-ssh-audit)")
	hostSSHUser := flags.String("host-ssh-user", "ansible", "login user for the override")
	hostSSHHosts := flags.String("host-ssh-hosts", "", "servers the override may reach, comma separated; when empty, the cluster's own servers")
	embedderKind := flags.String("embedder", "hash", "how memories are embedded: hash (a lexical development stand-in), http (the embedding service), or none")
	embedderURL := flags.String("embedder-url", "", "the embedding service's URL, for -embedder http")
	embedderModel := flags.String("embedder-model", "minilm-l6-v2-int8", "the model the embedding service runs, for -embedder http")
	embedderKeyFile := flags.String("embedder-key-file", "", "file holding the API key for an external OpenAI-compatible embedding service (mode 600); never stored or shown")
	enableAssistant := flags.Bool("enable-assistant", false, "START with the AI assistant on (it can also be set up from the AI model page; it sends conversations and what it reads to an external AI service)")
	assistantProviderFlag := flags.String("assistant-provider", "anthropic", "which AI service: anthropic, or an OpenAI-compatible one for free testing: gemini, groq, openrouter, ollama (local), or openai with -assistant-url")
	assistantURL := flags.String("assistant-url", "", "API root of an OpenAI-compatible service (a preset provider fills this in)")
	assistantModel := flags.String("assistant-model", "", "the model the assistant uses (default for anthropic: "+assistant.DefaultModel+"; required for other providers)")
	assistantKeyFile := flags.String("assistant-key-file", "", "file holding the AI service API key (mode 600); else ANTHROPIC_API_KEY (anthropic) or ASSISTANT_API_KEY (others)")
	securityAudit := flags.String("security-audit", defaultSecurityAudit, "record of every change to the Security settings (changes are refused if it cannot be written)")
	podLogsAudit := flags.String("pod-logs-audit", filepath.Join(*dataDir, "pod-logs.log"), "record of every pod log read (reads are refused if it cannot be written)")
	hostSSHAudit := flags.String("host-ssh-audit", defaultHostAccessAudit, "record of every command run through the override")
	openbaoURL := flags.String("openbao-url", "", "OpenBao's address: keeps this agent's TLS key there, so rebuilding the pod or losing its volume does not change the key every host pinned (empty: the key stays on this agent's own volume)")
	openbaoRole := flags.String("openbao-role", "adaetum-agent-tls", "the OpenBao Kubernetes-auth role this agent signs in as, for -openbao-url")
	sshTarget := flags.String("ssh", "", "DEVELOPMENT: list the cluster's servers by reading this host over SSH (read-only)")
	auth := addAuthFlags(flags)
	_ = flags.Parse(args)

	token, reason := checkToken(*tokenFile, realSystem())
	if reason != "" {
		fmt.Fprintln(os.Stderr, "the cluster agent needs a login for people, but", reason)
		os.Exit(2)
	}

	// People sign in with accounts as well as the token. The cluster agent's auth service is
	// the master copy of the accounts: hosts copy from it (see docs/recovery-login.md).
	authClient := auth.client()
	guard := combinedGuard(token, authClient)

	registry, err := cluster.OpenRegistry(filepath.Join(*dataDir, clusterDatabaseName))
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open the cluster database:", err)
		os.Exit(1)
	}
	defer registry.Close()

	api := &cluster.API{
		Registry:    registry,
		Nodes:       nodeLister(*sshTarget),
		NodeKeys:    nodeKeyLister(*sshTarget),
		RequireUser: guard,
		// The cluster agent is the same binary as the host agents, so the newest agent
		// it knows of is itself: any host reporting an older version is out of date.
		Membership: membership.Options{LatestVersion: agentVersion},
		Now:        time.Now,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	releaseClient := releases.NewClient()
	updates := releases.API{Current: agentVersion, Latest: releaseClient.Latest, RequireUser: guard, Who: personName}
	// One record for everything about updates: manual and automatic proposals and
	// changes to the update settings.
	var releaseAudit func(any) error
	if audit, err := auditlog.Open(filepath.Join(*dataDir, "release-proposals.log")); err != nil {
		fmt.Fprintln(os.Stderr, "release proposals and update settings unavailable: cannot open audit log:", err)
	} else {
		defer audit.Close()
		releaseAudit = audit.Record
	}
	var propose func(context.Context, releases.Manifest) (releases.Proposal, error)
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); tokenFile != "" && releaseAudit != nil {
		gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), tokenFile)
		propose = gitops.CreateProposal
		updates.Propose, updates.Audit = propose, releaseAudit
	}
	if releaseAudit != nil {
		updatePolicy := &releases.Policy{Path: filepath.Join(*dataDir, "update-settings.json"), Current: agentVersion, Latest: releaseClient.Latest, Propose: propose, Audit: releaseAudit}
		updates.Policy = updatePolicy
		go updatePolicy.Run(context.Background())
	}
	updates.Register(mux)
	registerClusterConnection(mux)
	// The Security page's switches. The launcher and the override are available only
	// when their prerequisites hold; the page can flip them on and off at run time and
	// the change applies to every request, so to every server, at once.
	var board *policy.Switchboard
	boardNow := func() *policy.Switchboard { return board }
	var ansibleAvailable, hostAvailable func() (bool, string)

	var stopAnsible, stopHost, closeSecurity func()
	board, closeSecurity = newSwitchboard(registry, *securityAudit, func() []policy.Lever {
		return []policy.Lever{
			ansibleLever(lateAvailability(&ansibleAvailable), *ansible.allowPtr(), true),
			hostSSHLever(lateAvailability(&hostAvailable), *allowHostSSH, true),
		}
	})
	defer closeSecurity()
	// Launching playbooks (for example, installing or updating the agent on servers)
	// is how the cluster agent acts on the cluster: it actuates Ansible, it does not
	// push anything itself. In development (-ssh) it is unavailable.
	ansible.sshTarget, ansible.tokenFile, ansible.requireUser = *sshTarget, *tokenFile, guard
	ansible.controller, _ = os.Hostname()
	ansibleAvailable, stopAnsible = setupAnsible(mux, *ansible, boardNow)
	defer stopAnsible()

	hostAvailable, stopHost = setupHostAccess(mux, hostAccessConfig{
		allow: *allowHostSSH, user: *hostSSHUser, hosts: *hostSSHHosts, auditPath: *hostSSHAudit,
		sshTarget: *sshTarget, token: token, tokenFile: *tokenFile, nodes: api.Nodes, requireUser: guard,
	}, boardNow)
	defer stopHost()

	registerSecurity(mux, board, guard)
	registerTailnetHTTPS(mux, *securityAudit, guard)
	// Memory: remembered facts, an embedding queue drained in the background, and
	// recall by meaning with a keyword fallback. Nothing waits on the embedder.
	startup := memory.Config{Kind: memory.KindBuiltin}
	switch *embedderKind {
	case "hash":
	case "http":
		if *embedderURL == "" {
			fmt.Fprintln(os.Stderr, "-embedder http needs -embedder-url")
			os.Exit(2)
		}
		startup = memory.Config{Kind: memory.KindService, URL: *embedderURL, Model: *embedderModel}
	case "none":
		startup = memory.Config{Kind: memory.KindNone}
	default:
		fmt.Fprintln(os.Stderr, "-embedder must be hash, http, or none")
		os.Exit(2)
	}
	// Where embeddings come from can be changed from the Embedding page; the saved
	// choice wins over these flags. An API key for an outside service is only ever read
	// from a private file given here, never typed into the page or stored.
	embedKey := ""
	if *embedderKeyFile != "" {
		key, reason := assistantKey(*embedderKeyFile)
		if reason != "" {
			fmt.Fprintln(os.Stderr, "-embedder-key-file:", reason)
			os.Exit(2)
		}
		embedKey = key
	}
	embedManager := &memory.Manager{DB: registry.DB(), Startup: startup, APIKey: embedKey}
	memoryService := &memory.Service{DB: registry.DB(), Embedder: embedManager}
	workerCtx, stopWorker := context.WithCancel(context.Background())
	// Kubernetes decides which servers belong: drop hosts it no longer lists.
	go cluster.RunReconcile(workerCtx, registry, api.Nodes, 5*time.Minute, func(removed []string, err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "hosts: could not tidy the host list:", err)
			return
		}
		fmt.Fprintln(os.Stderr, "hosts: removed servers Kubernetes no longer lists:", strings.Join(removed, ", "))
	})
	defer stopWorker()
	go memoryService.Run(workerCtx)
	// The app explorer: read-only searches of public chart and image sources, and
	// previews of the files that would add an app. It installs nothing.
	(&catalog.API{RequireUser: guard, DB: registry.DB()}).Register(mux)
	// "About this app" cards: text written into the cluster repository (and reviewed there),
	// read back here. Without the repository credential there are simply no cards.
	aboutAPI := &about.API{RequireUser: guard}
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); tokenFile != "" {
		aboutAPI.Source = about.NewGitea(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), tokenFile)
	}
	aboutAPI.Register(mux)
	// Settings > Backups: what Longhorn backs up and what it does not, read-only.
	if reader := cluster.InClusterReader(); reader != nil {
		backupsAPI := &backups.API{Get: reader.Get, RequireUser: guard}
		if *openbaoURL != "" {
			backupsAPI.Vault = &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}
		}
		backupsAPI.Register(mux)
		// Choosing which volumes are backed up labels the Longhorn volume directly (backup label
		// only), recorded first in backup-volumes.log.
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "backup-volumes.log")); err != nil {
			fmt.Fprintln(os.Stderr, "backups: cannot open the change record, so volumes cannot be chosen from the page:", err)
		} else {
			defer audit.Close()
			volumes := &backups.VolumeAPI{SetLabels: reader.SetVolumeLabels, Audit: audit.Record, RequireUser: guard, Who: personName, Get: reader.Get}
			if *openbaoURL != "" && os.Getenv("ADAETUM_GITOPS_TOKEN_FILE") != "" {
				gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"))
				volumes.Sync = &backups.SyncChanger{
					Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole},
					Propose: func(ctx context.Context, changes backups.Changes) (string, string, error) {
						proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
						return proposal.URL, proposal.Branch, err
					},
				}
			}
			volumes.Register(mux)
			// The default rule for volumes created later is checked every minute, and each volume
			// it labels is recorded like any other change.
			rule := &backups.DefaultStore{Path: filepath.Join(*dataDir, "backup-default.json")}
			(&backups.DefaultAPI{Store: rule, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
			go func() {
				for range time.Tick(time.Minute) {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					if _, err := backups.Reconcile(ctx, reader.Get, reader.SetVolumeLabels, audit.Record, rule.Get()); err != nil {
						fmt.Fprintln(os.Stderr, "backups: default rule:", err)
					}
					if err := backups.EnforceOneMode(ctx, reader.Get, reader.SetVolumeLabels, audit.Record); err != nil {
						fmt.Fprintln(os.Stderr, "backups: one mode at a time:", err)
					}
					cancel()
				}
			}()
		}
	}
	// Settings > Notifications: where alerts go. It edits Apprise's configuration in OpenBao, so
	// it exists only when this agent is set up to reach OpenBao, and it records every change.
	if *openbaoURL != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "notifications.log")); err != nil {
			fmt.Fprintln(os.Stderr, "notifications: cannot open the change record, so destinations can be listed but not changed:", err)
		} else {
			defer audit.Close()
			(&notify.API{
				Secret:      &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole},
				AppriseURL:  "http://apprise.observability.svc.cluster.local:8000",
				Audit:       audit.Record,
				RequireUser: guard,
				Who:         personName,
			}).Register(mux)
		}
	}
	// Backups page > storage and schedules: choosing where each tier copies to (R2 is created for
	// you; S3-compatible and Azure are typed in), keeping the credentials in OpenBao, and
	// proposing the Longhorn target and schedules as pull requests. Needs OpenBao and the
	// repository credential, and records each attempt before making anything.
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); *openbaoURL != "" && tokenFile != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "backups.log")); err != nil {
			fmt.Fprintln(os.Stderr, "backups: cannot open the change record, so storage and schedules cannot be changed from the page:", err)
		} else {
			defer audit.Close()
			gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), tokenFile)
			propose := func(ctx context.Context, changes backups.Changes) (string, string, error) {
				proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
				return proposal.URL, proposal.Branch, err
			}
			(&backups.StorageAPI{
				Enabler:     &backups.Enabler{Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}, Propose: propose},
				Audit:       audit.Record,
				RequireUser: guard,
				Who:         personName,
			}).Register(mux)
			if reader := cluster.InClusterReader(); reader != nil {
				(&backups.SchedulesAPI{Get: reader.Get, Propose: propose, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
				(&backups.RemoveAPI{Get: reader.Get, Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}, Propose: propose, DefaultMode: func() string {
					return (&backups.DefaultStore{Path: filepath.Join(*dataDir, "backup-default.json")}).Get().Mode
				}, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
				(&backups.SyncSettingsAPI{Get: reader.Get, Propose: propose, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
			}
		}
	}
	// Preview pull requests: a change to one app on a branch the cluster can deploy to its own
	// namespace before it is merged. Only opens the pull request; it needs the repository
	// credential and a record to write to, and refuses without either.
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); tokenFile != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "previews.log")); err != nil {
			fmt.Fprintln(os.Stderr, "previews: cannot open the change record, so preview pull requests are unavailable:", err)
		} else {
			defer audit.Close()
			gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), tokenFile)
			(&previews.API{
				Propose: func(ctx context.Context, changes previews.Changes) (string, string, int, error) {
					proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
					return proposal.URL, proposal.Branch, proposal.Number, err
				},
				TailnetDomain: os.Getenv("TAILSCALE_DOMAIN"),
				// The app file as the change leaves it: the version in the change if it edits
				// the file, otherwise the one on the base branch.
				AppFile: func(ctx context.Context, request previews.Request) ([]byte, error) {
					path := "pods/" + request.Dir + "/" + request.App + ".app.yaml"
					if content, ok := request.Update[path]; ok {
						return []byte(content), nil
					}
					if content, ok := request.Create[path]; ok {
						return []byte(content), nil
					}
					return gitops.ReadFile(ctx, path)
				},
				// The cap comes from platform.yaml through the cluster config. Unset or invalid means
				// no previews are opened (Max below 1 is refused), not an unlimited number.
				Open: func(ctx context.Context) (int, error) {
					return gitops.CountOpenPulls(ctx, "adaetum/preview-")
				},
				Max:   previewLimit(os.Getenv("PREVIEWS_MAX_OPEN")),
				Audit: audit.Record, RequireUser: guard, Who: personName,
			}).Register(mux)
			// Expiry: a preview left open is closed after its lifetime, which removes it. The
			// sweep records each closure first, and an unset or invalid lifetime means no
			// sweep is run (previews then stay until someone closes them).
			if lifetime := previewLifetime(os.Getenv("PREVIEWS_EXPIRE_HOURS")); lifetime > 0 {
				go func() {
					for {
						ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
						closed, err := gitops.ClosePullsOlderThan(ctx, "adaetum/preview-", lifetime, time.Now(), audit.Record)
						cancel()
						if err != nil {
							fmt.Fprintln(os.Stderr, "previews: expiry sweep failed (will retry):", err)
						} else if len(closed) > 0 {
							fmt.Fprintln(os.Stderr, "previews: closed expired preview pull requests:", closed)
						}
						time.Sleep(15 * time.Minute)
					}
				}()
			}
		}
	}
	(&memory.API{Service: memoryService, RequireUser: guard}).Register(mux)
	(&memory.EmbeddingAPI{Manager: embedManager, Service: memoryService, RequireUser: guard, KeyAvailable: embedKey != ""}).Register(mux)
	if embedManager.Config().Kind == memory.KindBuiltin {
		fmt.Fprintln(os.Stderr, "memory: using the lexical development embedder (not semantic); choose another on the Embedding page, see docs/memory.md")
	}

	// Sign-in pages, the people routes, and the routes hosts call (signed with the host's
	// key) to copy the accounts. All more specific than "/api/", so they win.
	mountAccounts(mux, authClient, guard)
	if authClient != nil {
		verifier := &identity.Verifier{Now: time.Now, PublicKey: registry.PublicKey}
		(&accounts.HostAPI{
			Local:  authClient,
			Verify: verifier.Verify,
			Seeded: func(hostID string, result accounts.ApplyResult) {
				fmt.Fprintf(os.Stderr, "accounts: host %s gave this cluster its accounts (version %d)\n", hostID, result.Version)
			},
		}).Register(mux)
	}
	registerClusterReport(mux, *sshTarget, *openbaoURL, guard)
	if reader := cluster.InClusterReader(); reader != nil {
		backupsAPI := &backups.API{Get: reader.Get, RequireUser: guard}
		if *openbaoURL != "" {
			backupsAPI.Vault = &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}
		}
		backupsAPI.Register(mux)
		// Choosing which volumes are backed up labels the Longhorn volume directly (backup label
		// only), recorded first in backup-volumes.log.
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "backup-volumes.log")); err != nil {
			fmt.Fprintln(os.Stderr, "backups: cannot open the change record, so volumes cannot be chosen from the page:", err)
		} else {
			defer audit.Close()
			volumes := &backups.VolumeAPI{SetLabels: reader.SetVolumeLabels, Audit: audit.Record, RequireUser: guard, Who: personName, Get: reader.Get}
			if *openbaoURL != "" && os.Getenv("ADAETUM_GITOPS_TOKEN_FILE") != "" {
				gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"))
				volumes.Sync = &backups.SyncChanger{
					Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole},
					Propose: func(ctx context.Context, changes backups.Changes) (string, string, error) {
						proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
						return proposal.URL, proposal.Branch, err
					},
				}
			}
			volumes.Register(mux)
			// The default rule for volumes created later is checked every minute, and each volume
			// it labels is recorded like any other change.
			rule := &backups.DefaultStore{Path: filepath.Join(*dataDir, "backup-default.json")}
			(&backups.DefaultAPI{Store: rule, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
			go func() {
				for range time.Tick(time.Minute) {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					if _, err := backups.Reconcile(ctx, reader.Get, reader.SetVolumeLabels, audit.Record, rule.Get()); err != nil {
						fmt.Fprintln(os.Stderr, "backups: default rule:", err)
					}
					if err := backups.EnforceOneMode(ctx, reader.Get, reader.SetVolumeLabels, audit.Record); err != nil {
						fmt.Fprintln(os.Stderr, "backups: one mode at a time:", err)
					}
					cancel()
				}
			}()
		}
	}
	// Settings > Notifications: where alerts go. It edits Apprise's configuration in OpenBao, so
	// it exists only when this agent is set up to reach OpenBao, and it records every change.
	if *openbaoURL != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "notifications.log")); err != nil {
			fmt.Fprintln(os.Stderr, "notifications: cannot open the change record, so destinations can be listed but not changed:", err)
		} else {
			defer audit.Close()
			(&notify.API{
				Secret:      &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole},
				AppriseURL:  "http://apprise.observability.svc.cluster.local:8000",
				Audit:       audit.Record,
				RequireUser: guard,
				Who:         personName,
			}).Register(mux)
		}
	}
	// Backups page > storage and schedules: choosing where each tier copies to (R2 is created for
	// you; S3-compatible and Azure are typed in), keeping the credentials in OpenBao, and
	// proposing the Longhorn target and schedules as pull requests. Needs OpenBao and the
	// repository credential, and records each attempt before making anything.
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); *openbaoURL != "" && tokenFile != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "backups.log")); err != nil {
			fmt.Fprintln(os.Stderr, "backups: cannot open the change record, so storage and schedules cannot be changed from the page:", err)
		} else {
			defer audit.Close()
			gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), tokenFile)
			propose := func(ctx context.Context, changes backups.Changes) (string, string, error) {
				proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
				return proposal.URL, proposal.Branch, err
			}
			(&backups.StorageAPI{
				Enabler:     &backups.Enabler{Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}, Propose: propose},
				Audit:       audit.Record,
				RequireUser: guard,
				Who:         personName,
			}).Register(mux)
			if reader := cluster.InClusterReader(); reader != nil {
				(&backups.SchedulesAPI{Get: reader.Get, Propose: propose, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
				(&backups.RemoveAPI{Get: reader.Get, Vault: &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}, Propose: propose, DefaultMode: func() string {
					return (&backups.DefaultStore{Path: filepath.Join(*dataDir, "backup-default.json")}).Get().Mode
				}, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
				(&backups.SyncSettingsAPI{Get: reader.Get, Propose: propose, Audit: audit.Record, RequireUser: guard, Who: personName}).Register(mux)
			}
		}
	}
	// Preview pull requests: a change to one app on a branch the cluster can deploy to its own
	// namespace before it is merged. Only opens the pull request; it needs the repository
	// credential and a record to write to, and refuses without either.
	if tokenFile := os.Getenv("ADAETUM_GITOPS_TOKEN_FILE"); tokenFile != "" {
		if audit, err := auditlog.Open(filepath.Join(*dataDir, "previews.log")); err != nil {
			fmt.Fprintln(os.Stderr, "previews: cannot open the change record, so preview pull requests are unavailable:", err)
		} else {
			defer audit.Close()
			gitops := releases.NewGitOps(os.Getenv("GITEA_REPO_OWNER"), os.Getenv("GITEA_REPO_NAME"), os.Getenv("GITOPS_REPO_BRANCH"), os.Getenv("GITEA_PUBLIC_HOST"), tokenFile)
			(&previews.API{
				Propose: func(ctx context.Context, changes previews.Changes) (string, string, int, error) {
					proposal, err := gitops.ProposeChanges(ctx, changes.Prefix, changes.Title, changes.Body, changes.Create, changes.Update, changes.Remove)
					return proposal.URL, proposal.Branch, proposal.Number, err
				},
				TailnetDomain: os.Getenv("TAILSCALE_DOMAIN"),
				// The app file as the change leaves it: the version in the change if it edits
				// the file, otherwise the one on the base branch.
				AppFile: func(ctx context.Context, request previews.Request) ([]byte, error) {
					path := "pods/" + request.Dir + "/" + request.App + ".app.yaml"
					if content, ok := request.Update[path]; ok {
						return []byte(content), nil
					}
					if content, ok := request.Create[path]; ok {
						return []byte(content), nil
					}
					return gitops.ReadFile(ctx, path)
				},
				// The cap comes from platform.yaml through the cluster config. Unset or invalid means
				// no previews are opened (Max below 1 is refused), not an unlimited number.
				Open: func(ctx context.Context) (int, error) {
					return gitops.CountOpenPulls(ctx, "adaetum/preview-")
				},
				Max:   previewLimit(os.Getenv("PREVIEWS_MAX_OPEN")),
				Audit: audit.Record, RequireUser: guard, Who: personName,
			}).Register(mux)
			// Expiry: a preview left open is closed after its lifetime, which removes it. The
			// sweep records each closure first, and an unset or invalid lifetime means no
			// sweep is run (previews then stay until someone closes them).
			if lifetime := previewLifetime(os.Getenv("PREVIEWS_EXPIRE_HOURS")); lifetime > 0 {
				go func() {
					for {
						ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
						closed, err := gitops.ClosePullsOlderThan(ctx, "adaetum/preview-", lifetime, time.Now(), audit.Record)
						cancel()
						if err != nil {
							fmt.Fprintln(os.Stderr, "previews: expiry sweep failed (will retry):", err)
						} else if len(closed) > 0 {
							fmt.Fprintln(os.Stderr, "previews: closed expired preview pull requests:", closed)
						}
						time.Sleep(15 * time.Minute)
					}
				}()
			}
		}
	}
	(&memory.API{Service: memoryService, RequireUser: guard}).Register(mux)
	(&memory.EmbeddingAPI{Manager: embedManager, Service: memoryService, RequireUser: guard, KeyAvailable: embedKey != ""}).Register(mux)
	if embedManager.Config().Kind == memory.KindBuiltin {
		fmt.Fprintln(os.Stderr, "memory: using the lexical development embedder (not semantic); choose another on the Embedding page, see docs/memory.md")
	}

	// Sign-in pages, the people routes, and the routes hosts call (signed with the host's
	// key) to copy the accounts. All more specific than "/api/", so they win.
	mountAccounts(mux, authClient, guard)
	if authClient != nil {
		verifier := &identity.Verifier{Now: time.Now, PublicKey: registry.PublicKey}
		(&accounts.HostAPI{
			Local:  authClient,
			Verify: verifier.Verify,
			Seeded: func(hostID string, result accounts.ApplyResult) {
				fmt.Fprintf(os.Stderr, "accounts: host %s gave this cluster its accounts (version %d)\n", hostID, result.Version)
			},
		}).Register(mux)
	}
	registerClusterReport(mux, *sshTarget, *openbaoURL, guard)
	// The change history: security changes and playbook launches this agent recorded (the
	// cluster pod keeps its own copies under the data directory, not the host's /var/log). Each
	// read is itself recorded, and is refused if that record cannot be written. The cluster has
	// no runs of its own (see the Runs page below), so only the servers' runs are listed there.
	if audit, err := auditlog.Open(filepath.Join(*dataDir, "changes-reads.log")); err != nil {
		fmt.Fprintf(os.Stderr, "change history unavailable: cannot write its read record: %v\n", err)
	} else {
		defer audit.Close()
		registerChanges(mux, guard, changesDeps{SecurityPath: *securityAudit, AnsiblePath: ansible.auditPath, Audit: audit.Record})
	}
	if reader := cluster.InClusterReader(); reader != nil {
		if audit, err := auditlog.Open(*podLogsAudit); err != nil {
			registerPodLogs(mux, reader, nil, guard)
		} else {
			defer audit.Close()
			registerPodLogs(mux, reader, audit.Record, guard)
		}
	}
	// The cluster agent's own calls to its servers' agents (the Runs and Automation pages reach
	// out when they load). Requests are signed with this agent's TLS certificate key, the one
	// every joined host pinned (membership/callback.go); the certificate is made further down.
	var certificates *tlscert.Manager
	hostCaller := &cluster.HostCaller{
		Registry: registry,
		Sign: func(r *http.Request, hostID string) error {
			cert, err := certificates.GetCertificate(nil)
			if err != nil {
				return err
			}
			return membership.SignAsCluster(r, cert, hostID, time.Now())
		},
	}
	(&cluster.FleetRuns{Hosts: hostCaller, RequireUser: guard}).Register(mux)
	registerClusterAutomation(mux, *sshTarget, guard, hostCaller)
	// Runs are a host agent's own work (they act on one machine), so the cluster agent has
	// none; it answers the Runs page with that reason instead of a 404, and the page then
	// asks /api/v1/fleet/runs (below) for the servers' runs.
	(&runsapi.API{Reason: "Runs are the work a server's own agent does on that server, so the cluster agent has none of its own. The runs on each server are listed instead.", RequireUser: guard}).Register(mux)
	mux.Handle("/api/", api.Handler())
	mux.Handle("/", webui.Handler())

	// The assistant acts through the agent's own API, in-process, with the same token a
	// person signs in with, so it can do what the page can and no more. Changes wait for
	// the person's approval in the page.
	// Which AI service the assistant uses is a setting changed from the page (saved in
	// the database; the page-typed key is kept in memory only). The flags give the
	// starting choice and the keys the agent was started with.
	startupKeys := map[string]string{}
	startupKeys["anthropic"], _ = assistantKey(*assistantKeyFile, "ANTHROPIC_API_KEY")
	startupKeys["other"], _ = assistantKey(*assistantKeyFile, "ASSISTANT_API_KEY")
	assistantManager := &assistant.Manager{
		DB:          registry.DB(),
		StartupKeys: startupKeys,
		Startup:     assistant.Settings{Enabled: *enableAssistant, Provider: *assistantProviderFlag, URL: *assistantURL, Model: *assistantModel},
	}
	assistantAPI := &assistant.API{RequireUser: guard, Manager: assistantManager}
	// The service always exists; the Manager decides, per request, whether it may run.
	self := agentapi.Client{HTTP: &http.Client{Transport: agentapi.ServeTransport{Handler: mux}}, URL: "http://agent", Token: token}
	assistantAPI.Service = assistant.New(assistant.Config{
		NewMessage: assistantManager.NewMessage,
		Tools:      clustertools.Tools(self, clustertools.Options{Via: policy.ViaAssistant}),
		CoreTools:  clustertools.AssistantCore,
	})
	defer assistantAPI.Service.Wait()
	if notice := assistantManager.Notice(); notice != "" {
		fmt.Fprintln(os.Stderr, notice)
	} else if *enableAssistant {
		fmt.Fprintln(os.Stderr, "assistant: enabled but not usable yet:", assistantManager.Status().Reason)
	}
	assistantAPI.Register(mux)

	certificates = tlscert.NewManager(filepath.Join(*dataDir, "tls"))
	if identity, ok := podCertificateIdentity(os.Getenv); ok {
		certificates.Identity = identity
	}
	// Ask OpenBao for the key BEFORE the first certificate is made or announced. After a lost
	// volume this is what brings back the key every host pinned, instead of briefly serving
	// (and publishing) a new one. If OpenBao is not ready, the key on disk is used as before.
	if *openbaoURL != "" {
		certificates.Source = &openbao.KeyStore{Addr: *openbaoURL, Role: *openbaoRole}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if _, err := certificates.SyncKey(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "tls key: OpenBao is not ready, using the key on this agent's volume:", err)
		}
		cancel()
	}
	_, leaf, err := certificates.Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot make a certificate:", err)
		os.Exit(1)
	}
	server := &http.Server{
		Addr:              *listen,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		TLSConfig:         &tls.Config{GetCertificate: certificates.GetCertificate, MinVersion: tls.VersionTLS12},
	}
	fmt.Fprintf(os.Stderr, "cluster agent listening on https://%s\n", *listen)
	// Hosts pin the certificate's KEY, so the certificate can be remade without cutting them off.
	fmt.Fprintln(os.Stderr, "key pin (give this to `join -fingerprint`):", tlscert.KeyPin(leaf))
	fmt.Fprintln(os.Stderr, "certificate fingerprint (SHA-256), to check on first visit in a browser:", tlscert.Fingerprint(leaf))
	publishEndpoint(tlscert.KeyPin(leaf), *sshTarget)
	startKeySync(certificates, *openbaoURL, *sshTarget)
	if err := serveTLSUpgradingHTTP(server, ownCertificateName(certificates)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// nodeKeyLister is how the cluster agent reads the host keys that nodes published. Only in a
// pod: with -ssh (development) there is no service account, and hosts then need join tokens.
func nodeKeyLister(sshTarget string) cluster.NodeKeyLister {
	if sshTarget != "" {
		return nil
	}
	return cluster.InClusterNodeKeys()
}

// publishEndpoint tells host agents where this one is, so they can adopt themselves without
// anyone typing an address. It is a no-op outside a pod.
func publishEndpoint(fingerprint, sshTarget string) {
	if sshTarget != "" {
		return
	}
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	url, ok := cluster.InClusterServiceURL("ADAETUM_CLUSTER_AGENT")
	if host == "" || port == "" || !ok {
		return
	}
	const saDir = "/var/run/secrets/kubernetes.io/serviceaccount"
	namespace := membership.EndpointNamespace
	if raw, err := os.ReadFile(saDir + "/namespace"); err == nil && strings.TrimSpace(string(raw)) != "" {
		namespace = strings.TrimSpace(string(raw))
	}
	api := "https://" + net.JoinHostPort(host, port)
	var last string
	go cluster.RunPublishEndpoint(context.Background(), func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		return cluster.PublishEndpoint(ctx, api, saDir+"/token", saDir+"/ca.crt", namespace, url, fingerprint)
	}, func(err error) {
		if message := err.Error(); message != last {
			last = message
			fmt.Fprintln(os.Stderr, "host adoption: cannot publish this agent's address yet (will keep trying):", err)
		}
	})
}

// nodeLister returns how the cluster agent learns which servers Kubernetes lists.
//
// In a pod it uses the read-only service account. With -ssh (development) it
// reads the nodes of a remote cluster, read-only.
func nodeLister(sshTarget string) cluster.NodeLister {
	if sshTarget == "" {
		return cluster.InClusterNodes()
	}
	inspector := newInspector(sshTarget)
	return func(ctx context.Context) ([]string, error) {
		raw, err := inspector.KubectlJSON(ctx, "nodes")
		if err != nil {
			return nil, err
		}
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		names := make([]string, 0, len(list.Items))
		for _, item := range list.Items {
			names = append(names, item.Metadata.Name)
		}
		return names, nil
	}
}

var _ membership.Ingester = (*cluster.Registry)(nil)

// assistantKey finds an AI service API key (env names the variables to try): a private file if one is named, else the
// environment. The key is never printed or logged. A non-empty reason says what is
// wrong, in words an operator can act on.
func assistantKey(file string, env ...string) (key, reason string) {
	if len(env) == 0 {
		env = []string{"ANTHROPIC_API_KEY"}
	}
	if file != "" {
		value, mode, err := realSystem().readToken(file)
		switch {
		case err != nil:
			return "", "the key file could not be read: " + err.Error()
		case mode.Perm()&0o077 != 0:
			return "", "the key file must be readable only by its owner (mode 600)."
		case value == "":
			return "", "the key file is empty."
		}
		return value, ""
	}
	for _, name := range env {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return value, ""
		}
	}
	return "", "no API key: pass -assistant-key-file or set " + strings.Join(env, " or ") + "."
}

// keySyncEvery is how often the agent compares its TLS key with OpenBao's. OpenBao is not
// configured until after this agent first starts, so this is also how soon after that the key
// is first stored; a rotation is picked up within the same time.
var keySyncEvery = 5 * time.Minute

// startKeySync keeps this agent's TLS key in step with OpenBao (see tlscert.Manager.SyncKey and
// internal/openbao). It never stops the agent: OpenBao being absent, sealed or not yet set up is
// reported once per distinct reason and retried. When the key changes, hosts are told the new
// pin the same way as at startup.
func startKeySync(certificates *tlscert.Manager, url, sshTarget string) {
	if url == "" {
		return
	}
	certificates.OnKeyChanged = func(leaf *x509.Certificate) {
		fmt.Fprintln(os.Stderr, "tls key: switched to the key held in OpenBao; new key pin:", tlscert.KeyPin(leaf))
		publishEndpoint(tlscert.KeyPin(leaf), sshTarget)
	}
	go func() {
		last := "?" // so the first outcome, good or bad, is always said once
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_, err := certificates.SyncKey(ctx)
			cancel()
			message := ""
			if err != nil {
				message = err.Error()
			}
			if message != last {
				last = message
				if message != "" {
					fmt.Fprintln(os.Stderr, "tls key: not synced with OpenBao yet (will keep trying):", message)
				} else {
					fmt.Fprintln(os.Stderr, "tls key: in step with OpenBao")
				}
			}
			time.Sleep(keySyncEvery)
		}
	}()
}

// previewLimit reads how many preview pull requests may be open. Anything that is not a
// number from 1 to 10 is 0, which refuses new previews instead of allowing too many.
func previewLimit(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 1 || n > 10 {
		return 0
	}
	return n
}

// previewLifetime reads how long a preview pull request may stay open, in hours. Anything
// that is not a number from 1 to 168 is 0, which turns the sweep off rather than closing
// previews on a guessed schedule.
func previewLifetime(value string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 1 || n > 168 {
		return 0
	}
	return time.Duration(n) * time.Hour
}
