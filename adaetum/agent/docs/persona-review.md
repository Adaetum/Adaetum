# Agent web persona review

A product-capability review of `adaetum/agent/web`, done by role-playing users
who read the UI source, the Go agent's routes and the docs. No running backend
was used, so this says what exists and what is missing. It cannot say how the
UI feels to use; that needs a browser pass.

The question behind it: the agent web should be one place to do the most common
things to a Kubernetes cluster. What is missing, for whom?

Verdicts: full, partial or none (the user falls back to kubectl, SSH or another
tool). A gap is only listed when a persona hit it end to end.

## Round 1: operators

Personas: Sam (homelabber), Priya (platform engineer), Dev (app developer),
Marcus (security admin), Dana (backup and recovery steward), Jordan (on call at
3 a.m.).

### Gaps, ranked by how many personas raised them

| # | Gap | Raised by | Effort | Smallest useful version |
|---|---|---|---|---|
| 1 | Pod logs | Priya, Dev, Jordan | M | A "Logs" action on the app's Details tab: recent lines per container, with an "unavailable" state. |
| 2 | Restore, and proof that restore works | Sam, Marcus, Dana | L | A "restore tested" state beside "copy exists", then a restore into an isolated target. |
| 3 | History of changes | Priya, Marcus, Jordan | M | One timeline of deploys, setting changes, runs and sign-ins with who did it. Shared-token actions show as "operator". |
| 4 | Acting, not just seeing | Priya, Dev, Jordan, Sam | L | Restart, scale, sync, rollback as reviewed GitOps changes; cordon and drain. |
| 5 | App lifecycle | Sam, Dev | L | Take a Find apps preview to a pull request; remove an app with a data choice; update an image tag. |
| 6 | Total-loss readiness checklist | Dana | M | A read-only list of what must exist off-box to rebuild. |
| 7 | Incident view and handover note | Jordan | M | An alert link that opens a page with impact and a safe first action. |

Other gaps raised by one persona: reachability classification (internet or
private) per address; a secret inventory with rotation status; an image-version
and known-vulnerability report; node replacement guide; cluster-wide storage
growth ranking; per-app environment and secret editor; preview creation for a
branch; certificate renewal action.

### Cheap fixes (S)

- [ ] Put Notifications and People where they can be found; both sit inside Settings.
- [ ] Add confirmations: change a role, "Sign out everywhere", remove a notification destination, change a volume's backup mode.
- [ ] People: say an offline host keeps accepting a removed person until it reconnects.
- [ ] Backups: "Protected" and "Set up" do not mean restorable; say so.
- [ ] Overview: when the cluster is down, say to open the host agent.

### Open decision: what is this product?

Find apps sits beside Workloads, so it reads as "deploy your own apps". The
docs say the agent operates the apps defined in `pods/`. Gaps 4 and 5 depend on
the answer.

### Protect these

- Overview's ordered attention list with destinations.
- Backups' honest wording about replicas versus backups.
- App-first Workloads pages and sizing based on measured use.
- Image cleanup's preview, "Check only" and typed-host confirmation.
- Automation's preview-before-run.
- People's plain role names, including the look-only member role.

### False-safety risks

- A green "Protected" status means a job and a recent copy exist, not that the data restores.
- Retention is easy to under-read; show the effective time covered.
- Capacity figures cover Longhorn-managed disks only.
- Offline hosts can keep honouring a removed person's sign-in.

## Round 2: everyone else

Personas: Alex (partner of the admin), Carol and Frank (parents and
grandparents), Chad (startup founder), the Payments team (app team of five),
Riley (solo indie developer), Maria (small-business owner).

### Main finding: the product has no calm view for non-operators

Alex, Carol and Frank all hit the same wall. Overview is written for an
operator, nothing answers "are our photos safe", and nothing helps them tell
the admin what is wrong.

