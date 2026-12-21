import { useSyncExternalStore } from "react";
import { ViewMode, defaultViewMode, resolveViewMode, shouldMigrateViewMode } from "./viewMode";
import { saveViewMode } from "./viewModeApi";
import { PinnedTile, DEFAULT_PINNED_TILES, mergePinnedTiles } from "./pinnedTiles";
import { savePinnedTiles } from "./pinnedTilesApi";

// Interface preferences kept in this browser, like the colour theme. They shape how the
// dashboard looks and never change what the agent does, so they need no sign-in and no
// server copy. Storage can throw (private windows, blocked site data), so every access is
// guarded and the choice still holds for the session.

function preference<T extends string>(key: string, fallback: T, allowed: readonly T[]) {
  const read = (): T => {
    try {
      const saved = window.localStorage.getItem(key) as T | null;
      return saved !== null && allowed.includes(saved) ? saved : fallback;
    } catch {
      return fallback;
    }
  };
  let value = read();
  const listeners = new Set<() => void>();
  const subscribe = (listener: () => void) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  };
  return {
    use: () => useSyncExternalStore(subscribe, () => value),
    get: () => value,
    set: (next: T) => {
      value = next;
      try {
        window.localStorage.setItem(key, next);
      } catch {
        /* applies for this session only */
      }
      listeners.forEach((listener) => listener());
    },
  };
}

const viewListeners = new Set<() => void>();
let viewMode: ViewMode | null = null;
let viewRole: string | null = null;
let viewViaToken = false;
let viewHasChoice = false;
let accountViewMode: ViewMode | null | undefined;
let saveFailedAt: "sidebar" | "settings" | null = null;
let migrationAttempted = false;
let pinned: PinnedTile[] = readPinned();
let pinnedIdentity: string | null = null;
let pinnedAccount: PinnedTile[] | null | undefined;
function readPinned(): PinnedTile[] {
  try { const saved = window.localStorage.getItem("adaetum.pinnedTiles"); return saved ? mergePinnedTiles(JSON.parse(saved)) : DEFAULT_PINNED_TILES; }
  catch { return DEFAULT_PINNED_TILES; }
}
export function setPinnedIdentity(id: string | null, viaToken: boolean, accountTiles?: PinnedTile[] | null): void {
  pinnedIdentity = !viaToken ? id : null;
  pinnedAccount = accountTiles;
  let browserFallback = false;
  if (!viaToken && id && !accountTiles) {
    try { browserFallback = window.localStorage.getItem(`adaetum.pinnedTiles.failed.${id}`) === "1"; } catch { /* account default */ }
  }
  pinned = !viaToken && id && !browserFallback ? (accountTiles ? mergePinnedTiles(accountTiles) : DEFAULT_PINNED_TILES) : readPinned();
  viewListeners.forEach((listener) => listener());
}
export function usePinnedTiles(): PinnedTile[] {
  return useSyncExternalStore((listener) => { viewListeners.add(listener); return () => viewListeners.delete(listener); }, () => pinned, () => DEFAULT_PINNED_TILES);
}
export async function choosePinnedTiles(next: PinnedTile[]): Promise<void> {
  pinned = mergePinnedTiles(next);
  try { window.localStorage.setItem("adaetum.pinnedTiles", JSON.stringify(pinned)); } catch { /* session-only */ }
  viewListeners.forEach((listener) => listener());
  if (!pinnedIdentity || pinnedAccount === undefined) return;
  const result = await savePinnedTiles(pinned);
  if (result === "saved") {
    pinnedAccount = pinned;
    try { window.localStorage.removeItem(`adaetum.pinnedTiles.failed.${pinnedIdentity}`); } catch { /* server is still authoritative */ }
  } else {
    try { window.localStorage.setItem(`adaetum.pinnedTiles.failed.${pinnedIdentity}`, "1"); } catch { /* session-only */ }
  }
}

function readViewMode(): ViewMode | null {
  try {
    const saved = window.localStorage.getItem("adaetum.viewMode");
    const legacy = window.localStorage.getItem("adaetum.advancedUser");
    viewHasChoice = saved === "basic" || saved === "advanced" || legacy === "1";
    const mode = saved === "basic" || saved === "advanced" ? saved : legacy === "1" ? "advanced" : null;
    if (saved === null && legacy === "1") {
      window.localStorage.setItem("adaetum.viewMode", "advanced");
    }
    return mode;
  } catch {
    return null;
  }
}

