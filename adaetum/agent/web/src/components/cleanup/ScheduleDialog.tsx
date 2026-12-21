import { Button, Callout, Dialog, Flex, Spinner } from "@radix-ui/themes";
import { CircleAlert, TriangleAlert } from "lucide-react";
import { useState } from "react";
import { ApiError, Capabilities, ScheduleView, saveSchedule } from "../../lib/cleanupApi";
import { CarefulOptions, ActionFields } from "./ScheduleActionFields";
import { DiskCondition } from "./ScheduleDiskCondition";
import { ScheduleSummary } from "./ScheduleSummary";
import { FrequencyField, WhenFields } from "./ScheduleTimingFields";
import { ReadOnlyNotice, TokenField, useToken } from "./shared";
import { useScheduleForm } from "./useScheduleForm";

interface ScheduleDialogProps {
  open: boolean;
  onClose: () => void;
  capabilities: Capabilities;
  view: ScheduleView | null;
  onSaved: () => void;
}

export function ScheduleDialog({ open, onClose, capabilities, view, onSaved }: ScheduleDialogProps) {
  // Nothing to edit until the saved schedule has loaded.
  if (!view) return null;
  return (
    <Dialog.Root open={open} onOpenChange={(next) => !next && onClose()}>
      <Dialog.Content maxWidth="640px" aria-describedby={undefined}>
        <Dialog.Title>Schedule a cleanup</Dialog.Title>
        {/* The body mounts when the dialog opens and unmounts when it closes, so
            the form starts from the saved schedule each time. */}
        <ScheduleDialogBody onClose={onClose} capabilities={capabilities} view={view} onSaved={onSaved} />
      </Dialog.Content>
    </Dialog.Root>
  );
}

interface ScheduleDialogBodyProps {
  onClose: () => void;
  capabilities: Capabilities;
  view: ScheduleView;
  onSaved: () => void;
}

function ScheduleDialogBody({ onClose, capabilities, view, onSaved }: ScheduleDialogBodyProps) {
  const form = useScheduleForm(view.state.schedule);
  const [token, setToken] = useToken();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const editable = capabilities.canApply && view.available;
  const { schedule } = form;

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      await saveSchedule(form.payload, token);
      onSaved();
      onClose();
    } catch (failure) {
      if (failure instanceof ApiError && failure.status === 401) setToken("");
      setError(failure instanceof Error ? failure.message : String(failure));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Flex direction="column" gap="4">
      {!editable && <ReadOnlyNotice capabilities={capabilities} />}

      <Callout.Root color="amber" size="1" highContrast>
        <Callout.Icon><TriangleAlert size={16} /></Callout.Icon>
        <Callout.Text>
          A schedule removes images with nobody watching. It uses the same safety checks as a manual cleanup, removes a limited number
          each time, and records every run in the audit log.
        </Callout.Text>
      </Callout.Root>

      <fieldset disabled={!editable} style={{ border: 0, padding: 0, margin: 0, minInlineSize: 0 }}>
        <Flex direction="column" gap="4">
          <FrequencyField form={form} />
          {schedule.frequency !== "off" && (
            <>
              <WhenFields form={form} />
              <DiskCondition form={form} />
              <ActionFields form={form} />
              {schedule.level === "careful" && <CarefulOptions form={form} capabilities={capabilities} />}
            </>
          )}
        </Flex>
      </fieldset>

      <ScheduleSummary payload={form.payload} view={view} />

      {editable && <TokenField token={token} onChange={setToken} />}

      {error && (
        <Callout.Root color="red" role="alert" highContrast>
          <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
          <Callout.Text>{error}</Callout.Text>
        </Callout.Root>
      )}

      <Flex justify="end" gap="2">
        <Button variant="soft" color="gray" onClick={onClose}>Close</Button>
        {editable && (
          <Button disabled={!form.formValid || !token || saving} onClick={save}>
            {saving ? <Spinner size="1" /> : null}
            Save schedule
          </Button>
        )}
      </Flex>
    </Flex>
  );
}
