# Questions and answers

Short answers first. For the full picture see [How Adaetum works](how-it-works.md).

## What is Adaetum?

An open-source platform that installs RKE2 Kubernetes on a Rocky Linux machine
you own and wires up GitOps (Argo CD, Gitea), secrets (OpenBao), identity
(Authentik), policy, monitoring and recovery. It is made for homelab and small
self-hosted operators who want the whole stack, not just a cluster.

## Is it production ready?

Every tagged release (currently 0.7.0) is considered production ready, and it is
the version to run. As with any software, a new release can ship with bugs or
breaking changes, so read the release notes before upgrading. `main` and every
other branch are alpha: they change frequently and can break. The Adaetum agent and web app have
their own version numbers, and each release names the agent it includes. Rocky Linux 10 on a single machine is the supported starting
point. The [public roadmap](../TODO.md) lists what remains.

Adoption is still low. As it grows and more people contribute, Adaetum will
adopt more of the standard, industry-normal practices for release management,
such as a regular release cadence, formal release candidates, and clearer
upgrade and support guarantees. See the
[versioning policy](versioning.md) for how releases work today.

## How is it different from k3s?

Adaetum uses RKE2, not k3s. Both come from the Rancher and SUSE family. k3s is
the lightweight distribution built for small and edge machines. RKE2 is the
security-focused one, hardened to CIS benchmarks with a FIPS-capable build, which
suits a security-first platform. Neither installs GitOps, secrets, identity,
policy or recovery. Adaetum adds those, so it is a larger system than k3s on its
own. If all you want is a small cluster, k3s alone is lighter.

## How is it different from OpenShift?

OpenShift is a commercial platform with support contracts and its own APIs and
Operators. Adaetum is an MIT-licensed, community alternative built from upstream
projects on RKE2. It is a different operating model, not an API-compatible
clone, so workloads that depend on OpenShift-specific APIs need migration.

## How is it different from Talos Linux and Omni?

They cover similar ground: declarative Kubernetes and host lifecycle across
machines you own. Talos is an immutable operating system with no shell, managed
through an API. Adaetum keeps a normal Rocky Linux host, so you keep package,
service and Ansible-level control, and it handles patching, draining and rolling
reboots for you.

## Which operating systems does it support?

Rocky Linux 10 is the stable target. Ubuntu 24.04 is experimental and disabled
by default.

## Do I need more than one machine?

No. Install is always a single node, and you add more later when the first one
is stable.

## What hardware does a node need?

The minimum runs the platform and a few small apps. On it you will want to turn
things off to make room, so treat it as a floor, not a target. Apps with large
data (photos, files) are what use up memory and disk first.

| | Cores | Processor (roughly) | Memory | Disk |
| --- | --- | --- | --- | --- |
| Minimum | 4 | Core i3, Ryzen 3 | 16 GB | 256 GB |
| Recommended | 6 | Core i5, Ryzen 5 | 24 GB or more | 512 GB |
| Preferred | 8 or more | Core i7 or better, Ryzen 7 or better | 32 GB or more | 1 TB |

The processor column is a rough guide to the class of chip, not a requirement:
use the core count, and a recent generation (the development machine's chip is
from 2018).

**Network:** 1 GbE is enough, and it is what the development machine uses. Nodes
that share a local network get more from a faster link as that group grows.
From about four machines on the same LAN, consider a 2.5 GbE adapter for each
one; inexpensive USB ones cost around $10 and give the cluster's own traffic
between nodes more room. With a smaller local group, or most nodes remote, it
matters much less and you can skip it.

For reference, the development machine is a single virtual machine on ESXi with
8 virtual cores on an Intel Core i7-8700T (2.4 GHz, an older 35 W desktop-class
processor), about 14 GB of memory and a 62 GB disk. It runs the full platform
(about 45 Argo CD applications, 116 pods). It runs, but it is very tight:
memory is nearly all used and the disk is about 77% full. The processor is
the least strained: load averages were about 1.5 to 4.5 on 8 cores, and
CPU use was around 45% when sampled, higher while pods were starting. That is below even
the minimum above on memory and disk, so expect to turn things off on anything
that small.

## What accounts and tools do I need?

A GitHub, Cloudflare and Tailscale account, which setup walks you through
connecting. GitHub Actions fetches and verifies Rocky Linux and builds the
installer, so nothing large is built on your computer and Docker is not needed.

## Where does my configuration live, and can I leave?

In a standalone private repository you own, with the public settings in
[`platform.yaml`](../platform.yaml). Everything it deploys is an upstream open-source
project, and Adaetum is MIT-licensed, so you are not tied to a proprietary
control plane.

## Can an AI assistant operate it?

Yes, through the same path as a person: edit the desired state, review the diff,
commit it, and let the cluster reconcile. The web app also has an optional
assistant and a read-only MCP server. See
[The agent and web app](how-it-works.md#the-agent-and-web-app).

## What does the name mean and how is it said?

It is said "uh-day-tum" and is a play on *adytum*, the inner sanctuary of a
Greek temple: a protected source of truth for your infrastructure.
