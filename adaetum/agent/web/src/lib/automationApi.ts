import { describeFailure, fetchView, usePolledView } from "./polledView";

// These types mirror internal/automation (Overview and the types it contains).

export type AutomationRunStatus = "success" | "failed" | "unreachable" | "incomplete";

interface HostResult {
  host: string;
  ok: number;
  changed: number;
  unreachable: number;
  failed: number;
  skipped: number;
}

export interface AutomationRun {
  startedAt: string;
  playbook: string;
  status: AutomationRunStatus;
  hosts: HostResult[];
  changed: number;
  error?: string;
}

interface Health {
  total: number;
  succeeded: number;
  failed: number;
  consecutiveFailures: number;
  failingSince?: string;
  lastSuccess?: string;
  lastError?: string;
}

interface RunnerPod {
  name: string;
  phase: string;
  node: string;
  startedAt?: string;
  restarts: number;
}

export interface Runner {
  found: boolean;
  image?: string;
  pullPolicy?: string;
  schedule?: string;
  playbook?: string;
  inventory?: string;
  replicas: number;
  ready: number;
  pod?: RunnerPod;
}

export interface Playbook {
  file: string;
  description?: string;
  plays?: string[];
}

export interface Declared {
  hostMaintenance?: { enabled: boolean; updatePolicy: string; rebootWindow: string };
  imageCleanup?: {
    enabled: boolean;
    level: string;
    time: string;
    maxImagesPerRun: number;
    onlyIfDiskOverPercent: number;
    checkOnly: boolean;
  };
  imageSharing?: { enabled: boolean; registries: string[] };
}

export interface AutomationOverview {
  collectedAt: string;
  runner: Runner;
  health: Health;
  runs: AutomationRun[];
  playbooks: Playbook[];
  declared?: Declared;
  errors?: string[];
}

interface AutomationState {
  data: AutomationOverview | null;
  error: string | null;
  loading: boolean;
  refresh: () => void;
}

const fetchAutomation = (signal: AbortSignal) =>
  fetchView<AutomationOverview>("/api/v1/automation", { signal, quiet: true });

// useAutomation loads on mount and refreshes on a slow interval. Reading the
// runner means running commands inside its pod, so it is polled far less often
// than the main report, and only while the Automation page is open.
export function useAutomation(intervalMs = 60_000): AutomationState {
  const { data, failure, loading, refresh } = usePolledView(fetchAutomation, intervalMs);
  return { data, error: failure ? describeFailure(failure) : null, loading, refresh };
}
