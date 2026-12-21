import { Button, Card, Flex, Select, Skeleton, Text, TextField } from "@radix-ui/themes";
import { Download } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { PageHeader } from "../components/PageHeader";
import { ChangesApiError, ChangeItem, ChangesFilters, ChangesResult, downloadChanges, fetchChanges } from "../lib/changesApi";
import { AuthRequiredError } from "../lib/auth";
import { Login } from "./Login";
import { useMe } from "../lib/session";

type Range = "24h" | "7d" | "30d" | "custom";
const relativeFormatter = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

function rangeFilters(range: Exclude<Range, "custom">): Pick<ChangesFilters, "since" | "until"> {
  const until = new Date();
  const duration = range === "24h" ? 24 : range === "7d" ? 24 * 7 : 24 * 30;
  return { since: new Date(until.getTime() - duration * 60 * 60 * 1000).toISOString(), until: until.toISOString() };
}

function relativeTime(time: string): string {
  const seconds = Math.round((new Date(time).getTime() - Date.now()) / 1000);
  const [value, unit] = seconds > -60 && seconds < 60 ? [seconds, "second"] :
    seconds > -3600 && seconds < 3600 ? [Math.round(seconds / 60), "minute"] :
      seconds > -86400 && seconds < 86400 ? [Math.round(seconds / 3600), "hour"] :
        [Math.round(seconds / 86400), "day"];
  return relativeFormatter.format(value, unit as Intl.RelativeTimeFormatUnit);
}

export function History() {
  const { me, loading: meLoading } = useMe();
  const allowed = Boolean(me?.viaToken || me?.role === "admin" || me?.role === "owner");
  if (meLoading) return <Skeleton height="160px" aria-busy="true" aria-label="Loading access" />;
  if (!allowed) return <><PageHeader title="Partial history" description="A read-only record of recent changes." /><Card><Flex direction="column" gap="2"><Text>Only admins and owners can see this</Text><a href="/">Back to Home</a></Flex></Card></>;
  return <HistoryContent allowed={allowed} />;
}

function useHistoryControls(allowed: boolean) {
  const [range, setRange] = useState<Range>("24h");
  const [customSince, setCustomSince] = useState("");
  const [customUntil, setCustomUntil] = useState("");
  const [source, setSource] = useState("");
  const [who, setWho] = useState("");
  const [target, setTarget] = useState("");
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState(false);
  const [needsSignIn, setNeedsSignIn] = useState(false);

  const filters = useMemo<ChangesFilters>(() => {
    const times = range === "custom" && customSince && customUntil
      ? { since: new Date(customSince).toISOString(), until: new Date(customUntil).toISOString() }
      : rangeFilters(range === "custom" ? "24h" : range);
    return { ...times, source, who, target };
  }, [range, customSince, customUntil, source, who, target]);

  const history = useHistoryData(allowed, filters);

  const exportCsv = async () => {
    setExporting(true);
    try {
      await downloadChanges(filters);
      setExportError(false);
    } catch (failure) {
      if (failure instanceof AuthRequiredError) setNeedsSignIn(true);
      else setExportError(true);
    } finally {
      setExporting(false);
    }
  };

  return { range, setRange, customSince, setCustomSince, customUntil, setCustomUntil, source, setSource, who, setWho, target, setTarget, exporting, exportError, needsSignIn, exportCsv, ...history };
}

function HistoryContent({ allowed }: { allowed: boolean }) {
  const controls = useHistoryControls(allowed);
  return (
    <>
      <PageHeader title="Partial history" description="A read-only record of recent changes." actions={
          <Button onClick={controls.exportCsv} disabled={controls.exporting} style={{ minHeight: 44, maxWidth: "100%", whiteSpace: "normal" }}>
          <Download size={16} aria-hidden /> {controls.exporting ? "Preparing CSV…" : "Export CSV"}
        </Button>
      } />
      <Flex direction="column" gap="4">
        <Text>Account role changes, removals, sign-ins and Argo CD events are not yet recorded. Their absence here is not proof that nothing happened.</Text>
        {controls.needsSignIn && <Login rejected onSignedIn={() => window.location.reload()} />}
        {controls.data && <Text size="1" color="gray">Export coverage for {new Date(controls.data.from).toLocaleString()} to {new Date(controls.data.to).toLocaleString()}: {controls.data.sources.map((item) => `${item.source} ${item.available ? "available" : "unavailable"}${item.capped ? " (2 MiB tail)" : ""}, ${item.skipped} skipped`).join("; ")}. Per-file tail: 2 MiB; maximum line: 2 MiB. CSV keeps event columns first and appends coverage rows after a blank line.</Text>}
        <Card>
          <HistoryFilters range={controls.range} setRange={controls.setRange} customSince={controls.customSince} setCustomSince={controls.setCustomSince} customUntil={controls.customUntil} setCustomUntil={controls.setCustomUntil} source={controls.source} setSource={controls.setSource} who={controls.who} setWho={controls.setWho} target={controls.target} setTarget={controls.setTarget} />
        </Card>
        <HistoryFeedback controls={controls} />
      </Flex>
    </>
  );
}