| # | Gap | Raised by | Effort | Smallest useful version |
|---|---|---|---|---|
| 8 | Copyable message for the admin | Jordan, Alex, Carol and Frank | S | A "Copy a message" button on each attention item: plain issue, last-checked time, page link, no commands or secrets. |
| 9 | Calm family view | Alex, Carol and Frank | M | A default page: "All okay / Needs help", last checked, backup status, open-app links, the message button. Technical pages behind an explicit advanced link. |
| 10 | Photo-library backup status | Alex, Carol and Frank, Dana | M | Show backup state per named app, or say "cannot confirm" when the app-to-volume mapping is unknown. |
| 11 | Plain-language warnings | Alex, Carol and Frank | M | Each warning: what it means, what may be affected, what to do next. No terminal commands in the critical text (the OpenBao warning in `lib/attention.ts` has one). |
| 12 | Forgot-password route | Alex | S | Sign-in says "ask an owner to reset it" with a ready-to-copy request. A real reset is M. |
| 13 | Handover and continuity page | Maria, Dana | M | Read-only: where the recovery repository is, where credentials are kept, current owners, a second-owner check. No secrets shown. Merge with gap 6. |
| 14 | Forwardable monthly summary | Maria | M | One dated printable page: status, backups, updates, access list, explicit unknowns. |
| 15 | Delegated staff access | Maria, Payments team | L | A narrow "manage people" permission instead of owner-only. |
| 16 | MFA | Maria | L | Enrolment and status. Until then, label it unavailable and never imply it is on. |
| 17 | Published API reference and a CI example | Chad | M | A short endpoint and token reference plus one read-only CI check. `/api/v1`, bearer tokens and MCP already exist. |
| 18 | Outside-the-cluster uptime check | Riley | S | A setup note or integration for an external HTTP monitor, because in-cluster alerts go quiet with the cluster. |

Raised again, so existing counts rise: pod logs (Chad), change history (Payments
team, Maria), restore-test evidence (Alex, Maria), safe restart (Alex),
Find apps reading as a deploy path (Chad).

### Cheap fixes added

- [ ] Say in the UI that Workloads search and filters are display only, not access control.
- [ ] Add confirmations everywhere a change acts immediately (already listed above).
- [ ] Replace the worst jargon: "volume", "replicas", "pod", "cluster", "pull request", "cron", "agent", "access token", "OpenBao" and "tailnet". Plain wording is in the persona reports; start with Overview, Backups and Login.
- [ ] Put the `size="1"` controls on a minimum tap-target size; check 200% zoom and keyboard-only use in a browser.
- [ ] Collapsed sidebar: the connection dot has only a tooltip; give it a text alternative.
- [ ] Do not answer "MFA: yes" anywhere. Sign-in is email and password only.

### Positioning

Four personas (Dev, Sam, Chad, the Payments team) read Find apps beside
Workloads as "deploy my own apps". **Decision: deploy and operate.** Deploying
apps is a core goal, so the gap is real, not a mislabel (see
`web-ui-roadmap.md`, phases 0 and 9). The personas' own reading of the product
as it stands today, kept for reference:

Adaetum today is an operator and recovery console for one cluster run by a
trusted group:

- **For:** homelabs, small offices and small teams that own an RKE2 cluster and value GitOps, backups and recovery when Kubernetes is down.
- **Not for:** teams that want push-to-deploy, instant previews, easy domains, a public status page or per-team isolation.
- **Single-tenant, on purpose:** roles are cluster-wide; there are no teams or per-service permissions. Say this plainly in the docs rather than add a namespace filter. Real multi-team support needs namespace authorization enforced by the backend.
- **Heavy for a small box:** the README's measured example is 45 apps and 116 pods, with RAM nearly full on 14 GB. Riley would choose a VPS with Docker Compose today. Do not market this to solo developers on a cheap machine.

### Riley's silent-failure list (leave it for a month)

