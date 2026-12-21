import { AuthRequiredError, authedFetch } from "./auth";

export interface ChangeItem {
  time: string;
  who: string;
  action: string;
  target: string;
  result: string;
  source: string;
}

export interface ChangeSource {
  source: string;
  available: boolean;
  capped: boolean;
  skipped: number;
}

export interface ChangesResult {
  items: ChangeItem[];
  sources: ChangeSource[];
  from: string;
  to: string;
  truncated: boolean;
}

export interface ChangesFilters {
  since: string;
  until: string;
  source?: string;
  who?: string;
  target?: string;
}

function queryFor(filters: ChangesFilters, format?: "csv"): string {
  const query = new URLSearchParams({ since: filters.since, until: filters.until });
  if (filters.source) query.set("source", filters.source);
  if (filters.who?.trim()) query.set("who", filters.who.trim());
  if (filters.target?.trim()) query.set("target", filters.target.trim());
  if (format) query.set("format", format);
  return query.toString();
}

export async function fetchChanges(filters: ChangesFilters, signal?: AbortSignal): Promise<ChangesResult> {
  const response = await authedFetch(`/api/v1/changes?${queryFor(filters)}`, { signal });
  if (response.status === 401) throw new AuthRequiredError();
  if (!response.ok) throw new ChangesApiError(response.status);
  return response.json() as Promise<ChangesResult>;
}

export async function downloadChanges(filters: ChangesFilters): Promise<void> {
  const response = await authedFetch(`/api/v1/changes?${queryFor(filters, "csv")}`);
  if (response.status === 401) throw new AuthRequiredError();
  if (!response.ok) throw new ChangesApiError(response.status);
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "changes.csv";
  link.click();
  URL.revokeObjectURL(url);
}

export class ChangesApiError extends Error {
  constructor(readonly status: number) {
    super(`Could not read change history (${status})`);
  }
}
