import { Callout, Flex, Text } from "@radix-ui/themes";
import { CircleAlert, ShieldCheck } from "lucide-react";
import { plural } from "../../lib/format";
import type { Lever } from "../../lib/securityApi";
import { LeverCard } from "./LeverCard";

function Summary({ onCount }: { onCount: number }) {
  if (onCount === 0) {
    return (
      <Callout.Root color="green" highContrast role="status">
        <Callout.Icon><ShieldCheck size={16} /></Callout.Icon>
        <Callout.Text>Every powerful action is off.</Callout.Text>
      </Callout.Root>
    );
  }
  return (
    <Callout.Root color="amber" highContrast role="status">
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>
        {plural(onCount, "powerful action")} {onCount === 1 ? "is" : "are"} on. Turn {onCount === 1 ? "it" : "them"} off when you are done.
      </Callout.Text>
    </Callout.Root>
  );
}

// The loaded page: whether anything is on, then one card per lever.
export function SecurityLevers({ levers, now, onChanged }: { levers: Lever[]; now: Date; onChanged: () => void }) {
  const onCount = levers.filter((lever) => lever.enabled).length;
  return (
    <Flex direction="column" gap="5">
      <Summary onCount={onCount} />
      <Text size="2" color="gray">
        Changes apply to every server at once and take effect immediately. Every change is recorded with when it was made.
      </Text>
      {levers.map((lever) => (
        <LeverCard key={lever.key} lever={lever} now={now} onChanged={onChanged} />
      ))}
    </Flex>
  );
}
