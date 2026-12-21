import { Flex, Text } from "@radix-ui/themes";
import { Schedule, ScheduleView } from "../../lib/cleanupApi";
import { describeSchedule } from "../../lib/cleanupText";

function whenText(value: string | undefined): string {
  return value ? new Date(value).toLocaleString([], { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : "";
}

// What the form would save, plus the saved schedule's next and last run.
export function ScheduleSummary({ payload, view }: { payload: Schedule; view: ScheduleView }) {
  const nextRun = view.state.nextRun;
  const lastRun = view.state.lastRun;
  return (
    <Flex direction="column" gap="1">
      <Text size="2" weight="medium">{describeSchedule(payload)}</Text>
      {nextRun && view.state.schedule.frequency !== "off" && <Text size="2" color="gray">Next run: {whenText(nextRun)}</Text>}
      {lastRun && <Text size="2" color="gray">Last time: {lastRun.detail} ({whenText(lastRun.at)})</Text>}
    </Flex>
  );
}
