import { Card, Flex, Heading, Link, Text } from "@radix-ui/themes";
import { ExternalLink } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { PageHeader } from "../components/PageHeader";
import { summarizeApps, summarizeAppCards } from "../lib/apps";
import { useBackups } from "../lib/backupsApi";
import { summarizeAttention } from "../lib/attention";
import { formatAgo, plural } from "../lib/format";
import { traceFor } from "../lib/trace";
import { CopyMessageButton } from "./overview/CopyMessageButton";

export function Home({ report }: { report: Report }) {
  const { state: backups } = useBackups();
  const attention = summarizeAttention(report, backups);
  const cards = summarizeAppCards(report.rke2.workloads ?? [], report.rke2.pods ?? [], report.rke2.argoApps ?? [], report.rke2.volumes ?? []);
  const apps = summarizeApps(report.rke2.workloads ?? [], report.rke2.pods ?? []);
  const addresses = report.rke2.ingresses ?? [];
  const checkedAt = report.collectedAt;
  let backupLine = "Backup status is not available right now.";
  if (backups?.summary === "off") backupLine = "Backups are not set up for stored data areas.";
  else if (backups) {
    const recent = backups.volumes.filter((volume) => volume.state === "protected").length;
    backupLine = backups.summary === "failing"
      ? "Backup storage cannot be reached, so new copies may not finish."
      : `Recent copies exist for ${recent} of ${backups.volumes.length} stored data areas. Restoring from them has not been tested.`;
  }

  return (
    <>
      <PageHeader title="Home" description="A quick picture of what Adaetum can check." />
      <Flex direction="column" gap="4" style={{ maxWidth: 760 }}>
        <Card size="3">
          <Heading size="5" as="h2">{attention.length ? "Needs help: checks Adaetum can see found something" : "All the checks Adaetum can see are passing"}</Heading>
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
            <Text size="2">{backupLine}</Text>
            <Link href={hrefFor({ path: "backups" })}>Open Backups</Link>
          </Flex>
        </Card>
        <Card size="3">
          <Heading size="4" as="h2" mb="2">Your apps</Heading>
          {cards.filter((card) => apps.some((app) => app.name === card.name)).map((card) => {
            const trace = traceFor(card, cards, report.rke2.kubeServices ?? [], addresses);
            const address = trace.addresses.find((item) => !item.tailnet)?.host;
            return address ? (
              <Flex key={card.name} justify="between" align="center" gap="3" py="1">
                <Text size="2">{card.name}</Text>
                <Link href={`https://${address}`} target="_blank" rel="noreferrer noopener">Open <ExternalLink size={12} aria-hidden /></Link>
              </Flex>
            ) : null;
          })}
          {cards.filter((card) => apps.some((app) => app.name === card.name) && traceFor(card, cards, report.rke2.kubeServices ?? [], addresses).addresses.some((item) => !item.tailnet)).length === 0 &&
            <Text size="2" color="gray">{plural(apps.length, "app")} have no web address to open.</Text>}
        </Card>
        <Link href={hrefFor({ path: "overview" })}>See the full Overview</Link>
      </Flex>
    </>
  );
}
