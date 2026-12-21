import { Flex, Select, Text, TextField } from "@radix-ui/themes";
import { Frequency } from "../../lib/cleanupApi";
import { WEEKDAYS, ordinal } from "../../lib/cleanupText";
import { ScheduleForm } from "./useScheduleForm";

const FREQUENCIES: { value: Frequency; label: string }[] = [
  { value: "off", label: "Off" },
  { value: "daily", label: "Every day" },
  { value: "weekly", label: "Every week" },
  { value: "monthly", label: "Every month" },
];

const DAYS_OF_MONTH = Array.from({ length: 28 }, (_, index) => index + 1);

export function FrequencyField({ form }: { form: ScheduleForm }) {
  const { schedule, set } = form;
  return (
    <Flex direction="column" gap="1">
      <Text as="label" size="2" weight="medium">How often</Text>
      <Select.Root value={schedule.frequency} onValueChange={(value) => set({ frequency: value as Frequency })}>
        <Select.Trigger aria-label="How often" />
        <Select.Content>
          {FREQUENCIES.map((option) => (
            <Select.Item key={option.value} value={option.value}>{option.label}</Select.Item>
          ))}
        </Select.Content>
      </Select.Root>
    </Flex>
  );
}

// The day (weekly or monthly) and the time of day a run starts.
export function WhenFields({ form }: { form: ScheduleForm }) {
  const { schedule, set } = form;
  return (
    <Flex gap="4" wrap="wrap">
      {schedule.frequency === "weekly" && (
        <Flex direction="column" gap="1">
          <Text size="2" weight="medium">On</Text>
          <Select.Root value={String(schedule.weekday)} onValueChange={(value) => set({ weekday: Number(value) })}>
            <Select.Trigger aria-label="Day of the week" />
            <Select.Content>
              {WEEKDAYS.map((name, index) => (
                <Select.Item key={name} value={String(index)}>{name}</Select.Item>
              ))}
            </Select.Content>
          </Select.Root>
        </Flex>
      )}
      {schedule.frequency === "monthly" && (
        <Flex direction="column" gap="1">
          <Text size="2" weight="medium">On the</Text>
          <Select.Root value={String(schedule.dayOfMonth)} onValueChange={(value) => set({ dayOfMonth: Number(value) })}>
            <Select.Trigger aria-label="Day of the month" />
            <Select.Content>
              {DAYS_OF_MONTH.map((day) => (
                <Select.Item key={day} value={String(day)}>{ordinal(day)}</Select.Item>
              ))}
            </Select.Content>
          </Select.Root>
        </Flex>
      )}
      <Flex direction="column" gap="1">
        <Text as="label" size="2" weight="medium" htmlFor="schedule-time">At (server time)</Text>
        <div style={{ width: 130 }}>
          <TextField.Root id="schedule-time" type="time" value={schedule.time} onChange={(event) => set({ time: event.target.value })} />
        </div>
        <Text size="1" color="gray">Your maintenance window is 03:00 to 06:00.</Text>
      </Flex>
    </Flex>
  );
}
