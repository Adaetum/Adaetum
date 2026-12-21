import { Button, Callout, Flex, Text } from "@radix-ui/themes";
import { CircleAlert, CircleCheck } from "lucide-react";
import { Job } from "../../lib/cleanupApi";
import { formatBytes, plural } from "../../lib/format";

interface ReviewDoneStepProps {
  job: Job | null;
  dryRun: boolean;
  diskRatio: number;
  onClose: () => void;
}

function outcomeText(job: Job | null, dryRun: boolean, diskRatio: number): string {
  const outcome = job?.outcome;
  if (job?.state === "failed") return `The cleanup could not run: ${job.error}`;
  if (!outcome) return "Finished.";
  if (dryRun) {
    return `Checked ${plural(outcome.removed + outcome.skipped + outcome.failed, "image")}. ${plural(outcome.removed, "image")} would be removed. Nothing was deleted.`;
  }
  return `Removed ${plural(outcome.removed, "image")}, about ${formatBytes(Math.round(outcome.removedCompressedBytes * diskRatio))} of disk. ${outcome.skipped} skipped, ${outcome.failed} failed.`;
}

// Last step: what the run did.
export function ReviewDoneStep({ job, dryRun, diskRatio, onClose }: ReviewDoneStepProps) {
  const outcome = job?.outcome;
  const problem = job?.state === "failed" || (outcome?.failed ?? 0) > 0;
  return (
    <Flex direction="column" gap="4">
      <Callout.Root color={problem ? "red" : "green"} role="status" highContrast>
        <Callout.Icon>{problem ? <CircleAlert size={16} /> : <CircleCheck size={16} />}</Callout.Icon>
        <Callout.Text>{outcomeText(job, dryRun, diskRatio)}</Callout.Text>
      </Callout.Root>
      {outcome?.stopped && <Text size="2" color="gray">It stopped early: {outcome.stopped}.</Text>}
      {!dryRun && outcome && outcome.removed > 0 && (
        <Text size="2" color="gray">The disk keeps freeing for a few minutes while the runtime collects the layers, so the Storage numbers may lag.</Text>
      )}
      <Flex justify="end"><Button onClick={onClose}>Done</Button></Flex>
    </Flex>
  );
}
