import { Badge, Button, Callout, Flex, Heading, Tabs, Text } from "@radix-ui/themes";
import { ArrowLeft, ExternalLink, MessageCircle } from "lucide-react";
import { Report } from "../api";
import { hrefFor } from "../app/routes";
import { AppCard } from "../lib/apps";
import { APP_TABS, AppTab } from "../lib/appTabs";
import { useSeries } from "../lib/historyApi";
import { Sizing } from "../lib/sizing";
import { traceFor } from "../lib/trace";
import { argoLink, rancherLink, toolHosts } from "../lib/toolLinks";
import { fixAsk } from "./appAsk";
import { AppLogo } from "./AppLogo";
import { AppTabPanel } from "./AppTabPanels";
import { ToolLink } from "./AppPageParts";
import { StatusBadge } from "./StatusBadge";
import { useAssistant, useAssistantPage } from "./assistant/AssistantProvider";

// One app, on its own page. Everything here is an overview: the deeper tools (Rancher,
// Longhorn, Argo CD) are linked, not rebuilt.
export function AppPage({ card, cards, report, sizing, tab, onTab, selectedPod, selectedContainer }: { card: AppCard; cards: AppCard[]; report: Report; sizing: Sizing | null; tab: AppTab; onTab: (tab: AppTab) => void; selectedPod?: string; selectedContainer?: string }) {
  useAssistantPage(`App page for "${card.name}" (namespace ${card.namespace}). ${card.healthy ? "It is running normally." : `Problem: ${card.problem}`}`);
  const series = useSeries(card.namespace);
  const hosts = toolHosts(report.rke2.ingresses ?? []);
  const trace = traceFor(card, cards, report.rke2.kubeServices ?? [], report.rke2.ingresses ?? []);
  const address = trace.addresses.find((item) => !item.tailnet);

  return (
    <>
      <Button asChild variant="ghost" color="gray" size="1" mb="3">
        <a href={hrefFor({ path: "workloads" })}><ArrowLeft size={14} aria-hidden /> All workloads</a>
      </Button>

      <AppHeader card={card} sizing={sizing} address={address?.host} />

      <Tabs.Root value={tab} onValueChange={(value) => onTab(value as AppTab)}>
        <Tabs.List>
          {APP_TABS.map((item) => <Tabs.Trigger key={item.id} value={item.id}>{item.label}</Tabs.Trigger>)}
        </Tabs.List>
        <Flex direction="column" gap="4" pt="4">
          <AppTabPanel tab={tab} card={card} report={report} sizing={sizing} series={series} trace={trace} hosts={hosts} selectedPod={selectedPod} selectedContainer={selectedContainer} />
        </Flex>
      </Tabs.Root>

      <OtherTools card={card} hosts={hosts} />
    </>
  );
}

function AppHeader({ card, sizing, address }: { card: AppCard; sizing: Sizing | null; address?: string }) {
  const assistant = useAssistant();
  return (
    <Flex gap="3" align="center" wrap="wrap" mb="4">
      <AppLogo source={{ name: card.name, chart: card.chart, repo: card.chartRepo, parts: card.parts }} label={card.name} size={56} />
      <Flex direction="column" style={{ minWidth: 0, flex: 1 }}>
        <Flex gap="2" align="center" wrap="wrap">
          <Heading size="6" as="h1">{card.name}</Heading>
          {card.system && <Badge variant="outline" color="gray">System</Badge>}
          <StatusBadge tone={card.healthy ? "green" : "red"}>{card.healthy ? "Running" : "Needs attention"}</StatusBadge>
        </Flex>
        <Text size="2" color={card.healthy ? "gray" : "red"}>{card.healthy ? "Running normally." : card.problem}</Text>
      </Flex>
      <Flex gap="2" wrap="wrap">
        {address && <Button asChild size="2" variant="soft"><a href={`https://${address}`} target="_blank" rel="noreferrer noopener"><ExternalLink size={14} aria-hidden /> Open {address}</a></Button>}
        {sizing && !sizing.calculating && sizing.points < 100 && (
          <Button size="2" onClick={() => assistant.ask(fixAsk(card, sizing))}><MessageCircle size={14} aria-hidden /> Fix with assistant</Button>
        )}
      </Flex>
    </Flex>
  );
}

function OtherTools({ card, hosts }: { card: AppCard; hosts: ReturnType<typeof toolHosts> }) {
  const rancher = rancherLink(hosts, card);
  const argo = card.deployments[0] && argoLink(hosts, card.deployments[0]);
  return (
    <Flex gap="3" wrap="wrap" mt="5" align="center">
      <Text size="1" color="gray">See it in another tool:</Text>
      {rancher ? <ToolLink href={rancher}>Show in Rancher</ToolLink> : <Text size="1" color="gray">Rancher has no web address in this cluster.</Text>}
      {argo && <ToolLink href={argo}>Show in Argo CD</ToolLink>}
      {card.volumes.length > 0 && (hosts.longhorn ? <Text size="1" color="gray">Longhorn links are on the Storage tab.</Text> : <Text size="1" color="gray">Longhorn has no web address in this cluster, so volumes can't be linked.</Text>)}
    </Flex>
  );
}

// Callout kept for a missing app so a stale link explains itself.
export function MissingApp({ id }: { id: string }) {
  return (
    <Callout.Root color="amber" role="status">
      <Callout.Text>
        No app called {id} is running. <a href={hrefFor({ path: "workloads" })}>Back to all workloads</a>
      </Callout.Text>
    </Callout.Root>
  );
}
