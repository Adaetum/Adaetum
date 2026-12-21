import { Card, Flex, Heading, Switch, Text } from "@radix-ui/themes";
import { useState } from "react";
import { StatusBadge } from "../../components/StatusBadge";
import { AuthRequiredError } from "../../lib/auth";
import { Lever, setLever } from "../../lib/securityApi";
import { Login } from "../Login";
import { FailureCallout } from "./FailureCallout";
import { LeverNotes } from "./LeverNotes";
import { TurnOnDialog } from "./TurnOnDialog";

type Tone = "amber" | "gray" | "green";

function leverState(lever: Lever): { label: string; tone: Tone } {
  if (lever.enabled) return { label: "On", tone: "amber" };
  if (!lever.available) return { label: "Unavailable", tone: "gray" };
  return { label: "Off", tone: "green" };
}

// useTurnOff owns turning a lever off, which needs no confirmation: a busy flag, the
// failure to show, and whether the agent asked for a sign-in instead.
function useTurnOff(lever: Lever, onChanged: () => void) {
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const [needsSignIn, setNeedsSignIn] = useState(false);

  const turnOff = async () => {
    setBusy(true);
    setFailure(null);
    try {
      await setLever(lever.key, false, 0, "");
      onChanged();
    } catch (err) {
      if (err instanceof AuthRequiredError) setNeedsSignIn(true);
      else setFailure(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return { busy, failure, needsSignIn, setNeedsSignIn, turnOff };
}

export function LeverCard({ lever, now, onChanged }: { lever: Lever; now: Date; onChanged: () => void }) {
  const [asking, setAsking] = useState(false);
  const { busy, failure, needsSignIn, setNeedsSignIn, turnOff } = useTurnOff(lever, onChanged);

  const state = leverState(lever);
  const canSwitch = lever.toggleable && (lever.available || lever.enabled);
  return (
    <Card size="2">
      <Flex direction="column" gap="3">
        <Flex justify="between" align="start" gap="3" wrap="wrap">
          <Flex direction="column" gap="1" style={{ maxWidth: "42rem" }}>
            <Flex align="center" gap="2" wrap="wrap">
              <Heading size="3" as="h2">{lever.title}</Heading>
              <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
              {lever.risk === "highest" && <StatusBadge tone="red">Highest risk</StatusBadge>}
            </Flex>
            <Text size="2" color="gray">{lever.description}</Text>
          </Flex>
          {canSwitch && (
            <Switch
              size="3"
              checked={lever.enabled}
              disabled={busy}
              aria-label={`${lever.title}: ${lever.enabled ? "on" : "off"}`}
              onCheckedChange={(on) => (on ? setAsking(true) : turnOff())}
            />
          )}
        </Flex>

        <LeverNotes lever={lever} now={now} />
        {failure && <FailureCallout>{failure}</FailureCallout>}
        {needsSignIn && <Login rejected={false} onSignedIn={() => { setNeedsSignIn(false); onChanged(); }} />}
      </Flex>

      <TurnOnDialog lever={lever} open={asking} onClose={() => setAsking(false)} onDone={() => { setAsking(false); onChanged(); }} />
    </Card>
  );
}
