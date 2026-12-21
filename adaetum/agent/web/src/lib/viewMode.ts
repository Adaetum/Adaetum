export type ViewMode = "basic" | "advanced";
export type ViewModeSession = { viaToken?: boolean; viewMode?: ViewMode | null } | null;

export function defaultViewMode(role?: string | null, viaToken = false): ViewMode {
  if (viaToken || !role || role === "admin" || role === "owner") return "advanced";
  return "basic";
}

export function migrateViewMode(saved: string | null, legacy: string | null, role?: string | null, viaToken = false): ViewMode {
  if (saved === "basic" || saved === "advanced") return saved;
  if (legacy === "1") return "advanced";
  return defaultViewMode(role, viaToken);
}

export function landingRoute(hasExplicitHash: boolean, mode: ViewMode): "home" | "overview" | null {
  if (hasExplicitHash) return null;
  return mode === "basic" ? "home" : "overview";
}

export function resolveViewMode(account: ViewModeSession, browser: ViewMode | null, role?: string | null): ViewMode {
  if (account && !account.viaToken && account.viewMode) return account.viewMode;
  return browser ?? defaultViewMode(role, account?.viaToken ?? false);
}

export function shouldMigrateViewMode(account: ViewModeSession, browser: ViewMode | null): boolean {
  return Boolean(account && !account.viaToken && account.viewMode === null && browser);
}
