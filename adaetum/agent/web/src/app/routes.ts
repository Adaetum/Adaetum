import { useMemo, useSyncExternalStore } from "react";
import { landingRoute } from "../lib/viewMode";

export const ROUTES = [
  { id: "home", label: "Home" },
  { id: "overview", label: "Overview" },
  { id: "workloads", label: "Workloads" },
  { id: "explore", label: "Add an app" },
  { id: "automation", label: "Automation" },
  { id: "cluster", label: "Cluster" },
  { id: "backups", label: "Backups" },
  { id: "people", label: "People" },
  { id: "history", label: "What changed" },
  { id: "notifications", label: "Alerts" },
  { id: "settings", label: "Settings" },
] as const;

export type RouteId = (typeof ROUTES)[number]["id"];

export interface Destination {
  path: RouteId;
  params?: Record<string, string>;
}

export interface AppLocation {
  path: RouteId;
  params: URLSearchParams;
  hasExplicitHash: boolean;
}

// Hash routing keeps the UI deployable as plain static files served by the
// agent, with no server-side route handling, and makes every view linkable.
export function hrefFor({ path, params }: Destination): string {
  const query = params ? `?${new URLSearchParams(params)}` : "";
  return `#/${path}${query}`;
}

function parse(hash: string): AppLocation {
  const [rawPath, query = ""] = hash.replace(/^#\/?/, "").split("?");
  // "fleet" was the Cluster page's old name, and the assistant used to be a page: keep
  // old links and bookmarks landing somewhere sensible.
  // "runs" was its own page; it now lives inside Automation, so old links land there.
  const wanted = rawPath === "fleet" ? "cluster" : rawPath === "assistant" ? "overview" : rawPath === "runs" ? "automation" : rawPath;
  const path = ROUTES.find((route) => route.id === wanted)?.id ?? "overview";
  return { path, params: new URLSearchParams(query), hasExplicitHash: Boolean(hash) };
}

export function landingPath(hasExplicitHash: boolean, mode: "basic" | "advanced"): RouteId | null {
  return landingRoute(hasExplicitHash, mode);
}

function subscribeToHash(onChange: () => void): () => void {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}

function readHash(): string {
  return window.location.hash;
}

export function useLocation(): AppLocation {
  const hash = useSyncExternalStore(subscribeToHash, readHash);
  return useMemo(() => parse(hash), [hash]);
}
