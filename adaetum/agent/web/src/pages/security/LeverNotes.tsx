import { Text } from "@radix-ui/themes";
import { formatAgo } from "../../lib/format";
import type { Lever } from "../../lib/securityApi";

// The lines under a lever's title: when it turns itself off, why it is off, whether it
// can be changed here, and who last changed it.
export function LeverNotes({ lever, now }: { lever: Lever; now: Date }) {
  return (
    <>
      {lever.enabled && lever.until && (
        <Text size="2">Turns off by itself at {new Date(lever.until).toLocaleString()}.</Text>
      )}
      {!lever.enabled && lever.reason && <Text size="2" color="gray">{lever.reason}</Text>}
      {!lever.toggleable && (
        <Text size="1" color="gray">This agent's setting is fixed when it starts, so it can't be changed from here.</Text>
      )}
      {lever.changedAt && (
        <Text size="1" color="gray">Last changed {formatAgo(lever.changedAt, now)} by {lever.changedBy || "someone"}.</Text>
      )}
    </>
  );
}
