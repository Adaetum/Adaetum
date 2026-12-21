import { Text } from "@radix-ui/themes";
import { formatAgo } from "../../lib/format";
import type { Lever } from "../../lib/securityApi";

// The lines under a lever's title: when it turns itself off, why it is off, whether it
// can be changed here, and who last changed it.
export function LeverNotes({ lever, now }: { lever: Lever; now: Date }) {
  return (
    <>
      {lever.enabled && lever.until && (
        <Text size="2">
          Time remaining: {remaining(lever.until, now)}. Expires at {new Date(lever.until).toLocaleString()}.
          No message is sent when it expires.
        </Text>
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

function remaining(until: string, now: Date): string {
  const milliseconds = new Date(until).getTime() - now.getTime();
  if (milliseconds <= 0) return "expired";
  const minutes = Math.ceil(milliseconds / 60_000);
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor((minutes % 1440) / 60);
  const rest = minutes % 60;
  return [days ? `${days}d` : "", hours ? `${hours}h` : "", rest ? `${rest}m` : ""].filter(Boolean).join(" ");
}
