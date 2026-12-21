import { Badge, Box, Button, Card, Flex, Heading, Link, Separator, Text } from "@radix-ui/themes";
import { ChevronRight, CircleAlert, CircleCheck, DatabaseBackup, ExternalLink, GitBranch, HardDrive, Layers, MessageCircle, Server, ShieldCheck, TriangleAlert } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { Meter } from "../components/Meter";
import { PageHeader } from "../components/PageHeader";
import { StatTile } from "../components/StatTile";
import { StatusBadge } from "../components/StatusBadge";
import { summarizeApps } from "../lib/apps";
import { AttentionItem, summarizeAttention } from "../lib/attention";
import { formatAgo, formatBytes, formatDuration, plural } from "../lib/format";
import { summarizeStorage } from "../lib/storage";
import { Tone, argoConverged, certState, daysUntil, nodeProblem, toneForUsage, volumeProblem } from "../lib/status";
import { pressureLabel, serverRole } from "../lib/vocabulary";
import { BackupsState, useBackups } from "../lib/backupsApi";
import { useAssistant, useAssistantPage } from "../components/assistant/AssistantProvider";

export function Overview({ report }: { report: Report }) {
  const now = new Date(report.collectedAt);
  const { state: backups } = useBackups();
  const attention = summarizeAttention(report, backups);
  const critical = attention.filter((item) => item.severity === "critical").length;
  // The assistant is told exactly what the health card says, not left to read it off the screen.
  useAssistantPage(
    attention.length === 0
      ? "Overview: every check on this server and cluster is passing."
      : `Overview. Problems and warnings shown, most important first:\n${attention
          .map((item) => `- ${item.severity}: ${item.title}${item.detail ? ` (${item.detail})` : ""}`)
          .join("\n")}`,
  );

  return (
    <>
      <PageHeader
        title="Overview"
        description={`${report.host.hostname || "Whole cluster"} · checked ${formatAgo(report.collectedAt, new Date())}`}
      />
      <Flex direction="column" gap="5">
        <HealthCard attention={attention} critical={critical} />
        <Tiles report={report} now={now} backups={backups} />
        <BackupsCard backups={backups} now={now} />
        <PreviewsCard report={report} />
        <div className="split">
          <ResourcesCard report={report} />
          <ServersCard report={report} />
        </div>
      </Flex>
    </>
  );
}

// askAboutProblem words a dashboard item as the plain request a person would type,
// so the assistant starts from exactly what the page showed.
function askAboutProblem(item: AttentionItem): string {
  const detail = item.detail ? ` (${item.detail})` : "";
  return `The dashboard says: ${item.title}${detail}. What does that mean, and can you help me fix it?`;
}

function HealthCard({ attention, critical }: { attention: AttentionItem[]; critical: number }) {
  const assistant = useAssistant();
  const tone: Tone = critical > 0 ? "red" : attention.length > 0 ? "amber" : "green";
  const title =
    attention.length === 0
      ? "Everything is running normally"
      : critical > 0
        ? `${plural(critical, "problem")}${attention.length > critical ? `, ${plural(attention.length - critical, "warning")}` : ""}`
        : `${plural(attention.length, "thing")} to keep an eye on`;
  const Icon = tone === "green" ? CircleCheck : tone === "red" ? CircleAlert : TriangleAlert;

  return (
    <Card size="3" style={{ padding: 0, overflow: "hidden" }}>
      <Flex align="center" gap="4" p="4" style={{ background: `var(--${tone}-a3)` }}>
        <Box style={{ color: `var(--${tone}-11)`, display: "flex" }}>
          <Icon size={28} aria-hidden />
        </Box>
        <Flex direction="column">
          <Heading size="5" as="h2">{title}</Heading>
          <Text size="2" color="gray">
            {attention.length === 0 ? "Every check on this server and cluster is passing." : "Most important first. Select an item to see the details."}
          </Text>
        </Flex>
      </Flex>
      {attention.map((item) => (
        <div key={item.id} className="attention-item">
          <a className="attention-row" href={hrefFor(item.to)}>
            <Box style={{ color: `var(--${item.severity === "critical" ? "red" : "amber"}-11)`, paddingTop: 2, display: "flex" }}>
              {item.severity === "critical" ? <CircleAlert size={18} aria-label="Problem" /> : <TriangleAlert size={18} aria-label="Warning" />}
            </Box>
            <Flex direction="column" style={{ flex: 1, minWidth: 0 }}>
              <Text size="2" weight="medium">{item.title}</Text>
              {item.detail && <Text size="2" color="gray" className="mono">{item.detail}</Text>}
            </Flex>
            <ChevronRight size={16} color="var(--gray-9)" aria-hidden style={{ marginTop: 3 }} />
          </a>
          {/* The hand-off from "I see a problem" to "help me fix it": pressing opens the
              assistant with the problem already asked. Reading is automatic; any change
              it proposes still waits for the person's approval in the drawer. */}
          <Button variant="soft" size="1" className="attention-fix" onClick={() => assistant.ask(askAboutProblem(item))} aria-label={`Fix with the assistant: ${item.title}`}>
            <MessageCircle size={14} aria-hidden /> Fix with assistant
          </Button>
        </div>
      ))}
    </Card>
  );
}

