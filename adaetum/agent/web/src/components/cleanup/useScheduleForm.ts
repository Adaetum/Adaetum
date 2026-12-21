import { useState } from "react";
import { Schedule } from "../../lib/cleanupApi";

const REGISTRY = /^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$/;

// Form state for the schedule dialog, seeded once from the saved schedule. The
// dialog body is remounted each time the dialog opens, so this is the only
// place the "load the saved schedule" step happens.
export function useScheduleForm(saved: Schedule) {
  const [schedule, setSchedule] = useState<Schedule>(saved);
  const [diskCondition, setDiskCondition] = useState(saved.onlyIfDiskOverPercent > 0);
  const [registriesText, setRegistriesText] = useState(() => saved.allowRegistries.join(", "));

  const set = (change: Partial<Schedule>) => setSchedule((current) => ({ ...current, ...change }));

  // Turning the condition on with no threshold yet starts at a sensible 80%.
  const toggleDiskCondition = (enabled: boolean) => {
    setDiskCondition(enabled);
    if (enabled && schedule.onlyIfDiskOverPercent === 0) set({ onlyIfDiskOverPercent: 80 });
  };

  const registries = registriesText.split(",").map((value) => value.trim().toLowerCase()).filter(Boolean);
  const badRegistry = registries.find((value) => !REGISTRY.test(value));
  const timeValid = /^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(schedule.time);
  const maxValid = schedule.maxImages >= 1 && schedule.maxImages <= 200;
  const percentValid = !diskCondition || (schedule.onlyIfDiskOverPercent >= 1 && schedule.onlyIfDiskOverPercent <= 99);
  const formValid = (!badRegistry || schedule.level === "aggressive") && timeValid && maxValid && percentValid;

  const payload: Schedule = {
    ...schedule,
    onlyIfDiskOverPercent: diskCondition ? schedule.onlyIfDiskOverPercent : 0,
    // These apply to a careful plan only; an aggressive one ignores them, so they
    // are not sent and cannot linger in a saved schedule.
    includeOrphans: schedule.level === "careful" && schedule.includeOrphans,
    allowRegistries: schedule.level === "careful" ? registries : [],
  };

  return { schedule, set, diskCondition, toggleDiskCondition, registriesText, setRegistriesText, badRegistry, formValid, payload };
}

export type ScheduleForm = ReturnType<typeof useScheduleForm>;
