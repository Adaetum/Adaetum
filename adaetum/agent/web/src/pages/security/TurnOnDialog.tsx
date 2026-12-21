import { Button, Code, Dialog, Flex, Select, Text, TextField } from "@radix-ui/themes";
import { FormEvent, useId, useState } from "react";
import { AuthRequiredError } from "../../lib/auth";
import { Lever, setLever } from "../../lib/securityApi";
import { FailureCallout } from "./FailureCallout";

const DURATIONS = [
  { value: "60", label: "1 hour, then turn off by itself" },
  { value: "240", label: "4 hours, then turn off by itself" },
  { value: "1440", label: "24 hours, then turn off by itself" },
  { value: "0", label: "Until I turn it off" },
];

const WORST_CASE: Record<string, string> = {
  ansible_launcher: "A task could make a targeted server unavailable or leave it misconfigured.",
  host_ssh: "A direct command could make a server unusable or damage its data.",
};

// TurnOnDialog is the deliberate part: a time limit, and typing the setting's name.
// The agent checks the same confirmation, so a script cannot skip it.
export function TurnOnDialog({ lever, open, onClose, onDone }: { lever: Lever; open: boolean; onClose: () => void; onDone: () => void }) {
  const [duration, setDuration] = useState("60");
  const [confirm, setConfirm] = useState("");
  const confirmId = useId();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure(null);
    try {
      await setLever(lever.key, true, Number(duration), confirm);
      setConfirm("");
      onDone();
    } catch (err) {
      setFailure(failureMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={(next) => { if (!next) { setConfirm(""); setFailure(null); onClose(); } }}>
      <Dialog.Content maxWidth="480px">
        <form onSubmit={submit}>
          <Dialog.Title>Turn on “{lever.title}”?</Dialog.Title>
          <Dialog.Description size="2" mb="3">
            {lever.description} Worst plausible consequence: {WORST_CASE[lever.key] ?? "The enabled action could disrupt a server or its services."}
            {" "}This switch applies to every server at once, immediately, and is recorded.
            It only enables the capability; it does not itself start a task or command.
          </Dialog.Description>
          <Flex direction="column" gap="3">
            <label>
              <Text as="div" size="2" weight="medium" mb="1">For how long</Text>
              <Select.Root value={duration} onValueChange={setDuration}>
                <Select.Trigger style={{ width: "100%" }} aria-label="For how long" />
                <Select.Content>
                  {DURATIONS.map((option) => <Select.Item key={option.value} value={option.value}>{option.label}</Select.Item>)}
                </Select.Content>
              </Select.Root>
            </label>
            <label htmlFor={confirmId}>
              <Text as="div" size="2" weight="medium" mb="1">
                To confirm, type <Code variant="ghost">{lever.key}</Code>
              </Text>
              <TextField.Root id={confirmId} value={confirm} onChange={(event) => setConfirm(event.target.value)} autoComplete="off" spellCheck={false} />
            </label>
            {failure && <FailureCallout>{failure}</FailureCallout>}
          </Flex>
          <Flex gap="3" mt="4" justify="end">
            <Button type="button" variant="soft" color="gray" onClick={onClose}>Cancel</Button>
            <Button type="submit" color="red" variant="soft" highContrast loading={busy} disabled={confirm !== lever.key}>Turn on</Button>
          </Flex>
        </form>
      </Dialog.Content>
    </Dialog.Root>
  );
}

function failureMessage(err: unknown): string {
  if (err instanceof AuthRequiredError) return "Sign in first.";
  return err instanceof Error ? err.message : String(err);
}
