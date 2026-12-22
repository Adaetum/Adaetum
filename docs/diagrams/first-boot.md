# Diagram source: first boot

Source notes for an animated diagram of how a blank machine becomes a one-node
cluster, **as the code works today**: the kickstart fragments in `ks-src/`, the host
agent's `first-boot` procedure and `ansible/ansible-scripts/`. The design and what is
still open are in `docs/firstboot-rework.md`. This path has not been watched on a real
machine yet.

**One sentence:** the installer ISO puts a minimal system on disk; on first boot the
host agent joins the tailnet, downloads the bootstrap bundle from the Worker, and runs a
chain of phases that builds the cluster, moves its secrets into OpenBao, hands control
to Git, and then destroys its temporary authority.

## Actors

| Actor | What it is |
|---|---|
| **Installer ISO** | Rocky Linux installer plus the kickstart and the host agent. |
| **Kickstart** | The unattended install script that partitions, installs packages, writes the first-boot settings and enables the agent. |
| **Worker + R2** | Serves the runtime environment file and the bundle, gated by the shared token. Also receives uploaded logs. |
| **Tailscale** | The tailnet the node joins and the source of the "start or join" decision. |
| **Host agent** | `adaetum-agent serve -first-boot`, enabled by the kickstart. Runs every step below, records each one, and answers on the network the whole time. |
| **Bootstrap phases** | The shell scripts and one Ansible playbook in the bundle. The agent starts them one at a time. |
| **The cluster** | RKE2, then the platform, then OpenBao, Argo CD and Gitea. |

## Order

### A. Install (before the first reboot)

1. The ISO boots and the kickstart runs. It prepares storage, partitions, and
   installs packages.
2. In `%post` (installer context) it copies the **host agent** binary from the install
   media to `/usr/local/bin/adaetum-agent`, and fails the install if it is missing.
   It copies the screen program the same way when the media has it. Development media also
   carries the sign-in service.
3. In `%post` it writes the first-boot settings: `/etc/tailscale-firstboot.env` and
   `/etc/ansible-bundle-bootstrap.env` (mode 0600; cluster names, the runtime env URL, the
   shared token, Tailscale OAuth client id and tags), the log-upload timer, and the
   **host agent** unit.
4. It creates the host agent's **access token** once
   (`/etc/adaetum/agent-token`, never rotated on a rerun) and enables the agent
   service. It writes a console banner showing where the agent answers.
5. It sets up the **machine's screen** (`72-screen.ksfrag`): a small program
   ([`adaetum/screen`](../../adaetum/screen/README.md)) that draws a read-only page the agent
   serves on `127.0.0.1:28480`. It shows first boot, then the cluster's state. If it can't be
   installed or started, the console keeps its login prompt and first boot is not affected.
6. The install finishes and the machine reboots into the new system. The design
   assumes the install media is ejected by then and never used again.

### B. Host readiness and delivery

The agent's `first-boot` procedure, in this order. Each step is checked first and passed
over when it is already done:

1. **Host readiness.** Waits for a default route and a synchronized clock (TLS depends on
   it), and checks free disk space.
2. **Runtime payload.** Downloads `bootstrap-runtime.env` from the Worker with the shared
   token and saves it to `/etc/bootstrap-runtime.env`. This is where run-time secrets
   arrive.
3. **Intake.** Checks that the settings and the payload are usable. Changes nothing.
4. **Tailnet.** Creates a debug account only if one is configured, requests an OAuth
   access token, creates a **one-time auth key** (valid one hour) carrying the node's
   tags, and joins the tailnet.
5. **Start or join.** Reads the tailnet's peers. If another peer already has both
   `tag:cluster` and `tag:server`, this node will **join**; if not, it will **start** the
   cluster. An offline peer still counts. The decision is written down once and kept.
6. **Bundle.** `ansible-runner-bundle.tar.gz` comes from the Worker/R2, is checked against
   its SHA-256, and is unpacked to `/opt/ansible-runner`. This is the bootstrap code; the
   ISO does not contain it.

### C. Local secrets

The agent creates the temporary secrets in `/var/lib/bootstrap-secrets` (mode 0700). This
is Phase 20.

### D. The phases

The agent starts each phase through `bundle-bootstrap`, one step at a time, and records the
result against the bundle it ran with. Logs go to `/var/log/bootstrap-phases/` and are
uploaded to R2.

