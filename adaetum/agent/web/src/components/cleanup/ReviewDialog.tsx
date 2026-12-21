import { Dialog } from "@radix-ui/themes";
import { useState } from "react";
import { ApiError, Capabilities, Level, startApply } from "../../lib/cleanupApi";
import { ReviewConfirmStep } from "./ReviewConfirmStep";
import { ReviewDoneStep } from "./ReviewDoneStep";
import { ReviewRunningStep } from "./ReviewRunningStep";
import { ReviewScopeStep } from "./ReviewScopeStep";
import { useToken } from "./shared";
import { useCleanupPlan } from "./useCleanupPlan";
import { useJobPolling } from "./useJobPolling";

type Step = "review" | "confirm" | "running" | "done";

interface ReviewDialogProps {
  open: boolean;
  onClose: () => void;
  capabilities: Capabilities;
  diskRatio: number;
  // Called after a run finishes so the page can reload its numbers.
  onFinished: () => void;
}

// Bounded, but not tightly: a server with a backlog needs a few runs, not dozens.
const DEFAULT_MAX = 100;

export function ReviewDialog({ open, onClose, capabilities, diskRatio, onFinished }: ReviewDialogProps) {
  // A run in progress cannot be dismissed; the body reports it through `onLockChange`.
  const [locked, setLocked] = useState(false);
  return (
    <Dialog.Root open={open} onOpenChange={(next) => !next && !locked && onClose()}>
      <Dialog.Content maxWidth="760px" aria-describedby={undefined}>
        <Dialog.Title>Free up space</Dialog.Title>
        {/* The body mounts when the dialog opens and unmounts when it closes, so
            every opening starts from a fresh review step. */}
        <ReviewDialogBody
          onClose={onClose}
          capabilities={capabilities}
          diskRatio={diskRatio}
          onFinished={onFinished}
          onLockChange={setLocked}
        />
      </Dialog.Content>
    </Dialog.Root>
  );
}

interface ReviewDialogBodyProps extends Omit<ReviewDialogProps, "open"> {
  onLockChange: (locked: boolean) => void;
}

function ReviewDialogBody({ onClose, capabilities, diskRatio, onFinished, onLockChange }: ReviewDialogBodyProps) {
  const [step, setStep] = useState<Step>("review");
  const [level, setLevel] = useState<Level>("aggressive");
  const [includeOrphans, setIncludeOrphans] = useState(false);
  const [extraRegistries, setExtraRegistries] = useState<string[]>([]);
  const [maxImages, setMaxImages] = useState(String(DEFAULT_MAX));

  const [dryRun, setDryRun] = useState(false);
  const [typedHost, setTypedHost] = useState("");
  const [token, setToken] = useToken();
  const [jobId, setJobId] = useState<string | null>(null);
  const [runError, setRunError] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);

  const { plan, planning, planError, knownBlocked } = useCleanupPlan({
    enabled: step === "review",
    level,
    includeOrphans,
    extraRegistries,
    defaultRegistries: capabilities.defaultRegistries,
  });

  const setStepLocked = (next: Step) => {
    setStep(next);
    onLockChange(next === "running");
  };

  const running = step === "running";
  const { job, pollError } = useJobPolling(running ? jobId : null, () => {
    setStepLocked("done");
    onFinished();
  });

  const limit = Math.max(1, Math.min(200, Number.parseInt(maxImages, 10) || DEFAULT_MAX));
  const batch = (plan?.items ?? []).slice(0, limit);
  const batchBytes = batch.reduce((total, item) => total + item.compressedBytes, 0);

  const begin = async () => {
    if (!plan) return;
    setStarting(true);
    setRunError(null);
    try {
      const started = await startApply(plan.id, limit, dryRun, token);
      setJobId(started.jobId);
      setStepLocked("running");
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) setToken("");
      setRunError(error instanceof Error ? error.message : String(error));
    } finally {
      setStarting(false);
    }
  };

  const toggleRegistry = (registry: string, allowed: boolean) =>
    setExtraRegistries((current) => (allowed ? [...current, registry] : current.filter((value) => value !== registry)));

  return (
    <>
      {step === "review" && (
        <ReviewScopeStep
          capabilities={capabilities}
          diskRatio={diskRatio}
          level={level}
          onLevelChange={setLevel}
          includeOrphans={includeOrphans}
          onIncludeOrphansChange={setIncludeOrphans}
          extraRegistries={extraRegistries}
          onToggleRegistry={toggleRegistry}
          knownBlocked={knownBlocked}
          plan={plan}
          planning={planning}
          planError={planError}
          maxImages={maxImages}
          onMaxImagesChange={setMaxImages}
          limit={limit}
          batchCount={batch.length}
          onClose={onClose}
          onContinue={(asDryRun) => {
            setDryRun(asDryRun);
            setStep("confirm");
          }}
        />
      )}
      {step === "confirm" && (
        <ReviewConfirmStep
          capabilities={capabilities}
          diskRatio={diskRatio}
          level={level}
          dryRun={dryRun}
          batchCount={batch.length}
          batchBytes={batchBytes}
          typedHost={typedHost}
          onTypedHostChange={setTypedHost}
          token={token}
          onTokenChange={setToken}
          runError={runError}
          starting={starting}
          onBack={() => setStep("review")}
          onBegin={begin}
        />
      )}
      {step === "running" && <ReviewRunningStep job={job} dryRun={dryRun} batchCount={batch.length} token={token} runError={pollError ?? runError} />}
      {step === "done" && <ReviewDoneStep job={job} dryRun={dryRun} diskRatio={diskRatio} onClose={onClose} />}
    </>
  );
}