function HistoryFeedback({ controls }: { controls: ReturnType<typeof useHistoryControls> }) {
  const { exportError, loading, error, data } = controls;
  const errorFeedback: Record<number, React.ReactNode> = {
    403: <Text>Only admins and owners can see this</Text>,
    401: <Login rejected onSignedIn={() => window.location.reload()} />,
    503: <Text color="red">History is unavailable right now; the server may be offline or unable to read a source.</Text>,
  };
  return <div aria-live="polite" role="status">
    {exportError && <Text color="red">History can't be read right now</Text>}
    {loading && <Skeleton height="100px" aria-label="Loading change history" />}
    {!loading && error && (errorFeedback[error] ?? <Text color="red">The server returned an error while reading history.</Text>)}
    {!loading && !error && data && <HistoryResults data={data} />}
  </div>;
}

function useHistoryData(allowed: boolean, filters: ChangesFilters) {
  const [data, setData] = useState<ChangesResult | null>(null);
  const [error, setError] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!allowed) return;
    const controller = new AbortController();
    setLoading(true);
    fetchChanges(filters, controller.signal).then((result) => {
      if (!controller.signal.aborted) { setData(result); setError(null); }
    }).catch((failure: unknown) => {
      if (!controller.signal.aborted) {
        if (failure instanceof AuthRequiredError) {
          setError(401);
          setData(null);
          return;
        }
        setError(failure instanceof ChangesApiError ? failure.status : 503);
        setData(null);
      }
    }).finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [allowed, filters]);
  return { data, error, loading };
}

function HistoryFilters(props: {
  range: Range; setRange: (value: Range) => void;
  customSince: string; setCustomSince: (value: string) => void;
  customUntil: string; setCustomUntil: (value: string) => void;
  source: string; setSource: (value: string) => void;
  who: string; setWho: (value: string) => void;
  target: string; setTarget: (value: string) => void;
}) {
  const { range, setRange, customSince, setCustomSince, customUntil, setCustomUntil, source, setSource, who, setWho, target, setTarget } = props;
  return <Flex gap="3" wrap="wrap" align="end">
    <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">Time range</Text><Select.Root value={range} onValueChange={(value) => setRange(value as Range)}><Select.Trigger aria-label="Time range" style={{ minHeight: 44 }} /><Select.Content><Select.Item value="24h">Last 24 hours</Select.Item><Select.Item value="7d">Last 7 days</Select.Item><Select.Item value="30d">Last 30 days</Select.Item><Select.Item value="custom">Custom</Select.Item></Select.Content></Select.Root></div>
    {range === "custom" && <>
      <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">From</Text><TextField.Root type="datetime-local" value={customSince} onChange={(event) => setCustomSince(event.target.value)} aria-label="From" style={{ minHeight: 44 }} /></div>
      <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">Until</Text><TextField.Root type="datetime-local" value={customUntil} onChange={(event) => setCustomUntil(event.target.value)} aria-label="Until" style={{ minHeight: 44 }} /></div>
    </>}
    <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">Source</Text><Select.Root value={source || "all"} onValueChange={(value) => setSource(value === "all" ? "" : value)}><Select.Trigger aria-label="Source" style={{ minHeight: 44 }} /><Select.Content><Select.Item value="all">All sources</Select.Item><Select.Item value="security">Security</Select.Item><Select.Item value="ansible">Ansible</Select.Item><Select.Item value="runs">Runs</Select.Item><Select.Item value="releases">Releases</Select.Item><Select.Item value="backup-volumes">Backup volumes</Select.Item><Select.Item value="notifications">Notifications</Select.Item><Select.Item value="backups">Backups</Select.Item><Select.Item value="previews">Previews</Select.Item></Select.Content></Select.Root></div>
    <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">Who</Text><TextField.Root value={who} onChange={(event) => setWho(event.target.value)} placeholder="Name or email" aria-label="Who" style={{ minHeight: 44 }} /></div>
    <div style={{ flex: "1 1 140px", minWidth: 0 }}><Text as="div" size="2" mb="1">Target</Text><TextField.Root value={target} onChange={(event) => setTarget(event.target.value)} placeholder="Search target" aria-label="Target" style={{ minHeight: 44 }} /></div>
  </Flex>;
}

function HistoryResults({ data }: { data: ChangesResult }) {
  const unavailable = data.sources.filter((item) => !item.available).map((item) => item.source);
  const partial = data.truncated || data.sources.some((item) => item.capped || item.skipped > 0) || unavailable.length > 0;
  return (
    <>
      {partial && <Card mb="3"><Text>Some history may be missing{unavailable.length ? `: ${unavailable.join(", ")} couldn't be read` : ""}{data.truncated || data.sources.some((item) => item.capped) ? ". Results were limited." : ""}{data.sources.some((item) => item.skipped > 0) ? " Some records could not be read." : ""}</Text></Card>}
      {!data.items.length && <Card><Text>No changes were found for these filters.</Text></Card>}
      {data.items.map((item) => <HistoryRow key={`${item.time}-${item.source}-${item.action}-${item.target}`} item={item} />)}
    </>
  );
}

function HistoryRow({ item }: { item: ChangeItem }) {
  return (
    <Card mb="3">
      <Flex direction="column" gap="2">
        <Text size="2"><time dateTime={item.time}>{new Date(item.time).toLocaleString()}</time> · {relativeTime(item.time)}</Text>
        <Text size="3" weight="medium">{item.who || "Unknown person"} {item.action}</Text>
        {item.target && <Text>Target: {item.target}</Text>}
        {item.result && <Text>Result: {item.result}</Text>}
        <Text size="2" color="gray">Source: {item.source}</Text>
      </Flex>
    </Card>
  );
}
