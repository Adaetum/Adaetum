# Bootstrap

This directory holds the scripts and runbooks used to bring up the first server
from bare metal and establish the initial platform stack. All bootstrap secrets
are generated locally on the first server and are disposable.

## Phases (summary)

- Phase 10: First-boot profile and runtime-payload intake
- Phase 20: Break-glass first server + local secret generation
- Phase 30: Automation without authority (RKE2, Rancher, Gitea; Argo CD optional and typically deferred)
- Phase 40: Introduce OpenBao (authority layer)
- Phase 50: Install the minimal Argo CD + Gitea control pair
- Phase 60: Seed the repo and complete GitOps handoff
- Phase 70: GitOps realization gate
- Phase 90: Late live-state reconciliation
- Phase 99: Destroy bootstrap authority and export the recovery kit

## Scripts

- `Phase-10/run-phase10.sh`: Validate the copied profile and runtime payload.
  `bundle-bootstrap` installs `task` and `kubectl` with Homebrew before Phase 10 runs. Repository hooks, Kickstart compilation,
  and pods contract checks run in checkout and publication workflows instead.
- `Phase-20/run-phase20.sh`: Generate local bootstrap secrets.
- `Phase-30/run-phase30.sh`: Run Ansible to install the platform components.
- `Phase-40/run-phase40.sh`: Initialize OpenBao and apply post-OpenBao config.
- `Phase-50/run-phase50.sh`: Install the minimal Argo CD + Gitea control pair. Optional envs
  `INGRESS_INTERNAL_VIP`, `INGRESS_EXTERNAL_VIP` pin ingress VIP settings and
  persist them for recovery export (otherwise kube-vip can DHCP a VIP later).
  `CLUSTER_LOCAL_DOMAIN` is optional and defaults to a
  `.local` form derived from `CLUSTER_DOMAIN` (for example, `example.services`
  becomes `example.local`).
  Authentik bootstrap values are split by ownership before handoff:
  `authentik-encryption` holds the migration-gated encryption key,
  `authentik-postgresql` holds the active database credentials, and
  `authentik-admin` holds the reconciled administrator value. Phase 40 records
  those values under separate OpenBao application paths before Phase 99 removes
  the local bootstrap secret directory.
- `Phase-60/run-phase60.sh`: Seed the repo and complete the Gitea -> Argo GitOps handoff.
  For the opinionated setup path, Phase 60 source-repo seeding can reuse the
  setup `GITHUB_SYNC_TOKEN` when that token is a normal git-capable GitHub
  token; separate GitHub App credentials remain optional rather than mandatory
  for that workflow.
  `PHASE60_MODE=handoff` exits after repo seed and Argo handoff,
  `PHASE60_MODE=realize PHASE60_RECONCILE_ONLY=1` runs the warning-only
  realization path used by Phase 70, and `PHASE60_MODE=full` runs both in one
  invocation.
- `Phase-70/run-phase70.sh`: Prove GitOps is usable and stable, including the
  ansible-runner image/pull path and critical realization checks.
- `Phase-90/run-phase90.sh`: Reconcile the late live-state credentials that can
  only be finalized once the applications are actually running. This includes
  Authentik and Grafana admin-password alignment.
- `Phase-90/run-phase99.sh`: Export the recovery kit and remove bootstrap-local authority.
- `prepare-runner-host.sh`: Label the bundle for SELinux and make the key the runner pod uses
  to manage its own node. Run by the host agent after every new bundle.
- `finish-first-boot.sh`: Release the full set of applications, mark first boot finished and
  remove its credentials. The host agent's last step.
- `bundle-bootstrap`: Run one of these steps, named by `BOOTSTRAP_STEP`, with its log,
  progress and result recorded. The host agent (`adaetum/agent`, procedure `first-boot`)
  calls it once per step and owns the order, the retries and the record of what is done; see
  `docs/firstboot-rework.md`. It expects the OS install to have provisioned Homebrew.

Per-phase logs:
- `bundle-bootstrap` writes a separate log per step under
  `$(dirname "$BUNDLE_BOOTSTRAP_LOG_FILE")/bootstrap-phases/` by default.
- Override with `BOOTSTRAP_PHASE_LOG_DIR`.

Failure analytics:
- Bootstrap now emits structured JSONL diagnostics alongside human logs by default.
- Default artifact root: `$(dirname "$BUNDLE_BOOTSTRAP_LOG_FILE")/bootstrap-phases/diagnostics/`.
- The JSONL file is keyed by `BOOTSTRAP_RUN_ID` and records fields such as
  `phase`, `step`, `component`, `operation`, `severity`, `exit_code`,
  `duration_seconds`, `failure_kind`, `resource_ref`, `summary`, and linked
  `evidence_paths`.
- Control env vars:
  - `BOOTSTRAP_DIAGNOSTICS_ENABLED=1`
  - `BOOTSTRAP_DIAGNOSTICS_JSON_ENABLED=1`
  - `BOOTSTRAP_DIAGNOSTICS_DIR=/var/log/bootstrap/diagnostics`
  - `BOOTSTRAP_DIAGNOSTICS_STDOUT_EXCERPT_MAX=1200`
  - `BOOTSTRAP_DIAGNOSTICS_STDERR_EXCERPT_MAX=1200`
- Common `failure_kind` values include `chart-fetch`, `image-pull`, `dns`,
  `http`, `rollout`, `kubernetes-api`, `auth`, `secret`, `timeout`, and `config`.
- Large failure captures live under the diagnostics evidence directory rather
  than as standalone component-specific debug logs.

## Expected secret directory

By default, secrets are written to `/var/lib/bootstrap-secrets` with `0700`
permissions. Override with `BOOTSTRAP_SECRET_DIR`. Phase 99 removes this
directory after the encrypted recovery export succeeds. The first-boot environment files, the
log uploader and the installed kickstart copies can also hold credentials. The finish step
removes them on every node, joining nodes included, before it marks first boot finished.
Until then they stay, because an unfinished first boot needs them to continue.

## Usage (break-glass)

The agent runs first boot by itself on a new machine. To continue a stopped one, publish the
fix (`task bundle:publish:external`) or press Try again on the agent's Runs page.

To run a single step by hand while the agent is not running it:

```bash
sudo BOOTSTRAP_STEP=phase60 /opt/ansible-runner/ansible/ansible-scripts/bundle-bootstrap
```

The agent does not count a step run by hand as done; it checks and runs it again.

`BOOTSTRAP_OPENBAO_AUTO_UNSEAL=1` only submits locally held Shamir shares while
Phase 40 is running. Restart-time auto-unseal requires the independent Transit
seal inputs documented in `ansible/.env.template`; it is not provided by this
bootstrap switch.

The supported first-boot contract is:
- OS install provisions Homebrew in the standard Linux path.
- `bundle-bootstrap` uses Homebrew to ensure `task` and `kubectl` exist before
  Phase 10.
- Phase 10 requires `task` for profile and runtime-payload intake validation;
  it does not require Git metadata or a repository hook runner.

## Bootstrap endpoints

- Kickstart files and bootstrap logs are served via `https://bootstrap.example.services`.
- Access is token-gated with the shared KS token.
- Example:
  - `https://bootstrap.example.services/ks/rocky10-server.ks?token=REDACTED`
  - `https://bootstrap.example.services/logs?token=REDACTED`

## References

- `wiki/servers/bootstrap-phases.md`
- `wiki/servers/break-glass-rebuild.md`
- `wiki/servers/rotation-and-burn.md`
