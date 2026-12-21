# Agent web UI roadmap

The build order for the gaps in `persona-review.md`. Gap numbers (#1 to #18) refer
to the tables there; this file does not repeat the findings, only what to build,
in what order, and why.

The order follows three rules:

1. Words, safety and decisions before features. They are cheap and nothing depends on them.
2. A feature that needs a backend or security-boundary change comes after the ones that do not.
3. Anything that changes the cluster (restart, scale, restore) comes after the history that records it,
   because an action without a trail is what Priya and Marcus flagged as the worst risk.

Each phase ends when the checks below pass. The browser pass by a person is deferred: the owner will reconcile
when ready, so every phase ships "checked statically, not clicked". Keep the list of unclicked pages at the bottom
of this file up to date so nothing is forgotten.

## Working agreements

- **Both audiences from the start.** Phases 2 and 5 (non-operators) run in parallel with phases 3 and 4
  (operators), as two tracks with disjoint files. Phase 1 comes first for everyone.
- **Changes the agent makes to configuration are always a commit to the repository**, through the existing
  pull-request path in `internal/releases`, `internal/clustertools` and `internal/backups`. No direct edits.
- **Pure runtime actions apply directly:** restart, node cordon, uncordon, drain and certificate recheck have no
  Git form. They are for admins and owners only, show the exact target and effect, ask for confirmation, and are
  written to the history.
- **Members never see action buttons.** (Reading logs is not an action.)
- **Basic and Advanced view (replaces the "calm view" page idea).** A per-person switch, not a separate page.
  - **Basic** trims the sidebar to Home, Apps, Backups, Alerts and People and keeps Advanced sections tucked
    away. **Advanced** is the full menu with Advanced sections open. Every page stays reachable by link in either
    view; a deep link always wins over the view.
  - **Home** is the Basic landing page: "All okay / Needs help" with last checked, the problems list with
    Copy a message, a one-line backup summary (recent copies exist, restore untested), links to open each app,
    and a link to the full Overview. It uses only data that exists today.
  - **Default:** members start in Basic, admins and owners in Advanced; the choice is remembered.
  - **Saved on the person's account** so it follows them across devices, as a nullable `viewMode` field on the
    account row (so it replicates to host replicas with the account). Shared-token sessions have no account, so
    they keep the choice in the browser, and so does any server that cannot save it. A look-only member may change
    only their own choice, through one narrow route (`PUT /api/v1/me/preferences`); the member block elsewhere is
    unchanged. The account storage and the UI ship together.
  - **Upgrade order (the snapshot schema is bumped):** a new replica accepts an old primary's snapshot, but an old
    replica rejects a new one. Upgrade the host agents and their sign-in service first, then the cluster.
  - **Replaces the "Advanced user mode" toggle** in Settings. A saved "on" becomes Advanced; "off" gets the role
    default.
- **Copy a message** is generic ("Hi, something needs attention"), with no names and no new setting.
- **`task dev:push` is a developer test path**, not how the UI changes a cluster. It may be run against the
  throwaway dev VM when a backend change needs it, after saying so first and giving the Argo CD resume command.
  It must never be pointed at anything else.
- **Commits:** one per theme within a phase. Workers never commit; each theme is verified, then committed.
- **Workers:** `openai/gpt-6-luna#medium`, up to six at once, on disjoint files.

## Checks every phase must pass

- `cd adaetum/agent/web && npx tsc --noEmit && npm run build`
- `python3 -I .validator/validate-react-doctor.py` and `python3 -I .validator/validate-fallow.py` from the repo root
- Backend changes: `cd adaetum/agent && go test ./...`
- No frontend tests exist. Each phase lists what to click.

## What the code already gives us

Checked against the source, so the plan does not assume more than exists:

- **Audit records exist per feature**, written to `/var/log/adaetum/` (`ansible-runs.log`,
  `security-changes.log`, `image-cleanup.log`, `host-access.log`), and `internal/auditlog` exists.
  A unified history is a reader over these, not a new store. Confirm the shared record format first.
- **A change-by-pull-request path exists** (`internal/releases/gitops.go`, `internal/clustertools`,
  `internal/backups/storage_remove.go`, `internal/previews`). Acting from the UI (#4) should reuse it.
- **The agent cannot read pod logs.** Its service account lists pods, events, services and volumes only
  (`pods/adaetum/agent/serviceaccount.yaml`). `get pods/log` exists only on the Ansible job role.
  Logs (#1) therefore need an RBAC change, which is a security-boundary decision, not just a page.

## Phase 0: decisions (no code)

Decided:

- **Positioning: deploy and operate.** Deploying your own apps is a core goal, not a stretch. Phase 9 is
  therefore in scope and moves up: start it once phase 4 (history) is done, and run it alongside phases 7 and 8.
  Its first slice, taking a Find apps preview to a reviewed pull request, builds on what already exists.
- **Find apps is renamed "Add an app".** The page keeps its nothing-is-installed note at the top until the
  install path exists, so the shorter name does not promise more than the page does.
- **Logs: yes, all namespaces, for everyone signed in, members included.** The agent is meant to operate with
  full authority over the cluster. Logs can contain secrets and personal data, so a look-only member can now read
  more than status. This was chosen knowingly. Design defaults kept anyway: recent lines only, a size cap, every
  read recorded with who read it, and a best-effort secret redaction that the UI says is best effort. Revisit the
  member decision if redaction proves weak.

To do:

- [x] Write the positioning into the README, and rename Find apps to "Add an app" (the note stays at the top).
- [x] **Single-tenant statement.** One sentence in `docs/auth.md`: roles are cluster-wide, and the UI is not a
      team isolation boundary. Add the same note beside the Workloads filters. This still holds with
      "deploy and operate": the product serves one trusted group per cluster.
- [x] **Logs and the boundary.** Record in `docs/security-boundary.md` that the agent holds `get pods/log`
      cluster-wide, why, and the defaults above. Phase 3 can start after this.

## Phase 1: words and safety (frontend only, low risk)

Done when a non-technical reader can get through Overview, Backups and Sign in without stopping on a word.

- [x] Replace jargon on Overview, Backups, Login and Notifications: volume, replicas, pod, cluster, pull request,
      cron, agent, access token, OpenBao, tailnet. Keep the technical term in a hover or an Advanced section.
- [x] Confirmations on every immediate action: change a role, "Sign out everywhere", remove a notification
      destination, change a volume's backup mode. Say what changes and who is affected.
- [x] Backups: "Protected" and "Set up" say what they do and do not prove ("a recent copy exists; restoring has not been tested").
- [x] Overview: no terminal commands in critical text (OpenBao warning in `lib/attention.ts`); say who to ask instead.
- [x] Overview: when the cluster is unreachable, say to open the host agent.
- [x] Put Notifications and People where they can be found from the sidebar.
- [x] People: note that an offline host keeps accepting a removed person until it reconnects.
- [x] Never show MFA as available. Nothing in the UI mentions it, so no change was needed.
- [x] Accessibility: minimum tap target on `size="1"` controls, text beside the collapsed-sidebar connection dot.

Click: every page at 200% zoom, keyboard only, and on a phone width.

## Phase 2: say it to someone else (S, frontend)

- [x] **#8 Copy a message for the admin.** One button per attention item: plain issue, last-checked time, page
      link. No commands, no secrets, no raw backend error text.
- [x] **#11 Plain-language warnings.** Each attention item gets "what it means", "what may be affected",
      "what to do next". Extend `lib/attention.ts`, which already owns the ordering.
- [x] **#12 Forgot password.** Sign-in says "ask an owner to reset it" with a ready-to-copy request. A real reset is later.

## Phase 3: pod logs (#1, M)

Design settled from the research and the owner's answers:

- **Read path:** a new `GET /api/v1/pod-logs` on the cluster agent, reading `pods/log` through the existing
  `internal/cluster.KubeReader` (direct Kubernetes API, no `kubectl`, no new dependency; passes
  `.validator/validate-agent-boundary.py`). Everyone signed in may call it, members included.
- **RBAC:** one rule added to `adaetum-cluster-agent-report` in `pods/adaetum/agent/serviceaccount.yaml`:
  `apiGroups [""]`, `resources ["pods/log"]`, `verbs ["get"]`.
- **Exclusions:** the secret store's pods cannot be read; the endpoint refuses them with a plain reason. The
  agent's own pod is readable.
- **Limits:** 200 lines by default, up to 1000 per request, a 256 KiB response cap, snapshot only (no live
  follow). To reach more than one request returns, the UI offers a time window and a text search so a person can
  narrow into older output piece by piece. Each response says what window it covers. A text search scans at most
  5 MiB of log, returns up to 1000 matching lines within the 256 KiB cap, and says when the scan stopped early.
- **Too large:** cut at the cap, keep the most recent lines, set `truncated` and show it.
- **Audit:** every read is recorded (`pod-logs-read`: time, who or "operator", namespace, pod, container,
  previous, limits, result, byte and line counts; never the contents). If the record cannot be written, the
  endpoint refuses and returns 503 rather than serving an unrecorded read.
- **Redaction:** best-effort patterns (credential-looking `key=value` and `key: value`, bearer tokens, URL
  userinfo and query credentials), tested for both hits and false positives. The UI says plainly that logs can
  still contain secrets and personal data.
- **Errors:** 400 bad query, 403 and 404 mapped from Kubernetes, 503 when Kubernetes or the audit record is
  unavailable.

To do:

- [x] Add `container` names (regular and init) to the pod report in the Go inspector and the `Pod` type in
      `web/src/api.ts`, so the UI can offer a container choice and "previous instance".
- [x] The RBAC rule and the `docs/security-boundary.md` paragraph (research drafted it: read-only API request,
      not host access; open to everyone signed in; every read recorded; best-effort redaction).
- [x] The endpoint, redaction, audit and Go tests (limits, exclusion, audit failure, truncation).
- [x] The assistant tool in `internal/clustertools`, calling the same endpoint.
- [x] UI: a "Logs" action on the app's Details tab: container choice, previous instance, time window, text search,
      truncated and redaction notices, and unavailable, empty and refused states.
- [ ] Try it on the dev VM with `task dev:push`, once it is up.

## Phase 4: one history of changes (#3, #7 in part)

The research showed this is larger than "read the existing audit logs". What it found:

- There is **no common record format**. The audit writer takes arbitrary entries, and "who" is a person,
  "operator" or free text depending on the feature.
- The cluster agent's pod has **no host mount** and writes its own `/data/security.log` and `/data/ansible.log`,
  so it cannot read the host's `/var/log/adaetum/*`. A timeline served from the cluster agent needs a host-agent
  read API; do not add a `hostPath`.
- **No rotation or retention** exists on any audit file.
- **No durable record at all** for role changes, removals and sign-ins, nor for Argo CD sync and rollouts. The
  notification, backup, release and preview audit callbacks fire, but where they persist is unconfirmed.
- No change-history endpoint exists; `historyApi.ts` is usage history (CPU and disk samples).
- The run journal already replicates host events to the cluster agent and is the best-shaped source.

Access and placement: admins and owners only (the page shows who did what, with email addresses; members stay
out). It sits in the sidebar next to People and Alerts, shown only to those roles, with a CSV export.

Display record: `{time, who, action, target, result, source}` in ISO-8601 UTC, with the original payload kept for
details. Shared-token actions show as "operator". The reader lives in a small extension of `internal/auditlog`.

Build in three steps:

- [x] **4a, timeline from sources that already work:** security changes, Ansible runs and the run journal. A
      cluster-agent endpoint and a "What changed" page with time and app filters and CSV export. Each attention
      item links to "what changed in the last hour".
      Shipped with releases, backup volumes, notifications, backups and previews read from their existing
      audit files. Not yet: the "last hour" link from each attention item, and a per-app filter.
- [ ] **4b, make the missing changes recorded:** account role changes, removals and sign-ins; notification,
      backup, release and preview changes; all to one known, persistent, readable destination with a retention
      rule. Then add them to the timeline. This is the part that answers an auditor.
- [ ] **4c, the rest:** a bounded host-agent read API for host-side files (image cleanup, host access), and
      Argo CD revision and sync events once their source is confirmed.

Verify: Go tests over sample records from each source; click with each source present and absent.

## Phase 5: Basic and Advanced view, calm Home (#9, #10, M)

Decided design is under "Working agreements" above. The thin Home page and the view switch are built early,
from data that exists today; the per-app backup status below follows once the mapping exists.

- [ ] **App-to-volume mapping** in the backup data, so backup status can be shown per app. Where the mapping is
      unknown, say "cannot confirm". Do this before the page that depends on it.
- [x] (Home shipped without per-app backup status, which waits on the mapping above) A family view as a default page: "All okay / Needs help", last checked, backup status per named app,
      open-app links, the message button from phase 2. Advanced pages stay one click away.
- [x] Sidebar wording: "Workloads" becomes a plain name for apps.

Click: as a look-only member on a phone.

## Phase 6: continuity and proof for the owner (#6, #13, #14, #17, #18)

- [ ] **Handover page (#13, #6):** where the recovery repository is, where credentials are kept, current
      owners, and a second-owner check. Read-only, no secrets.
- [ ] **Monthly summary (#14):** one dated printable page with status, backups, updates, access and explicit unknowns.
- [ ] **API reference and a CI example (#17):** document `/api/v1`, bearer tokens and the one supported
      read-only check. Docs only; no new endpoints.
- [ ] **External uptime check (#18):** a setup note, then optionally an integration.

## Phase 7: restore, then proof (#2, L)

- [ ] First, a short investigation: what restore tooling exists in the cluster (Longhorn, VolSync) and what
      the agent could drive safely. Write the finding down; it decides the design.
- [ ] Record a "restore tested" result per volume (date, result, scope). Show "not tested" otherwise.
- [ ] Restore into an isolated, clearly named target; never over production by default.
- [ ] Only then a production handoff, with its own confirmation.

Depends on phase 4 so restores are recorded.

## Phase 8: act from the UI (#4, L; each item is its own change)

Two kinds, per the working agreements. Both show the exact target and impact first, need an admin or owner,
ask for confirmation, and write to the history from phase 4.

Commits (configuration; through the existing pull-request path):

- [ ] Scale and change requests and limits from the Resources tab (Priya, Dev).
- [ ] Roll back an app to a previous revision.

Direct (runtime only; no Git form):

- [ ] Restart an app (Jordan, Alex). Smallest and most asked-for; build it first.
- [ ] Node cordon, uncordon and drain, with an impact preview.
- [ ] Certificate recheck.
- [ ] Argo CD sync.

## Phase 9: app lifecycle (#5, in scope; start after phase 4)

- [ ] Take a Find apps preview through to a reviewed pull request in the `pods/` layout.
- [ ] Remove an app with an explicit choice about its data.
- [ ] Update an image tag.
- [ ] A per-app settings and secret flow.

Every step goes through the pull-request path and writes to the history, like phase 8. Deploying code from a
git push (Chad's expectation) is a separate, later decision; this phase is "get an app into `pods/` safely".

## Later, each needs its own design

- [ ] **MFA (#16, L).** The sign-in service has none and passkeys are listed as not done.
- [ ] **Delegated "manage people" permission (#15, L).** Needed by Maria and the Payments team.
- [ ] **Team and namespace scoping.** Not planned. Needs backend-enforced namespace authorization first.
- [ ] **Host screen, KVM-style (post-v1).** Each host shows its screen in the web, like a remote desktop or
      KVM. Needs its own design first: how the screen is captured and carried (and over what), who may watch
      or control (admin or owner, named confirmation, history record, a visible "someone is watching" cue),
      and how it differs from the browser shell we do not build. Control, not just viewing, is the risky half.
- [ ] **Interactive widget displays (post-v1).** Let a host screen, or a tile, be shown as an interactive
      widget on the person's dashboard instead of a fixed card. Builds on the pinned Home dashboard
      (`pinnedTiles`), so keep tile ids and options open-ended enough to carry a widget kind later.
- [ ] Reachability labels per address, a secret inventory, an image vulnerability report, a total-loss
      readiness checklist, storage growth ranking, a handover note for incidents.

## Not clicked yet (browser pass deferred)

Add each page or flow here as it ships. Clear a line only after a person has used it in a browser.

- Everything shipped in the React cleanup commits (`323aa40`, `e95f503`, `fe5356c`, `cb9e430`): sidebar with the
  docked assistant, cleanup dialogs, Login modes, Security levers, run detail approvals, Backups storage forms,
  Notifications, People, app detail and sizing tables.

- Phase 1 (`c54f8d6`, `0c1703a`, `7b1e8cc`, `ae00565`): plain wording on Overview, Backups, Login, Profile and
  Notifications; the "Copy a request" forgot-password button; the four new confirmations and the offline-host
  note; People and Alerts in the sidebar; the Workloads "display only" line; touch tap targets at 44px; the
  collapsed connection dot's text alternative. Also check the page at 360px width and 200% zoom.

- Phase 2 (`e088e42`): the "Copy a message" button on Overview warnings, and the what, who and next lines.
- Phase 3 Logs (`f244745`): pod and container choice, previous instance, time window, search, copy and
  download, and the empty, truncated, refused, gone and unavailable messages. Check a member can read them.
  Check the secret store's pods are refused on a live cluster (pod name prefix `openbao-csi-provider`).
- Phase 4 What changed (`9ba895b`): admins and owners see it and members do not; filters; CSV export; the
  sources shown as unavailable when a file is missing.
- Phase 5 Basic and Advanced (`5c333e8`): the switch in the sidebar footer and Settings; Home; the choice
  following the person across two devices; shared-token sign-in; a failed save note; the bare address landing
  on Home in Basic and Overview in Advanced. Upgrade order matters: hosts and their sign-in service first.
- The "Add an app" rename: sidebar label, page title and note.

## Not planned

- A plugin or module framework.
- Cosmetic filters that look like access control.
- Gating CI on React warnings.
