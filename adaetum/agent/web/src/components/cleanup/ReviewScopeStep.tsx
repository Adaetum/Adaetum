import { Badge, Button, Callout, Checkbox, Flex, Heading, SegmentedControl, Spinner, Table, Text, TextField } from "@radix-ui/themes";
import { CircleAlert, TriangleAlert } from "lucide-react";
import { useMemo } from "react";
import { Capabilities, CleanupPlan, Level } from "../../lib/cleanupApi";
import { CATEGORY_LABEL, estimateDisk, groupItems, groupKept } from "../../lib/cleanupText";
import { formatBytes, plural } from "../../lib/format";
import { ScrollRegion } from "../ScrollRegion";
import { ReadOnlyNotice } from "./shared";
import { KnownBlocked } from "./useCleanupPlan";

const MAX_GROUP_ROWS = 12;

interface ReviewScopeStepProps {
  capabilities: Capabilities;
  diskRatio: number;
  level: Level;
  onLevelChange: (level: Level) => void;
  includeOrphans: boolean;
  onIncludeOrphansChange: (value: boolean) => void;
  extraRegistries: string[];
  onToggleRegistry: (registry: string, allowed: boolean) => void;
  knownBlocked: KnownBlocked;
  plan: CleanupPlan | null;
  planning: boolean;
  planError: string | null;
  maxImages: string;
  onMaxImagesChange: (value: string) => void;
  limit: number;
  batchCount: number;
  onClose: () => void;
  onContinue: (dryRun: boolean) => void;
}

// First step: choose how much to remove, preview the plan, then continue to confirm.
export function ReviewScopeStep(props: ReviewScopeStepProps) {
  const { capabilities, diskRatio, level, plan, planning, planError, limit, batchCount } = props;
  const items = plan?.items ?? [];
  const groups = useMemo(() => (plan ? groupItems(plan) : []), [plan]);
  const kept = useMemo(() => (plan ? groupKept(plan) : []), [plan]);
  const noneToRemove = planning || items.length === 0;

  return (
    <Flex direction="column" gap="4">
      <Flex direction="column" gap="2">
        <SegmentedControl.Root value={level} onValueChange={(value) => props.onLevelChange(value as Level)} aria-label="How much to remove">
          <SegmentedControl.Item value="aggressive">Aggressive</SegmentedControl.Item>
          <SegmentedControl.Item value="careful">Careful</SegmentedControl.Item>
        </SegmentedControl.Root>
        <Text size="2" color="gray">
          {level === "aggressive"
            ? "Removes every container image no container on this server is using, including ones another server or a rollback might want. Anything needed later is downloaded again. Images in use here and system images are never touched, and each image is checked again right before it is removed."
            : "Also keeps images the cluster references (on other servers, for rollback, or for apps scaled to zero) and images from registries that may not be reachable."}
        </Text>
      </Flex>

      {!capabilities.canApply && <ReadOnlyNotice capabilities={capabilities} />}

      {level === "careful" && (
        <CarefulChoices
          includeOrphans={props.includeOrphans}
          onIncludeOrphansChange={props.onIncludeOrphansChange}
          extraRegistries={props.extraRegistries}
          onToggleRegistry={props.onToggleRegistry}
          knownBlocked={props.knownBlocked}
        />
      )}

      {plan?.notes?.map((note) => (
        <Callout.Root key={note} color="amber" size="1" highContrast>
          <Callout.Icon><TriangleAlert size={16} /></Callout.Icon>
          <Callout.Text>{note}</Callout.Text>
        </Callout.Root>
      ))}

      {planError && (
        <Callout.Root color="red" role="alert" highContrast>
          <Callout.Icon><CircleAlert size={16} /></Callout.Icon>
          <Callout.Text>{planError}</Callout.Text>
        </Callout.Root>
      )}

      <PlanPreview plan={plan} planning={planning} groups={groups} diskRatio={diskRatio} />

      {kept.length > 0 && (
        <details>
          <summary><Text size="2" weight="medium">Kept: {plural(plan?.excluded.length ?? 0, "image")} and why</Text></summary>
          <Flex direction="column" gap="2" mt="2">
            {kept.map((group) => (
              <Flex key={group.reason} justify="between" gap="4">
                <Text size="2" color="gray">{group.label}</Text>
                <Text size="2" style={{ whiteSpace: "nowrap" }}>{group.count} · {formatBytes(group.bytes)}</Text>
              </Flex>
            ))}
          </Flex>
        </details>
      )}

      {capabilities.canApply && items.length > 0 && (
        <Flex align="center" gap="3" wrap="wrap">
          <Text as="label" size="2" htmlFor="max-images">Remove at most</Text>
          <div style={{ width: 88 }}>
            <TextField.Root id="max-images" type="number" min={1} max={200} value={props.maxImages} onChange={(event) => props.onMaxImagesChange(event.target.value)} />
          </div>
          <Text size="2" color="gray">
            images this time{items.length > limit ? `. The other ${items.length - limit} stay for next time` : ""}.
          </Text>
        </Flex>
      )}

      <Flex justify="end" gap="2" wrap="wrap">
        <Button variant="soft" color="gray" onClick={props.onClose}>Close</Button>
        {capabilities.canApply && (
          <>
            <Button variant="soft" disabled={noneToRemove} onClick={() => props.onContinue(true)}>
              Check only
            </Button>
            <Button color="red" variant="soft" highContrast disabled={noneToRemove} onClick={() => props.onContinue(false)}>
              Remove {plural(batchCount, "image")}…
            </Button>
          </>
        )}
      </Flex>
    </Flex>
  );
}

