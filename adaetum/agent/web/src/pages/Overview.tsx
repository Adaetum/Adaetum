import { Badge, Box, Button, Card, Flex, Heading, Link, Separator, Text } from "@radix-ui/themes";
import { ChevronRight, CircleAlert, CircleCheck, ExternalLink, MessageCircle, TriangleAlert } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { Meter } from "../components/Meter";
import { PageHeader } from "../components/PageHeader";
import { StatusBadge } from "../components/StatusBadge";
import { AttentionItem, summarizeAttention } from "../lib/attention";
import { formatAgo, formatBytes, formatDuration, plural } from "../lib/format";
import { Tone, argoConverged, nodeProblem } from "../lib/status";
import { pressureLabel, serverRole } from "../lib/vocabulary";
import { useBackups } from "../lib/backupsApi";
import { useAssistant, useAssistantPage } from "../components/assistant/AssistantProvider";
import { BackupsCard } from "./overview/BackupsCard";
import { Tiles } from "./overview/Tiles";
import { CopyMessageButton } from "./overview/CopyMessageButton";
import { HostRecovery } from "./overview/hostRecovery";
import { useConnection } from "../lib/connection";
import { useRunsOverview } from "../lib/runsApi";

export function Overview({ report }: { report: Report }) {
  const now = new Date(report.collectedAt);
  const { state: backups } = useBackups();
  const attention = summarizeAttention(report, backups);
  const { connection } = useConnection();
  const { runs } = useRunsOverview();
  const hostAgent = connection?.role === "host";
  const critical = attention.filter((item) => item.severity === "critical").length;
  // The assistant is told exactly what the health card says, not left to read it off the screen.
  useAssistantPage(
    attention.length === 0
      ? "Overview: every check Adaetum can see for this server system is passing."
      : `Overview. Problems and warnings shown, most important first:\n${attention
          .map((item) => `- ${item.severity}: ${item.title}${item.detail ? ` (${item.detail})` : ""}`)
          .join("\n")}`,
  );

  return (
    <>
      <PageHeader
        title="Overview"
        description={`${report.host.hostname || "This server system"} · checked ${formatAgo(report.collectedAt, new Date())}`}
      />
      <Flex direction="column" gap="5">
        {hostAgent && <HostRecovery runs={runs} />}
        <HealthCard attention={attention} critical={critical} checkedAt={report.collectedAt} />
        {hostAgent && connection?.cluster === "unreachable" && <HostClusterNotice />}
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

function HealthCard({ attention, critical, checkedAt }: { attention: AttentionItem[]; critical: number; checkedAt: string }) {
  const assistant = useAssistant();
  const tone: Tone = critical > 0 ? "red" : attention.length > 0 ? "amber" : "green";
  const title =
    attention.length === 0
      ? "All the checks Adaetum can see are passing"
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
            {attention.length === 0 ? "This does not prove your data can be restored." : "Most important first. Select an item to see the details."}
          </Text>
          <Text size="2" color="gray">Last checked {formatAgo(checkedAt, new Date())}</Text>
        </Flex>
      </Flex>
      {attention.length >= 2 && (
        <Box p="3">
          <CopyMessageButton items={attention} checkedAt={checkedAt} pageUrl={window.location.href} all />
        </Box>
      )}
      {attention.map((item) => (
        <div key={item.id} className="attention-item">
          <a className="attention-row" href={hrefFor(item.to)}>
            <Box style={{ color: `var(--${item.severity === "critical" ? "red" : "amber"}-11)`, paddingTop: 2, display: "flex" }}>
              {item.severity === "critical" ? <CircleAlert size={18} aria-label="Problem" /> : <TriangleAlert size={18} aria-label="Warning" />}
            </Box>
            <Flex direction="column" style={{ flex: 1, minWidth: 0 }}>
              <Text size="2" weight="medium">{item.title}</Text>
              {item.means && <Text size="2" color="gray"><Text weight="medium">What it means:</Text> {item.means}</Text>}
              {item.affected && <Text size="2" color="gray"><Text weight="medium">What may be affected:</Text> {item.affected}</Text>}
              {item.next && <Text size="2" color="gray"><Text weight="medium">What to do next:</Text> {item.next}</Text>}
            </Flex>
            <ChevronRight size={16} color="var(--gray-9)" aria-hidden style={{ marginTop: 3 }} />
          </a>
          {/* The hand-off from "I see a problem" to "help me fix it": pressing opens the
              assistant with the problem already asked. Reading is automatic; any change
              it proposes still waits for the person's approval in the drawer. */}
          <Button variant="soft" size="1" className="attention-fix" onClick={() => assistant.ask(askAboutProblem(item))} aria-label={`Fix with the assistant: ${item.title}`}>
            <MessageCircle size={14} aria-hidden /> Fix with assistant
          </Button>
          <CopyMessageButton items={item} checkedAt={checkedAt} pageUrl={window.location.href} />
        </div>
      ))}
    </Card>
  );
}

function HostClusterNotice() {
  return (
    <Card size="2">
      <Heading size="3" as="h2" mb="2">This server is up, but the cluster is not reachable from here</Heading>
      <Text size="2" as="p" mb="2">
        The cluster may be stopped, still starting, or disconnected from this server. This page can only show
        this server's status while that link is down.
      </Text>
      <Text size="2" as="p">
        Check whether the cluster machine is running and connected to the network, or ask your administrator.
        For supported recovery tasks, open <Link href="#/automation">Automation → Run a task</Link>.
        See the <Link href="https://github.com/Adaetum/Adaetum/blob/main/adaetum/agent/docs/recovery-login.md" target="_blank" rel="noreferrer noopener">recovery guide</Link> for the documented host recovery path.
      </Text>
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
        <Heading size="4" as="h2">Server use</Heading>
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
        <Heading size="4" as="h2">Machines</Heading>
        {report.rke2.version && <Text size="2" color="gray" title="Cluster software version">Server system version {report.rke2.version}</Text>}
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
