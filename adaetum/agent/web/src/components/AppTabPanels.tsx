import { Flex, Text } from "@radix-ui/themes";
import { Report } from "../api";
import { AppCard, cardKey } from "../lib/apps";
import { AppTab, appHref } from "../lib/appTabs";
import { useSeries } from "../lib/historyApi";
import { Sizing } from "../lib/sizing";
import { Trace } from "../lib/trace";
import { argoLink, longhornLink, toolHosts } from "../lib/toolLinks";
import { DeliveryPanel, PiecesPanel, ResourcesPanel, ScorePanel, StoragePanel } from "./AppDetail";
import { DeploymentsAdvanced, DetailsAdvanced, OverviewAdvanced, SizingAdvanced, StorageAdvanced, TraceAdvanced } from "./AppAdvanced";
import { AboutCard } from "./AboutCard";
import { Events, Section } from "./AppPageParts";
import { TracePanel } from "./AppTracePanel";
import { LogsPanel } from "./appdetail/LogsPanel";

// What every tab body is given; each one uses only the part it needs.
interface TabPanelProps {
  card: AppCard;
  report: Report;
  sizing: Sizing | null;
  series: ReturnType<typeof useSeries>;
  trace: Trace;
  hosts: ReturnType<typeof toolHosts>;
}

function OverviewTab({ card, sizing }: TabPanelProps) {
  return (
    <>
      <AboutCard card={card} />
      {sizing ? <ScorePanel sizing={sizing} /> : <Text size="2" color="gray">Nothing is running and nothing is stored, so there is nothing to grade.</Text>}
      <OverviewAdvanced card={card} />
    </>
  );
}

function ResourcesTab({ card, report, sizing, series }: TabPanelProps) {
  return (
    <>
      {sizing ? <ResourcesPanel sizing={sizing} series={series} /> : <Text size="2" color="gray">Nothing is running, so there is nothing to size.</Text>}
      <SizingAdvanced card={card} report={report} />
    </>
  );
}

function StorageTab({ card, sizing, series, hosts }: TabPanelProps) {
  const volumeLink = (name: string) => {
    const volume = card.volumes.find((item) => item.name === name);
    return volume ? longhornLink(hosts, volume) : undefined;
  };
  return (
    <>
      {sizing ? <StoragePanel card={card} sizing={sizing} series={series} linkFor={volumeLink} /> : <Text size="2" color="gray">This app stores nothing on a volume.</Text>}
      <StorageAdvanced card={card} />
    </>
  );
}

function TraceTab({ card, report, trace }: TabPanelProps) {
  return (
    <>
      <TracePanel card={card} trace={trace} />
      <TraceAdvanced card={card} report={report} trace={trace} />
    </>
  );
}

function DeploymentsTab({ card, trace, hosts }: TabPanelProps) {
  return (
    <>
      <Section title="How it is delivered"><DeliveryPanel card={card} linkFor={(deployment) => argoLink(hosts, deployment)} /></Section>
      {trace.deliveredWith.length > 0 && (
        <Section title="Delivered together with">
          <Flex gap="3" wrap="wrap">
            {trace.deliveredWith.map((other) => <a key={cardKey(other)} href={appHref(other, "deployments")}><Text size="2">{other.name}</Text></a>)}
          </Flex>
        </Section>
      )}
      <DeploymentsAdvanced card={card} />
    </>
  );
}

function DetailsTab({ card, report, selectedPod, selectedContainer }: TabPanelProps & { selectedPod?: string; selectedContainer?: string }) {
  return (
    <>
      <Section title="Its pieces"><PiecesPanel card={card} /></Section>
      <Section title="Logs"><LogsPanel pods={card.instances} selectedPod={selectedPod} selectedContainer={selectedContainer} /></Section>
      <Events card={card} report={report} />
      <DetailsAdvanced card={card} />
    </>
  );
}

const PANELS: Record<AppTab, (props: TabPanelProps) => React.ReactNode> = {
  overview: OverviewTab,
  resources: ResourcesTab,
  storage: StorageTab,
  trace: TraceTab,
  deployments: DeploymentsTab,
  details: DetailsTab,
};

export function AppTabPanel({ tab, ...props }: TabPanelProps & { tab: AppTab; selectedPod?: string; selectedContainer?: string }) {
  const Panel = PANELS[tab];
  return <Panel {...props} />;
}
