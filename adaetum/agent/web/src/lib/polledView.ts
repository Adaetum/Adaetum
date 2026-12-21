import { useCallback, useEffect, useRef, useState } from "react";
import { authedFetch } from "./auth";

// Shared by the read-only views the agent serves (automation, cluster): one GET that
// turns a failed answer into an error, and one hook that polls it.

// fetchView reads a JSON view from the agent. `quiet` keeps background polling out of
// the global throbber. `onNotFound` lets a caller turn a 404 into its own error.
export async function fetchView<T>(
  path: string,
  { signal, quiet, onNotFound }: { signal?: AbortSignal; quiet?: boolean; onNotFound?: () => Error },
): Promise<T> {
  const response = await authedFetch(path, { signal, quiet });
  if (response.status === 404 && onNotFound) throw onNotFound();
  if (!response.ok) throw new Error(`The agent answered ${response.status}`);
  return response.json();
}

interface PolledView<T> {
  data: T | null;
  // The error from the latest failed load, cleared by the next success. A load that
  // was superseded (aborted) is not a failure and leaves this alone.
  failure: unknown;
  loading: boolean;
  refresh: () => void;
}

// usePolledView loads on mount and again every `intervalMs`, only while the page that
// calls it is open. `load` must be a stable function (declared at module level).
export function usePolledView<T>(load: (signal: AbortSignal) => Promise<T>, intervalMs: number): PolledView<T> {
  const [data, setData] = useState<T | null>(null);
  const [failure, setFailure] = useState<unknown>(null);
  const [loading, setLoading] = useState(false);
  const inflight = useRef<AbortController | null>(null);

  const refresh = useCallback(async () => {
    if (inflight.current) return;
    const controller = new AbortController();
    inflight.current = controller;
    setLoading(true);
    try {
      setData(await load(controller.signal));
      setFailure(null);
    } catch (err) {
      if (!controller.signal.aborted) setFailure(err);
    } finally {
      if (inflight.current === controller) inflight.current = null;
      setLoading(false);
    }
  }, [load]);

  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, intervalMs);
    return () => {
      clearInterval(timer);
      inflight.current?.abort();
      inflight.current = null;
    };
  }, [refresh, intervalMs]);

  return { data, failure, loading, refresh };
}

export function describeFailure(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
