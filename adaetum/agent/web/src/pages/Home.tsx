import { Card, Flex, Heading, Link, Text } from "@radix-ui/themes";
import { ExternalLink } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { PageHeader } from "../components/PageHeader";
import { summarizeApps, summarizeAppCards } from "../lib/apps";
import { BackupsState, useBackups } from "../lib/backupsApi";
import { AttentionItem, summarizeAttention } from "../lib/attention";
import { formatAgo, plural } from "../lib/format";
import { traceFor } from "../lib/trace";
import { CopyMessageButton } from "./overview/CopyMessageButton";

// Words for the headline. It only claims what Adaetum can see, and says how many
// problems and warnings there are so the number matches the Overview.
function headline(attention: AttentionItem[]): string {
  if (attention.length === 0) return "All the checks Adaetum can see are passing";
  const critical = attention.filter((item) => item.severity === "critical").length;
  if (critical === 0) return `${plural(attention.length, "thing")} to keep an eye on`;
  const warnings = attention.length - critical;
  return `${plural(critical, "problem")}${warnings > 0 ? `, ${plural(warnings, "warning")}` : ""}`;
}

// One honest sentence about backups: a recent copy exists, and restoring is untested.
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
  const addresses = report.rke2.ingresses ?? [];
  // Work out each app's public address once; apps with none are counted, not listed.
  const openable = cards
    .filter((card) => apps.some((app) => app.name === card.name))
    .map((card) => ({ name: card.name, host: traceFor(card, cards, report.rke2.kubeServices ?? [], addresses).addresses.find((item) => !item.tailnet)?.host }))
    .filter((app): app is { name: string; host: string } => Boolean(app.host));
  return (
    <Card size="3">
      <Heading size="4" as="h2" mb="2">Your apps</Heading>
      {openable.map((app) => (
        <Flex key={app.name} justify="between" align="center" gap="3" py="1">
          <Text size="2">{app.name}</Text>
          <Link href={`https://${app.host}`} target="_blank" rel="noreferrer noopener">Open <ExternalLink size={12} aria-hidden /></Link>
        </Flex>
      ))}
      {openable.length === 0 && <Text size="2" color="gray">{plural(apps.length, "app")} have no web address to open.</Text>}
    </Card>
  );
}

export function Home({ report }: { report: Report }) {
  const { state: backups } = useBackups();
  const attention = summarizeAttention(report, backups);
  const checkedAt = report.collectedAt;

  return (
    <>
      <PageHeader title="Home" description="A quick picture of what Adaetum can check." />
      <Flex direction="column" gap="4" style={{ maxWidth: 760 }}>
        <Card size="3">
          <Heading size="5" as="h2">{headline(attention)}</Heading>
          <Text size="3">Last checked {formatAgo(checkedAt, new Date())}.</Text>
        </Card>
        {attention.length > 0 && (
          <Card size="3">
            <Heading size="4" as="h2" mb="2">Things to look at</Heading>
            <Flex direction="column" gap="3">
              {attention.map((item) => (
                <Flex key={item.id} direction="column" gap="1">
                  <Link href={hrefFor(item.to)}>{item.title}</Link>
                  {item.means && <Text size="2" color="gray">{item.means}</Text>}
                  <CopyMessageButton items={item} checkedAt={checkedAt} pageUrl={window.location.href} />
                </Flex>
              ))}
            </Flex>
          </Card>
        )}
        <Card size="3">
          <Flex direction="column" gap="2">
            <Heading size="4" as="h2">Backups</Heading>
            <Text size="2">{backupSentence(backups)}</Text>
            <Link href={hrefFor({ path: "backups" })}>Open Backups</Link>
          </Flex>
        </Card>
        <YourApps report={report} />
        <Link href={hrefFor({ path: "overview" })}>See the full Overview</Link>
      </Flex>
    </>
  );
}
