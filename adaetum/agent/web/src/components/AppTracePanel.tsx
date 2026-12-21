import { Card, Flex, Text } from "@radix-ui/themes";
import { AppCard, cardKey } from "../lib/apps";
import { appHref } from "../lib/appTabs";
import { formatBytes } from "../lib/format";
import { Trace } from "../lib/trace";
import { instanceState } from "../lib/vocabulary";
import { AppLine, Section } from "./AppPageParts";

// How the app is wired: the path a request takes in (address, service, copies, volumes),
// and the other apps it is connected to. The connections come from names found in the
// pods' own settings, so they are hints; a connection made through a mounted file or a
// secret can't be seen from here.
export function TracePanel({ card, trace }: { card: AppCard; trace: Trace }) {
  return (
    <Flex direction="column" gap="5">
      <TraceFlow trace={trace} />
      <UsesSection trace={trace} />

      <Section title="Other apps that use it">
        {trace.usedBy.length === 0 ? <Text size="2" color="gray">No other app names it in its settings.</Text> : (
          <Flex direction="column" gap="1">{trace.usedBy.map((link) => <AppLine key={`${link.app.namespace}/${link.app.name}`} card={link.app} via={link.via} />)}</Flex>
        )}
      </Section>

      <Section title="Delivered and run with">
        <Flex direction="column" gap="1">
          <Text size="2">
            {trace.nodes.length === 0 ? "Not running on any server." : `Runs on ${trace.nodes.join(", ")}.`}
          </Text>
          {card.deployments.length > 0 && <Text size="2">Delivered by {card.deployments.map((deployment) => deployment.name).join(", ")}.</Text>}
          {trace.deliveredWith.length > 0 ? (
            <Flex gap="2" wrap="wrap" align="center">
              <Text size="2">Delivered together with</Text>
              {trace.deliveredWith.slice(0, 6).map((other) => <a key={cardKey(other)} href={appHref(other, "trace")}><Text size="2">{other.name}</Text></a>)}
              {trace.deliveredWith.length > 6 && <Text size="2" color="gray">and {trace.deliveredWith.length - 6} more</Text>}
            </Flex>
          ) : null}
        </Flex>
      </Section>
    </Flex>
  );
}

function addressNote(address: Trace["addresses"][number]) {
  const prefix = address.tailnet ? "tailnet only · " : address.secure ? "secure · " : "";
  return `${prefix}to ${address.service}`;
}

function serviceNote(service: Trace["services"][number]) {
  const behind = service.copies === 0 ? "nothing behind it" : `${service.copies} ${service.copies === 1 ? "copy" : "copies"}`;
  return `${service.ports.join(", ") || "no ports"} · ${behind}`;
}

function volumeNote(volume: Trace["volumes"][number]) {
  const size = volume.capacityBytes ? formatBytes(volume.capacityBytes) : volume.capacity ?? "?";
  return `${size}${volume.storageClass ? ` · ${volume.storageClass}` : ""}`;
}

function TraceFlow({ trace }: { trace: Trace }) {
  const noCopies = trace.copies.length === 0;
  return (
    <div className="trace-flow">
      <TraceColumn title="1 · Reached at" empty="No web address points here.">
        {trace.addresses.map((address) => (
          <TraceItem key={`${address.host}${address.path}`} title={address.host + (address.path !== "/" ? address.path : "")} note={addressNote(address)} />
        ))}
      </TraceColumn>
      <TraceColumn title="2 · Services" empty="No service sends traffic here.">
        {trace.services.map((service) => (
          <TraceItem key={service.name} title={service.name} note={serviceNote(service)} tone={service.copies === 0 ? "red" : undefined} />
        ))}
      </TraceColumn>
      <TraceColumn title="3 · Running as" empty={noCopies ? "Nothing is running." : ""}>
        {trace.copies.map((pod) => {
          const state = instanceState(pod);
          return <TraceItem key={pod.name} title={pod.name} note={`${pod.node || "no server"} · ${state.label}`} tone={state.tone === "red" ? "red" : undefined} />;
        })}
      </TraceColumn>
      <TraceColumn title="4 · Stored on" empty="No volumes.">
        {trace.volumes.map((volume) => (
          <TraceItem key={volume.name} title={volume.name} note={volumeNote(volume)} />
        ))}
      </TraceColumn>
    </div>
  );
}

function UsesSection({ trace }: { trace: Trace }) {
  return (
    <Section title="Other apps it is set up to use">
      {trace.uses.length === 0 && trace.usesOther.length === 0 ? <Text size="2" color="gray">None found in its settings.</Text> : (
        <Flex direction="column" gap="1">
          {trace.uses.map((link) => <AppLine key={`${link.app.namespace}/${link.app.name}/${link.via}`} card={link.app} via={link.via} />)}
          {trace.usesOther.length > 0 && <Text size="1" color="gray">Also platform services: {trace.usesOther.join(", ")}.</Text>}
        </Flex>
      )}
      <Text size="1" color="gray">Found by reading names in the settings the app was started with. Connections made through a config file or secret aren't visible.</Text>
    </Section>
  );
}

function TraceColumn({ title, empty, children }: { title: string; empty: string; children: React.ReactNode }) {
  const hasItems = Array.isArray(children) ? children.length > 0 : Boolean(children);
  return (
    <Flex direction="column" gap="2" className="trace-col">
      <Text size="1" weight="bold" color="gray">{title}</Text>
      {hasItems ? children : <Text size="1" color="gray">{empty}</Text>}
    </Flex>
  );
}

function TraceItem({ title, note, tone }: { title: string; note: string; tone?: "red" }) {
  return (
    <Card size="1" className="trace-item">
      <Flex direction="column">
        <Text size="2" weight="medium" style={{ overflowWrap: "anywhere" }}>{title}</Text>
        <Text size="1" color={tone ?? "gray"}>{note}</Text>
      </Flex>
    </Card>
  );
}
