# Adaetum agent web UI design TODO

## Scope and intent

The UI source of truth is `adaetum/agent/web`. This checklist covers the React
frontend bundled and served by the Go agent; it does not cover the Go installer.

Help cluster operators understand current health and choose a safe next action.
The visual direction should feel like a calm, precise operations console: Apple-like
clarity and restraint, with forward-looking detail used only when it improves
wayfinding or feedback. Keep Radix Themes and its semantic tokens as the component
and color foundation; do not add a parallel design system or decorative sci-fi
layer.

## Audit notes

- There is no `.interface-design/system.md` yet.
- `app.css` and `assistant.css` use Radix semantic tokens for most color, spacing,
  and radius choices. The current foundation is consistent, but the Inter/indigo
  treatment and repeated card grids do not yet create a distinct Adaetum identity.
- The overview already gives health and attention priority and links problems to
  useful actions. That is a strong product-specific pattern to preserve and refine.
- Most controls use Radix primitives, native links/buttons, and explicit status
  semantics. A focused interaction/accessibility pass is still needed across
  routes and states.
- A source review, production build, and limited Vite browser review were
  performed. The browser had no Go agent backend, so the shell, route focus,
  skip link, and assistant error-overlay states were inspectable, but cluster
  data and backend-dependent page states were not.
- `npm run build` passes. Vite reports a 797 KB uncompressed main JS chunk
  (234 KB gzip) and a 558 KB uncompressed assistant chunk (166 KB gzip). The
  assistant is lazy-loaded already; route-level splitting should be justified by
  measured load performance rather than added just to silence the warning.

## To do

### P1 — Accessibility and interaction contracts

- [x] Give the collapsed-sidebar sign-out control a stable accessible name.
  `Shell.tsx` now names it “Sign out”, including when its visible label is hidden.
- [x] Disable the sidebar collapse/expand transition when reduced motion is
  requested. `app.css` now includes this in its reduced-motion rule.
- [x] Add a skip-to-main-content link and define focus behavior for hash-route
  changes. Keyboard users should be able to bypass the primary navigation and
  know when a new page has loaded without losing normal link behavior. The link
  focuses the main landmark without changing the app's route hash; route changes
  move focus to the same landmark.
- [x] Make the assistant overlay behave as a modal when it covers the page:
  expose dialog semantics, contain and restore focus, and keep background content
  out of the tab order while open. Keep the docked assistant non-modal. The
  overlay now uses Radix Dialog; the browser accessibility tree exposed it as a
  dialog, Escape closed it, and close restored focus to the assistant trigger.
  The docked layout still requires a live-backend browser check.
- [ ] Review every icon-only and collapsed control for a useful accessible name,
  visible focus, and a practical hit area. Target at least 40 CSS px where the
  layout permits; do not shrink labels or focus rings to gain visual density.
- [ ] Verify loading, save, warning, success, and error feedback with keyboard and
  screen-reader flows. Status must not rely on color alone, and important async
  changes must be announced without repeatedly interrupting the user.

### P2 — Product-specific visual hierarchy

- [ ] Refine the Overview around one clear focal sequence: current health and
  freshness, actionable attention, then supporting cluster/resource summaries.
  Preserve existing semantics and direct links; reduce the feeling of a uniform
  grid rather than replacing useful data with decoration.
- [ ] Establish a restrained Adaetum visual signature using operational concepts:
  server health, cluster fabric, deployment convergence, storage protection, and
  recovery. Use graphite/slate surfaces and reserve green, amber, and red for
  actual state; keep the accent for navigation and primary actions.
- [ ] Review type hierarchy and density across Overview, Workloads, Cluster,
  Automation, Backups, Settings, and the assistant. Prefer the platform/system
  font unless a custom face has a clear product reason. Avoid display type that
  competes with dense operational data.
- [ ] Align repeated page headers, section spacing, status badges, cards, and
  controls to existing Radix tokens. Extract a shared pattern only where the same
  pattern genuinely repeats; avoid a new abstraction for one-off layouts.
- [ ] Check light, dark, and system themes for contrast and status distinction.
  Add higher-contrast or reduced-transparency behavior only where a real
  readability issue is found.

### P2 — Responsive behavior and states

- [ ] Review representative pages at 320, 375, 768, 1024, 1280, and 1440 CSS px,
  plus 200% zoom. Check the mobile navigation, assistant overlay/docking, wide
  tables, long host/app names, and page actions for clipping or accidental
  horizontal scrolling.
- [ ] For each route, verify loading, empty, populated, stale/offline, and error
  states. Keep the next useful action visible and make the wording specific to
  the affected server, app, or setting.
- [ ] Review motion and feedback across the shell, assistant, dialogs, charts, and
  loading states. Honor reduced motion; keep feedback immediate and avoid
  animation that delays frequent operator actions.

### P3 — Measured startup performance

- [ ] Measure initial route load and navigation in the browser before changing
  bundling. If the main bundle is a meaningful delay, split rarely used routes
  while retaining loading and failure states. Recheck the assistant's lazy-load
  boundary and production chunk sizes after any change.

## Acceptance checklist

- [ ] Keyboard-only navigation reaches every action, shows focus, skips repeated
  navigation, and returns focus correctly after overlays close.
- [ ] Screen-reader names and status announcements are meaningful and not
  duplicated; state is never communicated by color alone.
- [ ] No clipping or unusable controls at the listed widths or 200% zoom.
- [ ] Light/dark/system appearances preserve contrast and operational status
  meaning.
- [ ] Reduced-motion preference removes nonessential movement without removing
  action feedback.
- [ ] `npm run build` and the relevant frontend checks pass.
- [ ] Review the UI in a live browser at desktop and mobile widths before
  accepting visual changes.
