import { Card, Flex } from "@radix-ui/themes";
import { useState } from "react";
import { cancelRun, ProcedureInfo, retryRun, RunSnapshot, useRunDetail } from "../../lib/runsApi";
import { PendingCard } from "../PendingCard";
import { ApprovalChoices, ApproveDialog, ErrorCallout, RunHeader, RunJournal, StepList, StopReason } from "./RunDetailParts";

interface RunDetailPanelProps {
  id: string;
  procedures: ProcedureInfo[];
  now: Date;
  onClose: () => void;
  // Called after something changed the run, so the list refreshes at once.
  onChanged: () => void;
}

// RunDetailPanel is one run, live: where it is, what each step is doing and why, and
// the controls that make sense for its state. Retry is always safe because every step
// checks the real system first; the only thing that needs care is approving a step
// that can't be undone, which asks for confirmation naming it.
export function RunDetailPanel({ id, procedures, now, onClose, onChanged }: RunDetailPanelProps) {
  const [nudge, setNudge] = useState(0);
  const { detail, events, error } = useRunDetail(id, nudge);

  if (!detail) return <PendingCard error={error} waiting="Loading…" />;
  return <RunDetailView run={detail.run} procedures={procedures} events={events} error={error} now={now} onClose={onClose} onChanged={onChanged} onNudge={() => setNudge((n) => n + 1)} />;
}

interface RunDetailViewProps {
  run: RunSnapshot;
  procedures: ProcedureInfo[];
  events: ReturnType<typeof useRunDetail>["events"];
  error: string | null | undefined;
  now: Date;
  onClose: () => void;
  onChanged: () => void;
  // Ask the live feed to reload the run now.
  onNudge: () => void;
}

// The loaded run with its controls: what the operator has ticked for approval and
// whether a call is in flight.
function RunDetailView({ run, procedures, events, error, now, onClose, onChanged, onNudge }: RunDetailViewProps) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [approve, setApprove] = useState<string[]>([]);
  const [confirming, setConfirming] = useState(false);

  const info = procedures.find((p) => p.name === run.procedure);
  const needsApproval = run.state === "needs-human" && run.code === "approval";
  // Steps this run may not yet do. Approved ones are already allowed.
  const alreadyApproved = new Set(run.approved ?? []);
  const waitingOn = needsApproval ? (info?.steps ?? []).filter((s) => s.kind === "destructive" && !alreadyApproved.has(s.name)) : [];
  const waitingNames = new Set(waitingOn.map((s) => s.name));
  const chosen = approve.filter((name) => waitingNames.has(name));
  const chosenSet = new Set(chosen);

  const act = async (work: () => Promise<void>) => {
    setBusy(true);
    setProblem(null);
    try {
      await work();
      onNudge();
      onChanged();
    } catch (err) {
      setProblem(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
      setConfirming(false);
    }
  };

  const retry = () => act(async () => { await retryRun(run.id, chosen); setApprove([]); });
  const tryAgain = () => (chosen.length > 0 ? setConfirming(true) : void retry());
  const toggle = (name: string, on: boolean) => setApprove((current) => (on ? [...current, name] : current.filter((n) => n !== name)));

  return (
    <Card size="2">
      <Flex direction="column" gap="4">
        <RunHeader run={run} now={now} busy={busy} approving={chosen.length > 0} onStop={() => void act(() => cancelRun(run.id))} onTryAgain={tryAgain} onClose={onClose} />
        <StopReason run={run} />
        {waitingOn.length > 0 && <ApprovalChoices waitingOn={waitingOn} chosen={chosenSet} onToggle={toggle} />}
        {(problem || error) && <ErrorCallout>{problem ?? error}</ErrorCallout>}
        <StepList run={run} kindOf={(step) => info?.steps.find((s) => s.name === step)?.kind} />
        <RunJournal events={events} />
      </Flex>
      <ApproveDialog open={confirming} steps={chosen} busy={busy} onOpenChange={setConfirming} onConfirm={() => void retry()} />
    </Card>
  );
}
