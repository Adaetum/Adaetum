import { Button, Flex, Heading, Text } from "@radix-ui/themes";
import { useMemo, useState } from "react";
import { Pod, PodLogsResponse, fetchPodLogs } from "../../api";

const WINDOWS = [
  { label: "Last 15 minutes", seconds: 900 },
  { label: "Last hour", seconds: 3600 },
  { label: "Last 24 hours", seconds: 86400 },
  { label: "Last 7 days", seconds: 604800 },
  { label: "Any time", seconds: undefined },
];

function errorStatus(error: unknown): number | undefined {
  return error && typeof error === "object" && "status" in error
    ? Number((error as { status: unknown }).status)
    : undefined;
}

function logErrorMessage(error: unknown, previous: boolean): string {
  const statusCode = errorStatus(error);
  if (statusCode === 403) return "Logs for the secret store are not shown.";
  if (statusCode === 404) return previous ? "There is no previous instance, or this pod is gone." : "This pod is gone.";
  if (statusCode === 503) return "Logs can't be read right now and this read was not recorded; try again.";
  return error ? "Logs could not be read. Check the choices and try again." : "";
}

function preferredPod(pods: Pod[]): Pod | undefined {
  return [...pods].sort((a, b) => b.restarts - a.restarts || Number(a.readyContainers === a.totalContainers) - Number(b.readyContainers === b.totalContainers))[0];
}

function podContainers(pod?: Pod) {
  return [...(pod?.containers ?? []), ...(pod?.initContainers ?? [])];
}

function selectedName(preferred: string, chosen: string, available: string[]): string {
  if (available.includes(preferred)) return preferred;
  if (available.includes(chosen)) return chosen;
  return available[0] ?? "";
}

function resolvePodName(selected: string | undefined, preferred: string, chosen: string, available: string[]): string {
  if (selected && available.includes(selected)) return selected;
  return selectedName(preferred, chosen, available);
}

function useLogSelection(pods: Pod[], selectedPod?: string, selectedContainer?: string) {
  const availablePods = useMemo(() => [...pods].sort((a, b) => a.name.localeCompare(b.name)), [pods]);
  const preferred = preferredPod(availablePods);
  const [chosenPodName, setChosenPodName] = useState("");
  const podName = resolvePodName(selectedPod, preferred?.name ?? "", chosenPodName, availablePods.map((item) => item.name));
  const pod = availablePods.find((item) => item.name === podName);
  const allContainers = podContainers(pod);
  const containers = allContainers.map((item) => item.name);
  const firstContainer = [...allContainers].sort((a, b) => b.restartCount - a.restartCount)[0]?.name ?? containers[0] ?? "";
  const [chosenContainer, setChosenContainer] = useState("");
  const container = selectedName(selectedContainer ?? firstContainer, chosenContainer, containers);
  function selectPod(nextName: string) {
    const nextPod = availablePods.find((item) => item.name === nextName);
    setChosenPodName(nextName);
    setChosenContainer(podContainers(nextPod).sort((a, b) => b.restartCount - a.restartCount)[0]?.name ?? "");
  }
  return { availablePods, pod, containers, podName, container, selectPod, setContainer: setChosenContainer };
}

function useLogRequest(pod: Pod | undefined, container: string) {
  const [previous, setPrevious] = useState(false);
  const [windowSeconds, setWindowSeconds] = useState<number | undefined>(900);
  const [tailLines, setTailLines] = useState(200);
  const [search, setSearch] = useState("");
  const [result, setResult] = useState<PodLogsResponse | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(false);

  async function refresh() {
    if (!pod || !container) return;
    setLoading(true);
    setError(null);
    setResult(null);
    try {
      setResult(await fetchPodLogs({
        namespace: pod.namespace,
        pod: pod.name,
        container,
        previous,
        tailLines,
        sinceSeconds: windowSeconds,
        search,
      }));
    } catch (failure) {
      setError(failure);
    } finally {
      setLoading(false);
    }
  }

  const logText = result?.lines.join("\n") ?? "";
  const message = logErrorMessage(error, previous);
  return { previous, windowSeconds, tailLines, search, result, loading, message, logText, setPrevious, setWindowSeconds, setTailLines, setSearch, refresh, clearResult: () => setResult(null) };
}