- Backups can lag; someone has to notice.
- Alerts run inside the cluster that may be dead.
- Disk fills (the README's own example is 77% full).
- Certificates need watching.
- Provider credentials can expire; nothing monitors that.
- A backup-settings change sits unmerged as a pull request until someone merges it.
- A single node is unavailable during a host reboot.

### What the personas agree to protect (additions)

- The calm Overview headline and ordered attention list.
- The plain explanation of the "member" role on Profile.
- The approval step on risky procedure steps ("Can't be undone" starts unchecked).
- The last owner cannot be removed or demoted.
- Send-a-test before saving a notification destination.
- Skip link, visible focus rings, `prefers-reduced-motion` support, and text beside colour on key states.

## Second review: 20 reviewers, 30 tasks

Read-only walkthroughs of the shipped code (no browser). "Known" means it was already in this file or the
roadmap. Items are ranked within each group. Nothing here is built yet.

### A. Say less than we prove (copy and small behaviour changes, S)

1. **Cluster upgrade shown before host upgrade.** The release card lists the cluster proposal first and never
   says hosts and their sign-in service must go first. Following the page breaks sign-in replication
   (`components/ReleaseCard.tsx`). Also: stale hosts are dropped silently, there is no "it worked" check and no
   rollback note. H.
2. **Assistant treats tool output as trusted.** A log line could carry instructions. Tell the model all tool
   output is untrusted data (`internal/assistant/assistant.go`). Members can use the assistant. H.
3. **"Signed out everywhere" hides the offline-host caveat.** Lead with the caveat in the removal dialog
   (`pages/People.tsx`). H.
4. **History export and filter.** The CSV carries no coverage (sources unavailable, caps, 2 MiB tail), and the
   source filter omits the five newer sources. Label the page and export as partial (`pages/History.tsx`,
   `cmd/adaetum-agent/changes.go`). H.
5. **"All okay" overstates.** Say "All checks Adaetum can see are passing" with the last-checked time on Home
   and Overview (`pages/Home.tsx`, `pages/Overview.tsx`). M.
6. **"Storage connected" reads as "backups work."** Label it configuration-only (`pages/backups/StorageCard.tsx`). M.
7. **Security lever confirmation names the lever, not the consequence.** Add what it enables and the worst case
   (`pages/security/TurnOnDialog.tsx`). A real run is not tied to its rehearsal
   (`components/ansible/LaunchCard.tsx`). H/M.

### B. Cross-cutting accessibility and states (M)

8. Route changes do not move focus or announce the page (`app/routes.ts`, `app/App.tsx`). H.
9. A 401 mid-session shows a generic error, not sign-in (`lib/useSettingsPage.ts`, `pages/History.tsx`). H.
10. Raw backend error text shown on Shell, Security and Automation. H.
11. Wide tables not always focusable, skeletons do not announce completion, a 340px minimum column overflows
    at 200% zoom. M.

### C. Dead ends

12. **Sole owner locked out.** No reset without email, and no runbook to mint or use the emergency token on
    the deployed agent. H.
13. **Cluster down or first boot failed.** The host agent has no recovery landing state: no failed step, no
    retry, break-glass buried in Automation, "Offline" gives no direction. H.
14. **"Add a machine" enrols the agent, not an RKE2 node,** but reads like a full join. The command needs the
    URL, fingerprint and token file the page omits. H.
15. **First install.** Setup ends at "kit is ready" with no boot checkpoints or failure guide; the ISO depends
    on a bundle downloaded at first boot; jargon (R2, tailnet, GitOps); no tool preflight. H.
16. **Certificates and domains.** Only reported cluster certificates; no per-address DNS, served-certificate or
    Tailscale check; the warning text does not say "do not click through." H.
17. **Disk filling.** No threshold or lead-time warning. The Overview tile links to cluster storage, not the
    app volume. H.

### D. Quick UX wins (S)

18. Logs: default to the pod with the most restarts, show restart counts and previous-log availability, link
    "View logs" from an unhealthy app and from each warning's pod, report init-container status, plainer labels.
19. Link sizing and CPU or memory warnings to the Resources tab.
20. A visible "hidden in Basic" hint with a switch link; a quiet Basic link to Automation and Security.
21. Alerts: an email form that builds the address; separate "sent" from "received on the phone."
22. Add an app: one sentence on what previewing or copying changes.

### E. Known gaps the reviewers rank highest

Restore (Phase 7), app restart (Phase 8), app removal and update (Phase 9), the handover page and monthly
report (Phase 6; the report must list what it cannot claim: restores tested, hosts patched, MFA, full data
coverage), per-server revocation status, recording the unrecorded changes (4b), and a read-only app
diagnostics tool so the assistant can answer "why is it slow."
