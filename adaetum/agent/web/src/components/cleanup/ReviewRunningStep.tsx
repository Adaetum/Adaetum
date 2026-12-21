import { Button, Flex, Heading, Progress, Text } from "@radix-ui/themes";
import { AuditEntry, Job, cancelJob } from "../../lib/cleanupApi";

const PROGRESS_EVENTS = new Set(["removed", "would-remove", "skip", "fail"]);
const RECENT_LINES = 8;

function entryLine(entry: AuditEntry): string {
  const name = entry.names?.[0] ?? entry.image ?? "";
  switch (entry.event) {
    case "remove":
      return `Removing ${name}…`;
    case "removed":
      return `Removed ${name}`;
    case "would-remove":
      return `Would remove ${name}`;
    case "skip":
      return `Skipped ${name}: ${entry.reason}`;
    case "fail":
      return `Failed ${name}: ${entry.reason}`;
    default:
      return "";
  }
}

interface ReviewRunningStepProps {
  job: Job | null;
  dryRun: boolean;
  batchCount: number;
  token: string;
  runError: string | null;
}

// Third step: progress and the latest audit lines while the job runs.
export function ReviewRunningStep({ job, dryRun, batchCount, token, runError }: ReviewRunningStepProps) {
  const entries = job?.entries ?? [];
  const processed = entries.filter((entry) => PROGRESS_EVENTS.has(entry.event)).length;
  // The audit log only grows, so an entry's position in it identifies it for good.
  const recent = entries
    .map((entry, position) => ({ entry, position }))
    .filter(({ entry }) => entry.event !== "start" && entry.event !== "end")
    .slice(-RECENT_LINES)
    .reverse();

  return (
    <Flex direction="column" gap="4">
      <Flex direction="column" gap="2">
        <Heading size="4" as="h2">{dryRun ? "Checking…" : "Removing images…"}</Heading>
        <Progress value={job && job.total > 0 ? Math.min(100, Math.round((processed / job.total) * 100)) : 0} aria-label="Progress" />
        <Text size="2" color="gray">{processed} of {job?.total ?? batchCount} handled</Text>
      </Flex>
      <Flex direction="column" gap="1" aria-live="polite">
        {recent.map(({ entry, position }) => (
          <Text key={position} size="1" className="mono" color={entry.event === "fail" ? "red" : "gray"}>{entryLine(entry)}</Text>
        ))}
      </Flex>
      {runError && <Text size="2" color="red">{runError}</Text>}
      <Flex justify="end">
        <Button variant="soft" color="gray" onClick={() => cancelJob(token).catch(() => undefined)}>Stop after the current image</Button>
      </Flex>
    </Flex>
  );
}