function useLogActions(logText: string, pod: Pod | undefined, container: string) {
  const [status, setStatus] = useState("");
  async function copyLogs() {
    try {
      await navigator.clipboard.writeText(logText);
      setStatus("Logs copied.");
    } catch {
      setStatus("Could not copy logs. Select the text and copy it instead.");
    }
  }

  function downloadLogs() {
    const url = URL.createObjectURL(new Blob([logText], { type: "text/plain;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = `${pod?.name ?? "pod"}-${container || "logs"}.txt`;
    link.click();
    URL.revokeObjectURL(url);
    setStatus("Text file downloaded.");
  }
  return { status, copyLogs, downloadLogs };
}

function useLogsPanel(pods: Pod[], selectedPod?: string, selectedContainer?: string) {
  const selection = useLogSelection(pods, selectedPod, selectedContainer);
  const request = useLogRequest(selection.pod, selection.container);
  const actions = useLogActions(request.logText, selection.pod, selection.container);
  function selectPod(nextName: string) {
    selection.selectPod(nextName);
    request.clearResult();
  }
  return { ...selection, ...request, ...actions, selectPod };
}

export function LogsPanel({ pods, selectedPod, selectedContainer }: { pods: Pod[]; selectedPod?: string; selectedContainer?: string }) {
  const logs = useLogsPanel(pods, selectedPod, selectedContainer);
  const controlStyle = { minHeight: 44, maxWidth: "100%" } as const;
  return (
    <Flex direction="column" gap="3">
      <Heading size="4">Logs</Heading>
      {logs.availablePods.length === 0 ? <Text size="2" color="gray">No pods are running. Logs may still be available after an app has stopped.</Text> : (
        <>
          <LogsControls logs={logs} controlStyle={controlStyle} />
          <Text size="1" color="gray">Secrets are hidden on a best-effort basis. Every read is recorded.</Text>
          <LogsStatus loading={logs.loading} message={logs.message} result={logs.result} status={logs.status} />
          {logs.result && <LogsOutput result={logs.result} logText={logs.logText} controlStyle={controlStyle} copyLogs={logs.copyLogs} downloadLogs={logs.downloadLogs} />}
        </>
      )}
    </Flex>
  );
}

type LogsState = ReturnType<typeof useLogsPanel>;

function LogsControls({ logs, controlStyle }: { logs: LogsState; controlStyle: React.CSSProperties }) {
  const { availablePods, pod, containers, podName, container, previous, windowSeconds, tailLines, search, loading } = logs;
  return (
    <Flex gap="3" wrap="wrap" align="end">
      <label style={{ display: "grid", gap: 4 }}>
        <Text size="2">Pod</Text>
        <Text size="1" color="gray">A running copy of this app</Text>
        <select style={controlStyle} value={podName} onChange={(event) => logs.selectPod(event.target.value)}>
          {availablePods.map((item) => <option key={item.name} value={item.name}>{item.name} · {item.restarts} {item.restarts === 1 ? "restart" : "restarts"}</option>)}
        </select>
      </label>
      <label style={{ display: "grid", gap: 4 }}>
        <Text size="2">Container</Text>
        <select style={controlStyle} value={container} onChange={(event) => logs.setContainer(event.target.value)}>
          {containers.map((name) => {
            const item = [...(pod?.containers ?? []), ...(pod?.initContainers ?? [])].find((candidate) => candidate.name === name);
            return <option key={name} value={name}>{name}{new Set((pod?.initContainers ?? []).map((init) => init.name)).has(name) ? ` (setup · ${item?.status ?? "status unknown"})` : ""} · {item?.restartCount ?? 0} restarts{item?.hasPrevious ? " · previous logs available" : " · no previous logs"}</option>;
          })}
        </select>
      </label>
      <label style={{ display: "grid", gap: 4 }}>
        <Text size="2">Time window</Text>
        <select style={controlStyle} value={windowSeconds ?? "any"} onChange={(event) => logs.setWindowSeconds(event.target.value === "any" ? undefined : Number(event.target.value))}>
          {WINDOWS.map((item) => <option key={item.label} value={item.seconds ?? "any"}>{item.label}</option>)}
        </select>
      </label>
      <label style={{ display: "grid", gap: 4 }}>
        <Text size="2">Newest lines (up to 1,000)</Text>
        <input style={controlStyle} type="number" min={0} max={1000} value={tailLines} onChange={(event) => logs.setTailLines(Math.max(0, Math.min(1000, Number(event.target.value) || 0)))} />
      </label>
      <label style={{ display: "grid", gap: 4, flex: "1 1 180px" }}>
        <Text size="2">Find text</Text>
        <input style={controlStyle} value={search} onChange={(event) => logs.setSearch(event.target.value)} />
      </label>
      <label style={{ minHeight: 44, display: "flex", alignItems: "center", gap: 8 }}>
        <input type="checkbox" checked={previous} onChange={(event) => logs.setPrevious(event.target.checked)} />
        <Text size="2">Previous instance (the run before the last restart)</Text>
      </label>
      <Button style={controlStyle} disabled={!pod || !container || loading} onClick={() => void logs.refresh()}>{loading ? "Refreshing…" : "Refresh"}</Button>
    </Flex>
  );
}

function LogsStatus({ loading, message, result, status }: { loading: boolean; message: string; result: PodLogsResponse | null; status: string }) {
  return (
    <div aria-live="polite" role="status">
      {loading && <Text size="2">Loading logs…</Text>}
      {message && <Text size="2" color="red">{message}</Text>}
      {result && result.lines.length === 0 && <Text size="2" color="gray">No matching log lines were found. Try a wider time window or clear Find text.</Text>}
      {result?.truncated && <Text as="div" size="2" color="amber">Only the newest requested lines are shown. Increase Newest lines to see more.</Text>}
      {result?.scanTruncated && <Text as="div" size="2" color="amber">The search reached its scan limit. Narrow the time window or use a more specific search.</Text>}
      {status && <Text as="div" size="2">{status}</Text>}
    </div>
  );
}

function LogsOutput({ result, logText, controlStyle, copyLogs, downloadLogs }: {
  result: PodLogsResponse;
  logText: string;
  controlStyle: React.CSSProperties;
  copyLogs: () => Promise<void>;
  downloadLogs: () => void;
}) {
  return (
    <>
      <Flex gap="2" wrap="wrap">
        <Button variant="soft" style={controlStyle} disabled={!logText} onClick={() => void copyLogs()}>Copy</Button>
        <Button variant="soft" style={controlStyle} disabled={!logText} onClick={downloadLogs}>Download as text</Button>
      </Flex>
      {result.lines.length > 0 && <pre style={{ margin: 0, padding: 12, overflowX: "auto", maxWidth: "100%", whiteSpace: "pre", fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace", fontSize: "0.875rem" }}>{logText}</pre>}
    </>
  );
}
