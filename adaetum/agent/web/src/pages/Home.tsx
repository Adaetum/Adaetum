import { useEffect, useState } from "react";
import { Button, Card, Flex, Heading, Link, Text } from "@radix-ui/themes";
import { ExternalLink } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { PageHeader } from "../components/PageHeader";
import { TailnetHttpsNotice } from "../components/TailnetHttpsNotice";
import { summarizeApps, summarizeAppCards } from "../lib/apps";
import { BackupsState, useBackups } from "../lib/backupsApi";
import { AttentionItem, summarizeAttention } from "../lib/attention";
import { formatAgo, plural } from "../lib/format";
import { traceFor } from "../lib/trace";
import { useMe } from "../lib/session";
import { choosePinnedTiles, setPinnedIdentity, usePinnedTiles } from "../lib/preferences";
import { addPinnedTile, DEFAULT_PINNED_TILES, MetricID, movePinnedTile, PinnedTile, removePinnedTile } from "../lib/pinnedTiles";
import { CopyMessageButton } from "./overview/CopyMessageButton";

function headline(attention: AttentionItem[]): string {
  if (attention.length === 0) return "All the checks Adaetum can see are passing";
  const critical = attention.filter((item) => item.severity === "critical").length;
  if (critical === 0) return `${plural(attention.length, "thing")} to keep an eye on`;
  const warnings = attention.length - critical;
  return `${plural(critical, "problem")}${warnings > 0 ? `, ${plural(warnings, "warning")}` : ""}`;
}
function backupSentence(backups: BackupsState | null | undefined): string {
  if (!backups) return "Backup status is not available right now.";
  if (backups.summary === "off") return "Backups are not set up for stored data areas.";
  if (backups.summary === "failing") return "Backup storage cannot be reached, so new copies may not finish.";
  const recent = backups.volumes.filter((volume) => volume.state === "protected").length;
  return `Recent copies exist for ${recent} of ${backups.volumes.length} stored data areas. Restoring from them has not been tested.`;
}
function YourApps({ report }: { report: Report }) {
  const cards = summarizeAppCards(report.rke2.workloads ?? [], report.rke2.pods ?? [], report.rke2.argoApps ?? [], report.rke2.volumes ?? []);
  const apps = summarizeApps(report.rke2.workloads ?? [], report.rke2.pods ?? []);
  const openable = cards.filter((card) => apps.some((app) => app.name === card.name))
    .map((card) => ({ name: card.name, host: traceFor(card, cards, report.rke2.kubeServices ?? [], report.rke2.ingresses ?? []).addresses.find((item) => !item.tailnet)?.host }))
    .filter((app): app is { name: string; host: string } => Boolean(app.host));
  return <Card size="3"><Heading size="4" as="h2" mb="2">Your apps</Heading>
    {openable.map((app) => <Flex key={app.name} justify="between" align="center" gap="3" py="1"><Text size="2">{app.name}</Text><Link href={`https://${app.host}`} target="_blank" rel="noreferrer noopener">Open <ExternalLink size={12} aria-hidden /></Link></Flex>)}
    {openable.length === 0 && <Text size="2" color="gray">{plural(apps.length, "app")} have no web address to open.</Text>}
  </Card>;
}
function Metric({ metric, report }: { metric: MetricID; report: Report }) {
  const value = metric === "disk"
    ? (() => { const disks = [...(report.metrics?.disks ?? [])]; const disk = disks.sort((a, b) => b.usedBytes / Math.max(b.totalBytes, 1) - a.usedBytes / Math.max(a.totalBytes, 1))[0]; return disk ? `${Math.round(100 * disk.usedBytes / Math.max(disk.totalBytes, 1))}%` : "Not available"; })()
    : metric === "memory"
      ? report.metrics?.memTotalBytes ? `${Math.round(100 * (report.metrics.memTotalBytes - report.metrics.memAvailableBytes) / report.metrics.memTotalBytes)}%` : "Not available"
      : (() => { const pods = report.rke2.pods ?? []; const used = pods.reduce((sum, pod) => sum + (pod.cpuMillis ?? 0), 0); return pods.some((pod) => pod.cpuMillis !== undefined) ? `${used} millicores` : "Not available"; })();
  const label = metric === "disk" ? "Host disk used" : metric === "memory" ? "Host memory used" : "Workload CPU";
  return <Card size="3"><Heading size="4" as="h2">{label}</Heading><Text size="5" as="p">{value}</Text><Text size="1" color="gray">As of {formatAgo(report.collectedAt, new Date())} · this server's report</Text></Card>;
}