function writeBrowserMode(mode: ViewMode): void {
  viewMode = mode;
  viewHasChoice = true;
  try { window.localStorage.setItem("adaetum.viewMode", mode); } catch { /* session-only */ }
  viewListeners.forEach((listener) => listener());
}

export function setViewIdentity(role?: string | null, viaToken = false, accountMode?: ViewMode | null): void {
  const changed = viewRole !== (role ?? null) || viewViaToken !== viaToken || accountViewMode !== accountMode;
  if (!changed) return;
  viewRole = role ?? null;
  viewViaToken = viaToken;
  accountViewMode = accountMode;
  if (accountMode === undefined || viaToken) migrationAttempted = false;
  if (accountMode !== undefined && accountMode !== null && !viaToken) {
    if (viewMode !== accountMode || readViewMode() !== accountMode) writeBrowserMode(accountMode);
  } else {
    const browser = readViewMode();
    viewHasChoice = browser !== null;
    viewMode = resolveViewMode(accountMode === null && !viaToken ? { viewMode: null } : viaToken ? { viaToken: true } : null, browser, viewRole);
    if (accountMode === null && !viaToken && !migrationAttempted && shouldMigrateViewMode({ viewMode: null }, browser) && browser) {
      migrationAttempted = true;
      void saveViewMode(browser).then((result) => {
        if (result === "saved") accountViewMode = browser;
        saveFailedAt = result === "failed" ? "sidebar" : null;
        viewListeners.forEach((listener) => listener());
      });
    }
    viewListeners.forEach((listener) => listener());
  }
}

export async function chooseViewMode(next: ViewMode, source: "sidebar" | "settings" = "sidebar"): Promise<void> {
  writeBrowserMode(next);
  if (accountViewMode === undefined || viewViaToken) return;
  const result = await saveViewMode(next);
  saveFailedAt = result === "failed" ? source : null;
  viewListeners.forEach((listener) => listener());
}

export function setViewMode(next: ViewMode, source: "sidebar" | "settings" = "sidebar"): void {
  void chooseViewMode(next, source);
}

export function useViewMode(): ViewMode {
  return useSyncExternalStore(
    (listener) => { viewListeners.add(listener); return () => viewListeners.delete(listener); },
    () => viewMode ?? (viewMode = readViewMode() ?? defaultViewMode(viewRole, viewViaToken)),
    () => "advanced",
  );
}

export function useViewModeSaveFailed(source: "sidebar" | "settings"): boolean {
  return useSyncExternalStore(
    (listener) => { viewListeners.add(listener); return () => viewListeners.delete(listener); },
    () => saveFailedAt === source,
    () => false,
  );
}
export function clearViewModeSaveFailed(): void {
  saveFailedAt = null;
  viewListeners.forEach((listener) => listener());
}

// Advanced user mode: the "Advanced" sections stay open instead of tucked away. Other
// things meant only for people who want every detail can key off the same switch.
export function useAdvancedUser(): boolean {
  return useViewMode() === "advanced";
}

// Whether an app's page shows its "About this app" card (text from the cluster repository).
// On by default: it is reviewed text, and the card only asks the agent to read it.
const showAbout = preference("adaetum.showAppAbout", "1", ["0", "1"] as const);
export const useShowAbout = () => showAbout.use() === "1";
export const setShowAbout = (show: boolean) => showAbout.set(show ? "1" : "0");

// How the assistant panel sits with the page. "split" makes room beside it, so the page
// stays usable while the assistant works; "over" lays it on top of the page.
export type AssistantMode = "split" | "over";
const assistantMode = preference<AssistantMode>("adaetum.assistantMode", "split", ["split", "over"] as const);
export const useAssistantMode = assistantMode.use;
export const setAssistantMode = assistantMode.set;

// Whether the assistant panel was open when the page was last used, so it is still there
// after a reload.
const assistantOpen = preference("adaetum.assistantOpen", "0", ["0", "1"] as const);
export const wasAssistantOpen = () => assistantOpen.get() === "1";
export const rememberAssistantOpen = (open: boolean) => assistantOpen.set(open ? "1" : "0");

// Whether what is on screen is sent along with each message to the assistant.
const sharePage = preference("adaetum.assistantSharesPage", "1", ["0", "1"] as const);
export const useSharePage = () => sharePage.use() === "1";
export const getSharePage = () => sharePage.get() === "1";
export const setSharePage = (share: boolean) => sharePage.set(share ? "1" : "0");
