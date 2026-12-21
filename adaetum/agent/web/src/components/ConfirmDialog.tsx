import { AlertDialog, Button, Flex, Text } from "@radix-ui/themes";
import { useState } from "react";

export function ConfirmDialog({ open, onOpenChange, title, description, confirmLabel, tone = "normal", busy = false, onConfirm }: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  confirmLabel: string;
  tone?: "danger" | "normal";
  busy?: boolean;
  onConfirm: () => Promise<void>;
}) {
  const [running, setRunning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function confirm() {
    setRunning(true);
    setError(null);
    try {
      await onConfirm();
      onOpenChange(false);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    } finally {
      setRunning(false);
    }
  }
  const locked = busy || running;
  return (
    <AlertDialog.Root open={open} onOpenChange={(next) => { if (!locked) { if (!next) setError(null); onOpenChange(next); } }}>
      <AlertDialog.Content maxWidth="440px">
        <AlertDialog.Title>{title}</AlertDialog.Title>
        <AlertDialog.Description size="2">{description}</AlertDialog.Description>
        {error && <Text as="div" size="2" color="red" role="alert" mt="3">{error}</Text>}
        <Flex gap="3" justify="end" mt="4">
          <AlertDialog.Cancel>
            <Button variant="soft" color="gray" disabled={locked}>Cancel</Button>
          </AlertDialog.Cancel>
          <Button color={tone === "danger" ? "red" : undefined} loading={locked} onClick={() => void confirm()}>{confirmLabel}</Button>
        </Flex>
      </AlertDialog.Content>
    </AlertDialog.Root>
  );
}
