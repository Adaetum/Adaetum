<div align="center">

# Adaetum

**Your own private cloud, on machines you own.**<br>
One guided setup turns a spare computer into a complete, secured server platform, and keeps the plan to rebuild it.

<a href="https://cdn.jsdelivr.net/gh/Adaetum/Adaetum@main/images/demo/rent.mp4">
  <img src="images/demo/rent-preview.webp" alt="Cartoon: Gary pays rent on his films, music and photos. Maya runs hers on three servers at home." width="100%">
</a>

<a href="https://cdn.jsdelivr.net/gh/Adaetum/Adaetum@main/images/demo/rent.mp4">▶ Watch with sound (16 seconds)</a>

[Get started](#get-started) · [How it works](docs/how-it-works.md) · [Questions](docs/faq.md) · [Compare](docs/comparison.md) · [Releases](https://github.com/Adaetum/Adaetum/releases)

</div>

## What you get

- **A whole platform, already wired together.** Kubernetes, sign-in, passwords, storage, monitoring and updates, not a pile of parts.
- **Everything written down.** Your setup lives in a private repository you own. Change the plan and the cluster follows it.
- **A way back.** The plan and an encrypted recovery kit live outside the cluster, ready for the day a machine dies.
- **Room to grow.** Start with one machine and add more when you need them.
- **No rent.** Free, MIT-licensed, and built from open-source projects you can inspect.

## Why it matters: "Just This Once"

A quick fix nobody wrote down, and what happens eight months later.

<a href="https://cdn.jsdelivr.net/gh/Adaetum/Adaetum@main/images/demo/just-this-once.mp4">
  <img src="images/demo/just-this-once.jpg" alt="Play the film: Maya changes a setting by hand, and the cluster puts it back to match the plan" width="100%">
</a>

<p align="center"><a href="https://cdn.jsdelivr.net/gh/Adaetum/Adaetum@main/images/demo/just-this-once.mp4">▶ Watch the film (1 minute 13 seconds)</a></p>

## See what needs you

Plain words, most important first. Plug a monitor into a server to see this screen, or open the web app from another device to look closer and act.

<img src="images/demo/server-screen.webp" alt="The screen on a server: a list of problems in plain words, beside each server's processor and memory use" width="100%">

<sub>The real screen, showing example data.</sub>

## Get started

You need a computer to run setup on, a machine to install to, and GitHub, Cloudflare and Tailscale accounts. Setup walks you through connecting them.

| | Cores | Memory | Disk |
| --- | --- | --- | --- |
| Minimum | 4 | 16 GB | 256 GB |
| Recommended | 6 | 24 GB or more | 512 GB |

1. Install [Task](https://taskfile.dev/docs/installation), then run:

   ```bash
   git clone https://github.com/Adaetum/Adaetum.git
   cd Adaetum
   task init
   ```

2. Answer the questions in the setup window. You choose a **recovery password** here: keep your own copy somewhere safe. GitHub then builds your installer.
3. Start the new machine from that installer. Keep it online, because it does not install offline.

> [!WARNING]
> The installer erases the disk it installs to.

Want to look first? `task init:dryrun` shows every step and changes nothing. The [setup guide](setup.md) covers the rest.

## Is it for you?

**Yes**, if you want the whole stack for a home, small team or small business, on hardware you control.

**Probably not**, if you have one small app ([k3s](https://k3s.io) is lighter), need a support contract, or host customers who must be kept apart.

Run a [release](https://github.com/Adaetum/Adaetum/releases) (currently 0.7.0), which is considered production ready. `main` is alpha and can break. Rocky Linux 10 is the supported system.

## Under the hood

<details>
<summary><b>What it installs</b></summary>
<br>

| Job | Projects |
| --- | --- |
| Machines and Kubernetes | Rocky Linux 10, Ansible, RKE2, Rancher, Longhorn, cert-manager |
| The plan, and following it | Gitea, Argo CD |
| Passwords, sign-in and rules | OpenBao, External Secrets, Authentik, Kubewarden, Kubescape |
| Network | Tailscale, ingress-nginx, Cloudflare, external-dns, kube-vip |
| Watching and updating | Prometheus, Grafana, Alertmanager, Kured |

These are the platform. Your own apps go on top.

</details>

<details>
<summary><b>How it works, in four steps</b></summary>
<br>

1. **Setup** creates your private recovery repository and an installer made for you.
2. **The first machine** installs itself, starts the cluster and locks down its temporary credentials.
3. **Git takes over.** Gitea holds the plan, and Argo CD keeps the cluster matching it.
4. **Upkeep runs itself.** Machines update and restart one at a time.

[Read the full explanation](docs/how-it-works.md), including who owns what and the security model.

</details>

<details>
<summary><b>How it compares</b></summary>
<br>

| Instead of | The difference |
| --- | --- |
| OpenShift | Smaller, free and community-run. Not API-compatible, and no support contract |
| Talos with Omni | Keeps a normal Linux host you can log in to, and includes the platform on top |
| RKE2 or k3s alone | Adds sign-in, secrets, monitoring and recovery, so it is heavier |

[Read the honest comparison](docs/comparison.md), including where Adaetum is weaker.

</details>

<details>
<summary><b>All documentation</b></summary>
<br>

- **Use it:** [setup and recovery](setup.md), [questions](docs/faq.md), [host maintenance](docs/host-maintenance.md), [the agent and web app](adaetum/agent/README.md)
- **Understand it:** [how it works](docs/how-it-works.md), [architecture audit](docs/audit.md), [integrations](docs/integrations.md), [licenses](docs/licenses.md)
- **Follow it:** [roadmap](TODO.md), [versioning](docs/versioning.md), [release evidence](docs/release-evidence.md), [maintainer process](docs/maintainer-process.md)
- **Get help:** [support](SUPPORT.md), [security policy](SECURITY.md)

</details>

---

[Contributions are welcome](CONTRIBUTING.md) under the [Code of Conduct](CODE_OF_CONDUCT.md). [MIT licensed](LICENSE).

<sub>Say it "uh-day-tum". It is a play on *adytum*, the inner sanctuary of a Greek temple.</sub>