| Phase | What it does |
|---|---|
| **10** | Read-only check of the profile and runtime payload. Creates no state. |
| **30** | Runs `platform-bootstrap.yml`: RKE2, the network plugin, storage (Longhorn), certificates, Rancher, ingress, the public tunnel. |
| **40** | Waits for storage, initializes OpenBao, sets its restart auto-unseal, and writes the surviving secrets into it. |
| **50** | Installs the minimal Argo CD and Gitea. |
| **60** | Seeds the cluster repository into Gitea, points Argo CD at it, pins the ingress VIP, and waits for Gitea to take over. |
| **70** | Proves GitOps works: the runner image is in the registry, the app-of-apps exists, and critical apps settle. |
| **90** | Finishes credentials that need running apps and writes them back to OpenBao. |
| **99** | Exports the recovery kit, then destroys the local bootstrap secrets. Skipped on joining nodes. |

### E. Finish

The last step releases the full set of applications, removes the runtime env file, the log
uploader and the installer's kickstart copies (they can contain the shared token), and then
writes `/var/lib/tailscale-firstboot.done`.

## Secret authority over time

| Moment | Authoritative store |
|---|---|
| Before Phase 20 | The runtime env file (delivered by the Worker). |
| Phase 20 to 40 | The local directory `/var/lib/bootstrap-secrets`. |
| Phase 40 onward | OpenBao. |
| After Phase 99 | OpenBao only, plus the exported recovery kit. |

## Handoff barriers

- **Install media to disk.** After `%post`, the media is not used again. Everything
  later comes over the network.
- **Anaconda to the agent.** The kickstart does not run bootstrap. It enables the
  agent, which starts on the first real boot.
- **ISO to Worker/R2.** The ISO carries only identifiers and the shared token; the
  runtime env and the bundle are fetched. A fix to the bundle ships without a new
  ISO.
- **Host readiness to bootstrap.** Tailscale joined and start/join decided. A node
  that chooses "join" with no live server to join fails here with a clear message.
- **Local files to OpenBao** (Phase 40). The one authority transition.
- **Bootstrap to GitOps** (Phase 60). Argo CD now follows the Gitea repository.
- **Configured to proven** (Phase 70). Nothing continues on configuration alone.
- **Ladder removed** (Phase 99). Bootstrap-local authority is destroyed only after
  the recovery export succeeds.

## Security barriers

- **Shared token gate.** The Worker serves the runtime env and bundle only to
  requests carrying the shared token. Logs print the URL with the token redacted.
- **Root-only files.** `/etc/tailscale-firstboot.env` is mode 0600; the local
  secret directory is mode 0700.
- **Short-lived node credential.** A node joins the tailnet with a one-time auth
  key that lasts one hour and carries only the node's tags, minted from a scoped
  OAuth client.
- **Cleanup after success.** The env files, the log uploader and the kickstart copies
  that could hold the shared token are deleted. Until then they are kept, because an
  unfinished first boot needs them to continue.
- **Local secrets die.** Phase 99 removes `/var/lib/bootstrap-secrets` only after
  the encrypted recovery export succeeds.
- **Host agent.** It listens beyond loopback only with its access token and a
  self-signed HTTPS certificate. First boot is the one time it prepares its own machine;
  after that, changes go through Ansible (see `agent-host-interaction.md`).
- **Joining nodes** do not run Phase 99, because they never created the bootstrap
  authority.

## Failure and retry

- **The machine stays on.** A failed step stops first boot, not the machine or the agent.
  The machine's screen names the step and the kind of problem, the agent's Runs page has the
  details, and the logs are
  uploaded (`task fetch-logs`).
- **An outage** (network, a slow registry) is tried again by itself, less and less often.
- **A fix** is published with `task bundle:publish:external`. The agent compares the
  published bundle every minute, fetches a changed one, and continues from the failed step.
- **Try again** on the Runs page repeats the step with the bundle it has.
- **After the burn** the credentials for fetching a bundle are gone, so only the finish step
  is left to repeat.

## Animation notes

Suggested frames: ISO boots, disk fills with the agent and its settings; reboot; the node reaches
out to the Worker (token shown as a key that opens a door); the clock and network
check; Tailscale join with a one-hour key; the start/join fork; bundle download;
nine phases as a ladder where the secret-authority label moves from "files" to
"OpenBao"; the last rung is removed. One frame should show a phase failing, a new
bundle arriving, and the ladder continuing from that rung.
