import { Checkbox, Flex, SegmentedControl, Text, TextField } from "@radix-ui/themes";
import { Capabilities, Level } from "../../lib/cleanupApi";
import { ScheduleForm } from "./useScheduleForm";

// Check-only versus remove, how much to remove, and the per-run cap.
export function ActionFields({ form }: { form: ScheduleForm }) {
  const { schedule, set } = form;
  return (
    <>
      <Flex direction="column" gap="1">
        <Text size="2" weight="medium">What it does</Text>
        <SegmentedControl.Root value={schedule.checkOnly ? "check" : "remove"} onValueChange={(value) => set({ checkOnly: value === "check" })} aria-label="What the schedule does">
          <SegmentedControl.Item value="remove">Remove images</SegmentedControl.Item>
          <SegmentedControl.Item value="check">Check only</SegmentedControl.Item>
        </SegmentedControl.Root>
        <Text size="1" color="gray">
          Check only records what would be removed and deletes nothing. It is a good way to watch a schedule before trusting it.
        </Text>
      </Flex>

      <Flex direction="column" gap="1">
        <Text size="2" weight="medium">How much</Text>
        <SegmentedControl.Root value={schedule.level} onValueChange={(value) => set({ level: value as Level })} aria-label="How much the schedule removes">
          <SegmentedControl.Item value="aggressive">Aggressive</SegmentedControl.Item>
          <SegmentedControl.Item value="careful">Careful</SegmentedControl.Item>
        </SegmentedControl.Root>
        <Text size="1" color="gray">
          {schedule.level === "aggressive"
            ? "Removes every image no container on the server is using, including ones another server or a rollback might want. Images in use and system images are never touched."
            : "Also keeps images the cluster references and images from registries that may not be reachable."}
        </Text>
      </Flex>

      <Flex align="center" gap="2" wrap="wrap">
        <Text as="label" size="2" htmlFor="schedule-max">Remove at most</Text>
        <div style={{ width: 88 }}>
          <TextField.Root id="schedule-max" type="number" min={1} max={200} value={schedule.maxImages} onChange={(event) => set({ maxImages: Number(event.target.value) })} />
        </div>
        <Text size="2">images each time</Text>
      </Flex>
    </>
  );
}

// Options that only a careful plan uses.
export function CarefulOptions({ form, capabilities }: { form: ScheduleForm; capabilities: Capabilities }) {
  const { schedule, set, registriesText, setRegistriesText, badRegistry } = form;
  return (
    <Flex direction="column" gap="2">
      <Text as="label" size="2">
        <Flex gap="2" align="start">
          <Checkbox checked={schedule.includeOrphans} onCheckedChange={(value) => set({ includeOrphans: value === true })} mt="1" />
          <span>
            <Text weight="medium">Also include apps with no version running</Text>
            <Text as="div" size="1" color="gray">Larger savings, but they are downloaded again if you deploy those apps later.</Text>
          </span>
        </Flex>
      </Text>
      <Flex direction="column" gap="1">
        <Text as="label" size="2" weight="medium" htmlFor="schedule-registries">Extra registries to allow (optional)</Text>
        <TextField.Root id="schedule-registries" placeholder="for example ghcr.io" value={registriesText} onChange={(event) => setRegistriesText(event.target.value)} />
        <Text size="1" color={badRegistry ? "red" : "gray"}>
          {badRegistry ? `“${badRegistry}” is not a registry name.` : `Separate with commas. Already allowed: ${capabilities.defaultRegistries.join(", ")}.`}
        </Text>
      </Flex>
    </Flex>
  );
}