function Tiles({ report, now, backups }: { report: Report; now: Date; backups: BackupsState | null | undefined }) {
  const { rke2 } = report;
  const servers = rke2.nodes ?? [];
  const apps = summarizeApps(rke2.workloads ?? [], rke2.pods ?? []);
  const deployments = rke2.argoApps ?? [];
  const certificates = rke2.certificates ?? [];
  const volumes = rke2.volumes ?? [];

  const serversReady = servers.filter((server) => !nodeProblem(server)).length;
  const appsRunning = apps.filter((app) => app.healthy).length;
  const deploymentsOk = deployments.filter(argoConverged).length;
  const volumeProblems = volumes.filter(volumeProblem).length;
  const capacity = rke2.storageCapacity && rke2.storageCapacity.disks.length > 0 ? summarizeStorage(rke2.storageCapacity, volumes) : null;
  const certProblems = certificates.filter((certificate) => certState(certificate, now) !== "ok").length;
  const nextExpiry = certificates
    .map((certificate) => certificate.notAfter)
    .filter((value): value is string => Boolean(value))
    .map((value) => daysUntil(value, now))
    .sort((a, b) => a - b)[0];

  return (
    <div className="tile-grid">
      <StatTile
        icon={<Server size={16} />}
        label="Servers"
        value={`${serversReady} of ${servers.length}`}
        caption={serversReady === servers.length ? "All ready" : `${servers.length - serversReady} need attention`}
        tone={serversReady === servers.length ? "green" : "red"}
        to={{ path: "overview" }}
      />
      <StatTile
        icon={<Layers size={16} />}
        label="Apps"
        value={`${appsRunning} of ${apps.length}`}
        caption={appsRunning === apps.length ? "All running" : `${apps.length - appsRunning} need attention`}
        tone={appsRunning === apps.length ? "green" : "red"}
        to={{ path: "workloads", params: { problems: "1" } }}
      />
      <StatTile
        icon={<GitBranch size={16} />}
        label="Deployments"
        value={`${deploymentsOk} of ${deployments.length}`}
        caption={deploymentsOk === deployments.length ? "All up to date" : `${deployments.length - deploymentsOk} need attention`}
        tone={deploymentsOk === deployments.length ? "green" : "amber"}
        to={{ path: "workloads", params: { focus: "deployments" } }}
      />
      {capacity ? (
        <StatTile
          icon={<HardDrive size={16} />}
          label="Storage"
          value={`${Math.round(capacity.usedFraction * 100)}% used`}
          caption={volumeProblems > 0 ? `${plural(volumeProblems, "volume")} with problems` : `${formatBytes(capacity.usedBytes)} of ${formatBytes(capacity.totalBytes)}`}
          tone={volumeProblems > 0 ? "red" : toneForUsage(capacity.fullestFraction)}
          to={{ path: "workloads", params: { focus: "storage" } }}
        />
      ) : (
        <StatTile
          icon={<HardDrive size={16} />}
          label="Storage"
          value={plural(volumes.length, "volume")}
          caption={volumeProblems === 0 ? "All healthy" : `${volumeProblems} with problems`}
          tone={volumeProblems === 0 ? "green" : "red"}
          to={{ path: "workloads", params: { focus: "storage" } }}
        />
      )}
      {backups && backups.summary !== "off" && (
        <StatTile
          icon={<DatabaseBackup size={16} />}
          label="Backups"
          value={`${backups.volumes.filter((volume) => volume.state === "protected").length} of ${backups.volumes.length}`}
          caption={backups.summary === "ok" ? "All volumes protected" : backups.summary === "failing" ? "Storage unreachable" : "Some volumes need attention"}
          tone={backups.summary === "ok" ? "green" : backups.summary === "failing" ? "red" : "amber"}
          to={{ path: "backups" }}
        />
      )}
      <StatTile
        icon={<ShieldCheck size={16} />}
        label="Certificates"
        value={String(certificates.length)}
        caption={
          certProblems > 0
            ? `${certProblems} need attention`
            : nextExpiry === undefined
              ? "None issued"
              : `Next renewal in ${plural(nextExpiry, "day")}`
        }
        tone={certProblems === 0 ? "green" : "amber"}
        to={{ path: "workloads", params: { focus: "certificates" } }}
      />
    </div>
  );
}

