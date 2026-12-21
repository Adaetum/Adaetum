import { ReactNode } from "react";
import { AlertDialog, Button, Callout, Checkbox, Flex, Heading, Text } from "@radix-ui/themes";
import { CircleAlert, CircleCheck, CircleDashed, CircleX, LoaderCircle, RotateCw, Square } from "lucide-react";
import { formatAgo, formatDuration } from "../../lib/format";
import {
  describeRecord,
  ProcedureInfo,
  RUN_STATE,
  RunSnapshot,
  stepsDone,
  stepDisplay,
  stepNote,
  stopReason,
  StepStatus,
  useRunDetail,
} from "../../lib/runsApi";
import { Advanced, AdvancedBlock } from "../Advanced";
import { SizingTable } from "../SizingTable";
import { StatusBadge } from "../StatusBadge";

// Pieces of RunDetailPanel. The panel owns the state and the actions; these only draw.

function StepIcon({ state, tone }: { state: StepStatus["state"]; tone: string }) {
  switch (state) {
    case "done":
      return <CircleCheck size={16} color="var(--green-11)" aria-hidden />;
    case "failed":
      // Stopped for a decision (amber) looks different from broken (red).
      return tone === "amber" ? <CircleAlert size={16} color="var(--amber-11)" aria-hidden /> : <CircleX size={16} color="var(--red-11)" aria-hidden />;
    case "applying":
    case "waiting":
      return <LoaderCircle size={16} color="var(--blue-11)" className="spin" aria-hidden />;
    default:
      return <CircleDashed size={16} color="var(--gray-9)" aria-hidden />;
  }
}

const REASON_TONE: Partial<Record<RunSnapshot["state"], "amber" | "gray">> = {
  "needs-human": "amber",
  cancelled: "gray",
};

// Runs that stopped short can be started again; a running one can only be stopped.
const RETRYABLE = new Set<RunSnapshot["state"]>(["failed", "needs-human", "cancelled"]);

export function ErrorCallout({ children }: { children: ReactNode }) {
  return (
    <Callout.Root color="red" role="alert">
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>{children}</Callout.Text>
    </Callout.Root>
  );
}

interface RunHeaderProps {
  run: RunSnapshot;
  now: Date;
  busy: boolean;
  approving: boolean;
  onStop: () => void;
  onTryAgain: () => void;
  onClose: () => void;
}

export function RunHeader({ run, now, busy, approving, onStop, onTryAgain, onClose }: RunHeaderProps) {
  const state = RUN_STATE[run.state];
  const elapsed = (run.finished ? new Date(run.finished) : now).getTime() - new Date(run.started).getTime();
  return (
    <Flex justify="between" align="start" gap="3" wrap="wrap">
      <Flex direction="column" gap="1">
        <Heading size="3" as="h3">{run.procedure}</Heading>
        <Text size="2" color="gray">
          Started {formatAgo(run.started, now)}{run.startedBy ? ` by ${run.startedBy}` : ""} ·{" "}
          {run.state === "running" ? "running for" : "took"} {formatDuration(Math.max(0, elapsed / 1000))} ·{" "}
          {stepsDone(run)} of {run.steps.length} steps done{run.attempt > 1 ? ` · attempt ${run.attempt}` : ""}
        </Text>
      </Flex>
      <Flex align="center" gap="2">
        <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
        {run.state === "running" && (
          <Button size="1" variant="soft" color="gray" disabled={busy} onClick={onStop}>
            <Square size={12} aria-hidden /> Stop
          </Button>
        )}
        {RETRYABLE.has(run.state) && (
          <Button size="1" disabled={busy} onClick={onTryAgain}>
            <RotateCw size={12} aria-hidden /> {approving ? "Approve and try again" : "Try again"}
          </Button>
        )}
        <Button size="1" variant="ghost" color="gray" onClick={onClose}>Close</Button>
      </Flex>
    </Flex>
  );
}

export function StopReason({ run }: { run: RunSnapshot }) {
  const reason = stopReason(run);
  if (!reason) return null;
  return (
    <Callout.Root color={REASON_TONE[run.state] ?? "red"} role={run.state === "failed" ? "alert" : "status"}>
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>
        {reason}
        {run.state === "failed" && (
          <Text as="div" size="1" mt="1">Trying again starts from the top, and anything already done is left alone.</Text>
        )}
      </Callout.Text>
    </Callout.Root>
  );
}

