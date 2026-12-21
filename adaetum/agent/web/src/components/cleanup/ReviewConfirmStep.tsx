import { Button, Callout, Flex, Spinner, Text, TextField } from "@radix-ui/themes";
import { CircleAlert, TriangleAlert } from "lucide-react";
import { Capabilities, Level } from "../../lib/cleanupApi";
import { estimateDisk } from "../../lib/cleanupText";
import { plural } from "../../lib/format";
import { TokenField } from "./shared";

interface ReviewConfirmStepProps {
  capabilities: Capabilities;
  diskRatio: number;
  level: Level;
  dryRun: boolean;
  batchCount: number;
  batchBytes: number;
  typedHost: string;
  onTypedHostChange: (value: string) => void;
  token: string;
  onTokenChange: (value: string) => void;
  runError: string | null;
  starting: boolean;
  onBack: () => void;
  onBegin: () => void;
}

// Second step: say what will happen, require the host name and token, then start.
export function ReviewConfirmStep(props: ReviewConfirmStepProps) {
  const { capabilities, diskRatio, level, dryRun, batchCount, batchBytes, typedHost, token, runError, starting } = props;
  const confirmReady = Boolean(token) && (dryRun || typedHost.trim() === capabilities.host);

  return (
    <Flex direction="column" gap="4">
      <Callout.Root color={dryRun ? "blue" : "amber"} highContrast>
        <Callout.Icon><TriangleAlert size={16} /></Callout.Icon>
        <Callout.Text>
          {dryRun
            ? `This runs every check on ${plural(batchCount, "image")} and records what would be removed. Nothing is deleted.`
            : `This removes up to ${plural(batchCount, "image")} (${estimateDisk(batchBytes, diskRatio)}) from ${capabilities.host}. They are downloaded again from their registry when an app needs them, and Docker Hub limits how often images can be downloaded.${level === "aggressive" ? " This includes images another server or a rollback might want." : ""}`}
        </Callout.Text>
      </Callout.Root>
      {!dryRun && (
        <Flex direction="column" gap="1">
          <Text as="label" size="2" weight="medium" htmlFor="confirm-host">Type {capabilities.host} to confirm</Text>
          <TextField.Root id="confirm-host" value={typedHost} autoComplete="off" onChange={(event) => props.onTypedHostChange(event.target.value)} />
        </Flex>
      )}
      <TokenField token={token} onChange={props.onTokenChange} />
      {runError && (
        <Callout.Root color="red" role="alert" highContrast>
          <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
          <Callout.Text>{runError}</Callout.Text>
        </Callout.Root>
      )}
      <Flex justify="end" gap="2">
        <Button variant="soft" color="gray" onClick={props.onBack}>Back</Button>
        <Button color={dryRun ? undefined : "red"} variant={dryRun ? "solid" : "soft"} highContrast={!dryRun} disabled={!confirmReady || starting} onClick={props.onBegin}>
          {starting ? <Spinner size="1" /> : null}
          {dryRun ? "Run the check" : "Remove images"}
        </Button>
      </Flex>
    </Flex>
  );
}
