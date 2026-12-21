import { Checkbox, Flex, Text, TextField } from "@radix-ui/themes";
import { ScheduleForm } from "./useScheduleForm";

export function DiskCondition({ form }: { form: ScheduleForm }) {
  const { schedule, set, diskCondition, toggleDiskCondition } = form;
  return (
    <Flex direction="column" gap="2">
      <Text as="label" size="2">
        <Flex gap="2" align="center">
          <Checkbox checked={diskCondition} onCheckedChange={(value) => toggleDiskCondition(value === true)} />
          Only when a disk is getting full
        </Flex>
      </Text>
      {diskCondition && (
        <Flex align="center" gap="2" ml="6">
          <Text size="2">Run if a disk is over</Text>
          <div style={{ width: 80 }}>
            <TextField.Root type="number" min={1} max={99} aria-label="Disk percentage" value={schedule.onlyIfDiskOverPercent} onChange={(event) => set({ onlyIfDiskOverPercent: Number(event.target.value) })} />
          </div>
          <Text size="2">% full</Text>
        </Flex>
      )}
    </Flex>
  );
}