interface ApprovalChoicesProps {
  waitingOn: ProcedureInfo["steps"];
  chosen: Set<string>;
  onToggle: (name: string, on: boolean) => void;
}

export function ApprovalChoices({ waitingOn, chosen, onToggle }: ApprovalChoicesProps) {
  return (
    <fieldset style={{ border: "none", padding: 0, margin: 0 }}>
      <legend style={{ marginBottom: "var(--space-1)" }}><Text size="2" weight="medium">This run is waiting for your approval to:</Text></legend>
      <Flex direction="column" gap="1">
        {waitingOn.map((step) => (
          <Text as="label" size="2" key={step.name}>
            <Flex align="center" gap="2">
              <Checkbox checked={chosen.has(step.name)} onCheckedChange={(on) => onToggle(step.name, on === true)} />
              Allow “{step.name}” (can't be undone)
            </Flex>
          </Text>
        ))}
      </Flex>
    </fieldset>
  );
}

export function StepList({ run, kindOf }: { run: RunSnapshot; kindOf: (step: string) => string | undefined }) {
  return (
    <ol style={{ listStyle: "none", margin: 0, padding: 0 }} aria-label="Steps">
      {run.steps.map((step) => {
        const status = stepDisplay(step);
        const note = stepNote(step);
        return (
          <li key={step.name} style={{ padding: "6px 0", borderTop: "1px solid var(--gray-a4)" }}>
            <Flex align="start" gap="2">
              <span style={{ paddingTop: 2 }}><StepIcon state={step.state} tone={status.tone} /></span>
              <Flex direction="column" gap="1" style={{ minWidth: 0 }}>
                <Flex align="center" gap="2" wrap="wrap">
                  <Text size="2" weight="medium">{step.name}</Text>
                  <StatusBadge tone={status.tone}>{status.label}</StatusBadge>
                  {kindOf(step.name) === "destructive" && <StatusBadge tone="amber">Can't be undone</StatusBadge>}
                  {step.attempts > 1 && <Text size="1" color="gray">tried {step.attempts} times</Text>}
                </Flex>
                {note && <Text size="1" color="gray">{note}</Text>}
              </Flex>
            </Flex>
          </li>
        );
      })}
    </ol>
  );
}

export function RunJournal({ events }: { events: ReturnType<typeof useRunDetail>["events"] }) {
  return (
    <Advanced label="Everything that happened">
      <AdvancedBlock title="Journal" note="Each line is a record the agent wrote before it did the thing, oldest first. It is kept on the host and survives restarts.">
        <SizingTable columns={["When", "What"]}>
          {/* The journal is append-only, so the index is a stable key. */}
          {events.map((rec, index) => (
            <tr key={index}>
              <td style={{ whiteSpace: "nowrap" }}>{new Date(rec.at).toLocaleTimeString()}</td>
              <td>{describeRecord(rec)}</td>
            </tr>
          ))}
        </SizingTable>
      </AdvancedBlock>
    </Advanced>
  );
}

interface ApproveDialogProps {
  open: boolean;
  steps: string[];
  busy: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: () => void;
}

export function ApproveDialog({ open, steps, busy, onOpenChange, onConfirm }: ApproveDialogProps) {
  return (
    <AlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <AlertDialog.Content maxWidth="440px">
        <AlertDialog.Title>Allow steps that can't be undone?</AlertDialog.Title>
        <AlertDialog.Description size="2">
          This run will be allowed to do: {steps.map((step) => `“${step}”`).join(", ")}. This is recorded under your name.
        </AlertDialog.Description>
        <Flex gap="3" justify="end" mt="4">
          <AlertDialog.Cancel><Button variant="soft" color="gray">Cancel</Button></AlertDialog.Cancel>
          <Button color="red" loading={busy} onClick={onConfirm}>Approve and try again</Button>
        </Flex>
      </AlertDialog.Content>
    </AlertDialog.Root>
  );
}
