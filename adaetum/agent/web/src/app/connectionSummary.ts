import { formatDuration } from "../lib/format";

export interface ConnectionSummary {
  color: "red" | "amber" | "green";
  label: string;
  detail: string;
}

interface SummaryInput {
  offline: boolean;
  hostOnly: boolean;
  stale: boolean;
  ageSeconds: number | null;
  role: string | undefined;
}

// Which kind of agent this page is talking to, so "Live" says what is live.
function whereLabel(role: string | undefined): string | null {
  if (role === "cluster") return "Cluster";
  if (role === "host") return "Host";
  return null;
}

// The one status line in the sidebar. Offline outranks host-only, which outranks stale.
export function summarizeConnection({ offline, hostOnly, stale, ageSeconds, role }: SummaryInput): ConnectionSummary {
  const updatedText = ageSeconds === null ? "Not updated yet" : `Updated ${formatDuration(ageSeconds)} ago`;
  const where = whereLabel(role);
  const withWhere = (text: string) => (where ? `${where} · ${text.toLowerCase()}` : text);
  if (offline) return { color: "red", label: "Offline", detail: "Can't reach the agent" };
  // Reached a host, but the host cannot reach the pod: everything shown is this one
  // server. Amber, because it works but is not the whole picture.
  if (hostOnly) return { color: "amber", label: "Cluster unreachable", detail: `Host only · ${updatedText.toLowerCase()}` };
  // Stale means two missed refreshes; an error is a failed one.
  if (stale) return { color: "amber", label: "Data is stale", detail: withWhere(updatedText) };
  return { color: "green", label: "Live", detail: withWhere(updatedText) };
}