// When each volume was last copied, and how much data that covers. The oldest copy is the
// number that matters: a cluster is only as protected as its most out-of-date volume. Shown
// once a backup target exists; the Backups page has the controls.
function BackupsCard({ backups, now }: { backups: BackupsState | null | undefined; now: Date }) {
  if (!backups || backups.summary === "off") return null;
  const lastCopy = (volume: BackupsState["volumes"][number]) => (volume.sync ? volume.lastSyncAt : volume.lastBackupAt);
  const covered = backups.volumes.filter((volume) => volume.state !== "unprotected");
  const times = covered.map((volume) => ({ volume, at: lastCopy(volume) }));
  const copied = times.filter((item): item is { volume: typeof item.volume; at: string } => Boolean(item.at));
  copied.sort((a, b) => new Date(a.at).getTime() - new Date(b.at).getTime());
  const oldest = copied[0];
  const newest = copied[copied.length - 1];
  const protectedVolumes = backups.volumes.filter((volume) => volume.state === "protected");
  const behind = backups.volumes.filter((volume) => volume.state === "stale");
  const headline = backups.summary === "failing" ? "Backup storage can't be reached" : behind.length > 0 ? `${plural(behind.length, "volume")} behind` : protectedVolumes.length === backups.volumes.length ? "Every volume is protected" : "Some volumes aren't backed up";
  const tone: Tone = backups.summary === "failing" ? "red" : backups.summary === "ok" ? "green" : "amber";
  return (
    <Card size="3">
      <Flex justify="between" align="baseline" mb="3" wrap="wrap" gap="2">
        <Heading size="4" as="h2">Backups</Heading>
        <Flex gap="3" align="center">
          <StatusBadge tone={tone}>{headline}</StatusBadge>
          <Link href={hrefFor({ path: "backups" })} size="2">Manage</Link>
        </Flex>
      </Flex>
      <Flex gap="5" wrap="wrap">
        <Flex direction="column">
          <Text size="1" color="gray">Latest copy</Text>
          <Text size="3" weight="medium">{newest ? formatAgo(newest.at, now) : "none yet"}</Text>
        </Flex>
        <Flex direction="column">
          <Text size="1" color="gray">Oldest copy</Text>
          <Text size="3" weight="medium">{oldest ? formatAgo(oldest.at, now) : "none yet"}</Text>
          {oldest && <Text size="1" color="gray" truncate>{oldest.volume.claim ?? oldest.volume.name}</Text>}
        </Flex>
        <Flex direction="column">
          <Text size="1" color="gray">Data in protected volumes</Text>
          <Text size="3" weight="medium">{formatBytes(protectedVolumes.reduce((sum, volume) => sum + volume.usedBytes, 0))}</Text>
          <Text size="1" color="gray">{protectedVolumes.length} of {backups.volumes.length} volumes</Text>
        </Flex>
      </Flex>
      {behind.length > 0 && (
        <Box mt="3">
          {behind.slice(0, 5).map((volume) => (
            <Flex key={volume.name} justify="between" gap="3" py="1">
              <Text size="2" truncate>{volume.claim ?? volume.name}</Text>
              <Text size="2" color="amber">{lastCopy(volume) ? `last copied ${formatAgo(lastCopy(volume)!, now)}` : "never copied"}</Text>
            </Flex>
          ))}
          {behind.length > 5 && <Text size="1" color="gray">and {behind.length - 5} more</Text>}
        </Box>
      )}
    </Card>
  );
}