interface CarefulChoicesProps {
  includeOrphans: boolean;
  onIncludeOrphansChange: (value: boolean) => void;
  extraRegistries: string[];
  onToggleRegistry: (registry: string, allowed: boolean) => void;
  knownBlocked: KnownBlocked;
}

// Options that only a careful plan uses: apps with no version running, and registries to allow.
function CarefulChoices({ includeOrphans, onIncludeOrphansChange, extraRegistries, onToggleRegistry, knownBlocked }: CarefulChoicesProps) {
  const allowed = useMemo(() => new Set(extraRegistries), [extraRegistries]);
  return (
    <Flex direction="column" gap="2">
      <Text as="label" size="2">
        <Flex gap="2" align="start">
          <Checkbox checked={includeOrphans} onCheckedChange={(value) => onIncludeOrphansChange(value === true)} mt="1" />
          <span>
            <Text weight="medium">Also include apps with no version running</Text>
            <Text as="div" size="1" color="gray">
              Images of apps that are not deployed right now. They are downloaded again if you deploy the app later.
            </Text>
          </span>
        </Flex>
      </Text>
      {Object.entries(knownBlocked).map(([registry, info]) => (
        <Text as="label" size="2" key={registry}>
          <Flex gap="2" align="start">
            <Checkbox checked={allowed.has(registry)} onCheckedChange={(value) => onToggleRegistry(registry, value === true)} mt="1" />
            <span>
              <Text weight="medium">Also allow images from {registry}</Text>
              <Text as="div" size="1" color="gray">
                {plural(info.count, "image")}, {formatBytes(info.bytes)}. Downloading them again may need credentials or a private network.
              </Text>
            </span>
          </Flex>
        </Text>
      ))}
    </Flex>
  );
}

interface PlanPreviewProps {
  plan: CleanupPlan | null;
  planning: boolean;
  groups: ReturnType<typeof groupItems>;
  diskRatio: number;
}

function PlanPreview({ plan, planning, groups, diskRatio }: PlanPreviewProps) {
  const items = plan?.items ?? [];
  const heading = !plan
    ? "Checking what can be removed…"
    : items.length === 0
      ? "Nothing can be removed safely with these settings"
      : `${plural(items.length, "image")} can be removed`;

  return (
    <Flex direction="column" gap="3" style={{ opacity: planning ? 0.55 : 1 }} aria-busy={planning}>
      <Flex align="center" gap="2">
        {planning && <Spinner size="2" />}
        <Heading size="4" as="h2">{heading}</Heading>
      </Flex>
      {plan && items.length > 0 && (
        <Text size="2" color="gray">
          That frees {estimateDisk(items.reduce((total, item) => total + item.compressedBytes, 0), diskRatio)} on this disk (an estimate).
        </Text>
      )}

      {groups.length > 0 && (
        <ScrollRegion label="Images that can be removed" wrap>
          <Table.Root variant="surface" size="1">
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeaderCell>App</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Images</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Disk freed</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Why it can go</Table.ColumnHeaderCell>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {groups.slice(0, MAX_GROUP_ROWS).map((group) => (
                <Table.Row key={group.repository}>
                  <Table.RowHeaderCell><Text size="2" className="mono">{group.repository}</Text></Table.RowHeaderCell>
                  <Table.Cell>{group.count}</Table.Cell>
                  <Table.Cell>{estimateDisk(group.bytes, diskRatio)}</Table.Cell>
                  <Table.Cell>
                    <Badge color={CATEGORY_LABEL[group.category].tone} variant="soft" highContrast>
                      {CATEGORY_LABEL[group.category].label}
                    </Badge>
                  </Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
          {groups.length > MAX_GROUP_ROWS && <Text size="1" color="gray">…and {plural(groups.length - MAX_GROUP_ROWS, "more app")}</Text>}
        </ScrollRegion>
      )}
    </Flex>
  );
}
