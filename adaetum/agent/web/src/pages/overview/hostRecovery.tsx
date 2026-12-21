import { Callout, Link, Text } from "@radix-ui/themes";
import { CircleAlert } from "lucide-react";
import { RunSnapshot } from "../../lib/runsApi";

// The host run API is the source of truth for first-boot progress. No run means
// unknown, not failed: older installs or a disabled run engine may have no record.
export function HostRecovery({ runs }: { runs: RunSnapshot[] }) {
  const run = runs.find((candidate) => candidate.procedure === "first-boot"
    && candidate.state !== "succeeded");
  if (!run) return null;

  const step = run.steps.find((candidate) => candidate.name === run.failedStep)
    ?? run.steps.find((candidate) => candidate.state === "failed");
  const stepName = run.failedStep ?? step?.name;
  const errorLine = step?.detail ?? step?.failure ?? run.detail;
  const failed = run.state === "failed";

  return (
    <Callout.Root color={failed ? "red" : "amber"} highContrast role={failed ? "alert" : "status"}>
      <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
      <Callout.Text>
        <Text as="span" weight="bold">{failed ? "First setup stopped" : "First setup is unfinished"}.</Text>{" "}
        {stepName ? <>Step: <Text as="span" weight="medium">{stepName}</Text>. </> : null}
        This server's initial setup has not finished, so the cluster services it depends on may not be ready.
        {errorLine ? <> Latest detail: {errorLine}</> : null}{" "}
        {run.state === "failed" || run.state === "needs-human" || run.state === "cancelled"
          ? <>Open <Link href="#/automation">Automation → Runs</Link> to review this run and try it again if appropriate; retry starts from the top and leaves completed steps alone.</>
          : <>Check <Link href="#/automation">Automation → Runs</Link> for progress.</>}
      </Callout.Text>
    </Callout.Root>
  );
}