// Changes being tried before they are merged. Shown only while there are any, so a cluster
// with previews off has nothing extra on its overview.
function PreviewsCard({ report }: { report: Report }) {
  const previews = report.rke2.previews ?? [];
  if (previews.length === 0) return null;
  const deployments = new Map((report.rke2.argoApps ?? []).map((app) => [app.name, app]));
  return (
    <Card size="3">
      <Flex justify="between" align="baseline" mb="3">
        <Heading size="4" as="h2">Previews</Heading>
        <Text size="2" color="gray">{plural(previews.length, "change")} being tried before merging</Text>
      </Flex>
      {previews.map((preview, index) => {
        const deployment = deployments.get(preview.name);
        const ready = deployment ? argoConverged(deployment) : false;
        return (
          <Box key={preview.name}>
            {index > 0 && <Separator size="4" my="3" />}
            <Flex justify="between" align="center" gap="3" wrap="wrap">
              <Flex direction="column" style={{ minWidth: 0 }}>
                <Text size="2" weight="medium" truncate>{preview.app}</Text>
                <Text size="1" color="gray">Change #{preview.number}</Text>
              </Flex>
              <Flex gap="3" align="center">
                <StatusBadge tone={ready ? "green" : "amber"}>{ready ? "Running" : "Starting or out of date"}</StatusBadge>
                {preview.address ? (
                  <Link href={preview.address} target="_blank" rel="noreferrer noopener" size="2">
                    Open preview <ExternalLink size={12} aria-hidden style={{ verticalAlign: "-1px" }} />
                  </Link>
                ) : (
                  <Text size="1" color="gray" title="The app's .app.yaml does not name a front door (preview_service and preview_port).">No link</Text>
                )}
              </Flex>
            </Flex>
          </Box>
        );
      })}
    </Card>
  );
}

function ResourcesCard({ report }: { report: Report }) {
  const metrics = report.metrics;
  return (
    <Card size="3">
      <Flex justify="between" align="baseline" mb="4">
        <Heading size="4" as="h2">Resources</Heading>
        {metrics && <Text size="2" color="gray">Running for {formatDuration(metrics.uptimeSeconds)}</Text>}
      </Flex>
      {!metrics ? (
        <Text size="2" color="gray">
          {report.host.hostname
            ? "Resource figures aren't available for this server."
            : "Processor, memory and disk figures belong to one machine, so they are on each server's own agent."}
        </Text>
      ) : (
        <Flex direction="column" gap="4">
          {metrics.cpuCount > 0 && (
            <Meter
              label="Processor load"
              fraction={metrics.load1 / metrics.cpuCount}
              detail={`${metrics.load1.toFixed(2)} on ${plural(metrics.cpuCount, "core")}`}
            />
          )}
          {metrics.memTotalBytes > 0 && (
            <Meter
              label="Memory"
              fraction={(metrics.memTotalBytes - metrics.memAvailableBytes) / metrics.memTotalBytes}
              detail={`${formatBytes(metrics.memTotalBytes - metrics.memAvailableBytes)} of ${formatBytes(metrics.memTotalBytes)}`}
            />
          )}
          {[...(metrics.disks ?? [])]
            .sort((a, b) => b.usedBytes / b.totalBytes - a.usedBytes / a.totalBytes)
            .slice(0, 3)
            .map((disk) => (
              <Meter
                key={disk.mount}
                label={`Disk ${disk.mount}`}
                fraction={disk.totalBytes > 0 ? disk.usedBytes / disk.totalBytes : 0}
                detail={`${formatBytes(disk.usedBytes)} of ${formatBytes(disk.totalBytes)}`}
              />
            ))}
        </Flex>
      )}
    </Card>
  );
}

function ServersCard({ report }: { report: Report }) {
  const servers = report.rke2.nodes ?? [];
  return (
    <Card size="3">
      <Flex justify="between" align="baseline" mb="4">
        <Heading size="4" as="h2">Servers</Heading>
        {report.rke2.version && <Text size="2" color="gray">Cluster software {report.rke2.version}</Text>}
      </Flex>
      {servers.length === 0 ? (
        <Text size="2" color="gray">No servers reported yet.</Text>
      ) : (
        servers.map((server, index) => (
          <Box key={server.name}>
            {index > 0 && <Separator size="4" my="3" />}
            <Flex justify="between" align="center" gap="3">
              <Flex direction="column" style={{ minWidth: 0 }}>
                <Text size="2" weight="medium" truncate>{server.name}</Text>
                <Text size="1" color="gray" className="mono">{server.internalIp ?? ""}</Text>
              </Flex>
              <Flex gap="2" align="center" wrap="wrap" justify="end">
                {[...new Set(server.roles?.map(serverRole))].map((role) => (
                  <Badge key={role} color="gray" variant="outline" size="1">{role}</Badge>
                ))}
                <StatusBadge tone={nodeProblem(server) ? "red" : server.cordoned ? "amber" : "green"}>
                  {!server.ready ? "Not ready" : server.pressure?.length ? server.pressure.map(pressureLabel).join(", ") : server.cordoned ? "Not accepting new work" : "Ready"}
                </StatusBadge>
              </Flex>
            </Flex>
          </Box>
        ))
      )}
    </Card>
  );
}
