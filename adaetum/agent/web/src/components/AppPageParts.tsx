import { Button, Flex, Text } from "@radix-ui/themes";
import { ExternalLink } from "lucide-react";
import { Report } from "../api";
import { AppCard, cardKey } from "../lib/apps";
import { appHref } from "../lib/appTabs";
import { hrefFor } from "../app/routes";
import { AppLogo } from "./AppLogo";

// Small pieces shared by the app page's tabs.

export function ToolLink({ href, children }: { href: string; children: string }) {
  return <Button asChild size="1" variant="ghost"><a href={href} target="_blank" rel="noreferrer noopener"><ExternalLink size={12} aria-hidden /> {children}</a></Button>;
}

export function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Flex direction="column" gap="2">
      <Text size="2" weight="bold">{title}</Text>
      {children}
    </Flex>
  );
}

// Recent warnings about this app's pieces, newest first.
export function Events({ card, report }: { card: AppCard; report: Report }) {
  const names = [...card.components.map((component) => component.name), ...card.instances.map((pod) => pod.name)];
  const events = (report.rke2.events ?? []).filter((event) => event.namespace === card.namespace && names.some((name) => event.object.endsWith(`/${name}`) || event.object.includes(`/${name}-`))).slice(0, 8);
  return (
    <Section title="Recent warnings">
      {events.length === 0 ? (
        <Text size="2" color="gray">None.</Text>
      ) : (
        <ul style={{ margin: 0, paddingLeft: "1.1rem" }}>
          {events.map((event) => {
            const objectName = event.object.split("/")[1];
            const pod = card.instances.find((item) => objectName === item.name || objectName.startsWith(`${item.name}-`));
            const container = pod?.containers?.[0] ?? pod?.initContainers?.[0];
            const logsHref = hrefFor({ path: "workloads", params: { app: cardKey(card), tab: "details", pod: pod?.name ?? "", container: container?.name ?? "" } });
            return <li key={`${event.object}/${event.reason}/${event.lastSeen}`}><Text size="1"><b>{event.reason}</b> on {objectName}: {event.message}</Text>{pod && <Text size="1"> · <a href={logsHref}>View logs</a></Text>}</li>;
          })}
        </ul>
      )}
    </Section>
  );
}

export function AppLine({ card, via }: { card: AppCard; via: string }) {
  return (
    <Flex gap="2" align="center">
      <AppLogo source={{ name: card.name, chart: card.chart, repo: card.chartRepo, parts: card.parts }} label={card.name} size={20} />
      <a href={appHref(card, "trace")}><Text size="2">{card.name}</Text></a>
      <Text size="1" color="gray">through {via}</Text>
    </Flex>
  );
}
