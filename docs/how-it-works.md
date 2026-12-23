# How Adaetum works

The longer explanation behind the [README](../README.md): what happens when,
who owns what, how it is secured, and what gets installed.

<a href="../images/main.png">
  <img src="../images/main-crop.png" alt="A chained and locked Adaetum operator's book in a stone sanctuary" width="100%">
</a>

Adaetum composes mature upstream projects into one operating model: Gitea holds
the in-cluster desired state, Argo CD reconciles it, OpenBao owns application
secrets, Authentik guards operator-facing services, and Ansible keeps the hosts
aligned.

## One system, three operating moments

<a href="../images/operating.png">
  <img src="../images/operating-crop.png" alt="Adaetum operating model shown as Day 0, Day 1, and Day 2 plus" width="100%">
</a>

### Day 0 — Activate

Run `task init` from a fresh checkout. Adaetum creates or reuses a standalone
private recovery repository, reviews the public platform profile, authorizes
the supported providers, verifies Rocky Linux media, and produces the installer
for the first physical host or VM.

The installed node moves through explicit bootstrap phases: input validation,
temporary secret creation, RKE2 activation, OpenBao initialization, the
Gitea/Argo CD control-pair handoff, GitOps realization, late live-state
reconciliation, and encrypted recovery export.

### Day 1 — Prove and grow

Verify storage, ingress, identity, secrets, observability, and GitOps. Add
server or workload nodes when the first node is stable. The initial install is
deliberately single-node; availability grows with the cluster instead of being
pretended into existence during bootstrap.

### Day 2+ — Operate through Git

Routine platform changes flow through the in-cluster Gitea repository and Argo
CD. The packaged Ansible runner performs bounded host reconciliation, while
`dnf-automatic` and Kured coordinate updates and reboots one node at a time by
default. Gitea can push-mirror outward to the private GitHub recovery repository
without turning GitHub into a second writable source of truth.

Whether a change comes from a person, a script, or an AI assistant, the path is
the same: edit desired state, review the diff, commit it, and let the cluster
reconcile.

## How the ownership model works

| Boundary | Authority |
| --- | --- |
| Public cluster configuration | [`platform.yaml`](../platform.yaml) in your private recovery repository |
| Installer and bootstrap implementation | [`ks-src/`](../ks-src) and [`ansible/`](../ansible) |
| In-cluster product stack | [`pods/`](../pods) |
| Day-2 desired state | The cluster's Gitea repository, reconciled by Argo CD |
| Application secrets | OpenBao, delivered through scoped CSI or External Secrets paths |
| Disaster recovery copy | Your standalone private GitHub repository and encrypted recovery export |

`platform.yaml` is the single public, non-secret configuration contract.
Generated `.env` values, `pods/cluster-config/cluster-config.env`, rendered
manifests, installers, and recovery archives are outputs—not competing sources
of truth.

GitHub does not allow private forks of a public repository. Adaetum therefore
uses a standalone private recovery repository. Setup configures `origin` and
`upstream` in a temporary checkout without changing the checkout you launched from.

## Security is part of the architecture

<a href="../images/security.png">
  <img src="../images/security-crop.png" alt="Adaetum security model illustrated as protected systems and identities" width="100%">
</a>

Adaetum treats access, secrets, policy, patching, and recovery as platform
concerns rather than cleanup work:

- Tailscale provides the operator and node overlay, including Tailscale SSH.
- Authentik protects the normal routed operator interfaces.
- OpenBao becomes the authority for Adaetum-managed application credentials.
- External Secrets and the Secrets Store CSI driver deliver scoped workload
  copies without making Kubernetes Secrets the master record.
- Kubewarden and Kubescape provide admission policy and security feedback.
- Prometheus, Grafana, and Alertmanager expose platform health.
- `dnf-automatic` and Kured apply host updates with a cluster lock, drain
  safety, maintenance controls, and a default reboot concurrency of one.
- Phase 99 exports encrypted recovery material before removing transitional
  bootstrap authority.

Security-first does not mean magic. A single-node cluster will have downtime
during a host reboot, and workload availability on a multi-node cluster still
depends on replicas, storage placement, and valid PodDisruptionBudgets.

### Who trusts whom

By default, everyone and everything inside an install trusts each other. Teams
that need separation can add it with Kubernetes network policies (which apps may
talk to each other) and sign-in rules in Authentik (who may open which app).
Beyond policies on a few internal services, neither is set up for you. Roles in
Adaetum's own page [cover the whole cluster](../adaetum/agent/docs/auth.md), and it
is not multi-customer hosting.

## What gets deployed

| Capability | Upstream projects |
| --- | --- |
| Host and Kubernetes foundation | Rocky Linux 10, Ansible, RKE2, Rancher, Longhorn, cert-manager |
| GitOps and source control | Argo CD, Gitea, Gitea Actions |
| Secrets, identity, and policy | OpenBao, External Secrets, Secrets Store CSI, Authentik, Kubewarden, Kubescape |
| Networking and edge | Tailscale, ingress-nginx, external-dns, Cloudflare, cloudflared, kube-vip |
| Operations | Prometheus, Grafana, Alertmanager, Kured |
| Adaetum's own software | Host agent and web app (Go, React), sign-in service (Bun, Better Auth), embedding service |

Adaetum is activation and integration code. Those upstream applications remain
the operator-facing products, with their own APIs, interfaces, and release
cycles.

## The agent and web app

The Adaetum agent is a single Go binary that runs directly on each host, outside
Kubernetes, so it keeps working while RKE2 is down. A built-in web app on top of
it is where an operator sees the state of the platform and acts on it:

- **Overview:** overall health and an ordered list of what needs attention.
- **Workloads:** one card per application, with a plain-language setup score for
  resources, scaling and storage.
- **Cluster:** which servers run the agent, host details, and Adaetum updates
  with a stable or beta channel.
- **Add an app:** search public Helm charts and container images and turn a result
  into a reviewable draft in the repository's own `pods/` layout.
- **Automation, Security, People, Settings:** run catalogued Ansible playbooks
  (off by default, with a rehearsal first and a record of every launch),
  time-limited security switches, accounts, and the optional assistant.

It is read-only by default and does not run commands on servers; it launches
Ansible, which stays the one way hosts are changed. An optional AI assistant
(Anthropic Claude, or an OpenAI-compatible service for testing) is off until
you choose and enable it, and it asks before changing anything. A read-only
[Model Context Protocol](https://modelcontextprotocol.io) server lets other AI
assistants inspect a host the same way.

The design goal is **recovery login**: with the cluster down, you sign in on a
host with your own account and repair it. That work is in progress; see
[recovery login](../adaetum/agent/docs/recovery-login.md), the
[agent README](../adaetum/agent/README.md) and
[memory and the assistant](../adaetum/agent/docs/memory.md).

## Project status and boundaries

- Rocky Linux 10 is the stable installer target.
- Ubuntu 24.04 support is experimental and disabled by default.
- The supported external integrations are GitHub, Cloudflare, and Tailscale;
  Adaetum does not claim an untested provider-plugin abstraction.
- Installation requires an active internet connection on the target machine;
  there is no offline install.
- Bootstrap is optimized for one node at install time. Additional nodes and
  higher availability come afterward.
- Major design changes may require deliberate adoption in the private recovery
  repository; Adaetum does not promise an in-place compatibility API between
  every architecture generation.
- Adaetum does not implement OpenShift-specific APIs, Operators, routes, or
  enterprise support contracts; workloads depending on them require migration.
