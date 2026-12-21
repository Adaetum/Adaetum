import { useState } from "react";

const SIDEBAR_KEY = "adaetum.sidebarCollapsed";

// Kept in this browser only, like the theme; storage can be blocked, so it is guarded.
function readCollapsed(): boolean {
  try {
    return window.localStorage.getItem(SIDEBAR_KEY) === "1";
  } catch {
    return false;
  }
}
function writeCollapsed(collapsed: boolean) {
  try {
    window.localStorage.setItem(SIDEBAR_KEY, collapsed ? "1" : "0");
  } catch {
    /* applies for this session only */
  }
}

// The sidebar shrinks to icons. It does so by itself while the assistant is docked beside
// the page, to leave the page room, and goes back to the person's own choice when it closes. Pressing
// the toggle while it is docked overrides that until it next docks or undocks.
export function useSidebarCollapsed(docked: boolean) {
  const [pinned, setPinned] = useState(readCollapsed);
  // The override remembers which docked state it was made in, so it lapses by itself when that changes.
  const [manual, setManual] = useState<{ docked: boolean; collapsed: boolean } | null>(null);
  const override = manual && manual.docked === docked ? manual.collapsed : null;
  const collapsed = override ?? (docked || pinned);
  const toggle = () => {
    const next = !collapsed;
    setManual({ docked, collapsed: next });
    if (!docked) {
      setPinned(next);
      writeCollapsed(next);
    }
  };
  return { collapsed, toggle };
}