export function Home({ report }: { report: Report }) {
  const { state: backups } = useBackups();
  const { me } = useMe();
  const tiles = usePinnedTiles();
  const [editing, setEditing] = useState(false);
  const attention = summarizeAttention(report, backups);
  const checkedAt = report.collectedAt;
  useEffect(() => { setPinnedIdentity(me?.id ?? null, Boolean(me?.viaToken), me?.pinnedTiles); }, [me?.id, me?.viaToken, me?.pinnedTiles]);
  const update = (next: PinnedTile[]) => { void choosePinnedTiles(next); };
  const addChoices: { label: string; tile: PinnedTile }[] = [
    { label: "Overall health", tile: { id: "health" } }, { label: "Backup status", tile: { id: "backups" } },
    { label: "App links", tile: { id: "apps" } },
    ...([["disk", "Host disk use"], ["memory", "Host memory use"], ["workload-cpu", "Workload CPU"]] as [MetricID, string][]).map(([metric, label]) => ({ label, tile: { id: "metric" as const, metric } })),
  ];
  return <>
    <PageHeader title="Home" description="A quick picture of what Adaetum can check." />
    <Flex direction="column" gap="4" style={{ maxWidth: 760, minWidth: 0 }}>
      <Flex gap="2" wrap="wrap"><Button variant={editing ? "solid" : "soft"} onClick={() => setEditing(!editing)}>{editing ? "Done" : "Edit dashboard"}</Button>
        {editing && <Button variant="ghost" onClick={() => update(DEFAULT_PINNED_TILES)}>Reset to default</Button>}</Flex>
      <TailnetHttpsNotice />
      {editing && <Card><Text as="p" size="2">Add a tile</Text><Flex gap="2" wrap="wrap">{addChoices.map(({ label, tile }) => <Button key={label} size="2" variant="outline" disabled={tiles.some((item) => JSON.stringify(item) === JSON.stringify(tile))} onClick={() => update(addPinnedTile(tiles, tile))}>{label}</Button>)}</Flex></Card>}
      {(tiles.length ? tiles : DEFAULT_PINNED_TILES).map((tile, index) => <div key={JSON.stringify(tile)} style={{ minWidth: 0 }}>
        {tile.id === "health" ? <><Card size="3"><Heading size="5" as="h2">{headline(attention)}</Heading><Text size="3">Last checked {formatAgo(checkedAt, new Date())}.</Text></Card>
          {attention.length > 0 && <Card size="3" mt="3"><Heading size="4" as="h2" mb="2">Things to look at</Heading><Flex direction="column" gap="3">{attention.map((item) => <Flex key={item.id} direction="column" gap="1"><Link href={hrefFor(item.to)}>{item.title}</Link>{item.means && <Text size="2" color="gray">{item.means}</Text>}<CopyMessageButton items={item} checkedAt={checkedAt} pageUrl={window.location.href} /></Flex>)}</Flex></Card>}</> : null}
        {tile.id === "backups" && <Card size="3"><Heading size="4" as="h2" mb="2">Backups</Heading><Text size="2">{backupSentence(backups)}</Text><br /><Link href={hrefFor({ path: "backups" })}>Open Backups</Link></Card>}
        {tile.id === "apps" && <YourApps report={report} />}
        {tile.id === "metric" && tile.metric && <Metric metric={tile.metric} report={report} />}
        {editing && <Flex gap="2" mt="2" wrap="wrap"><Button size="2" variant="outline" disabled={index === 0} onClick={() => update(movePinnedTile(tiles, index, -1))}>Move up</Button><Button size="2" variant="outline" disabled={index === tiles.length - 1} onClick={() => update(movePinnedTile(tiles, index, 1))}>Move down</Button><Button size="2" color="red" variant="soft" onClick={() => update(removePinnedTile(tiles, index))}>Remove</Button></Flex>}
      </div>)}
      <Link href={hrefFor({ path: "overview" })}>See the full Overview</Link>
    </Flex>
  </>;
}
