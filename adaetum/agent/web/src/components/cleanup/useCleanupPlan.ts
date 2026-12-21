import { useEffect, useState } from "react";
import { CleanupPlan, Level, makePlan } from "../../lib/cleanupApi";
import { blockedRegistries } from "../../lib/cleanupText";

export type KnownBlocked = Record<string, { count: number; bytes: number }>;

interface PlanScope {
  // Plans are only made while the review step is showing.
  enabled: boolean;
  level: Level;
  includeOrphans: boolean;
  extraRegistries: string[];
  defaultRegistries: string[];
}

// Makes (and remakes) the preview whenever the scope changes.
export function useCleanupPlan({ enabled, level, includeOrphans, extraRegistries, defaultRegistries }: PlanScope) {
  const [plan, setPlan] = useState<CleanupPlan | null>(null);
  const [planning, setPlanning] = useState(false);
  const [planError, setPlanError] = useState<string | null>(null);
  // Registries whose images were kept at some point, so their switches stay put
  // after the operator allows them and the plan no longer lists them as kept.
  const [knownBlocked, setKnownBlocked] = useState<KnownBlocked>({});

  // The effect depends on the registries' content, not the array's identity.
  // Registry names never contain a comma, so the joined key splits back exactly.
  const registriesKey = extraRegistries.join(",");

  useEffect(() => {
    if (!enabled) return;
    const extras = registriesKey ? registriesKey.split(",") : [];
    const controller = new AbortController();
    setPlanning(true);
    setPlanError(null);
    makePlan(
      {
        level,
        // The orphan and registry choices only apply to a careful plan; an
        // aggressive plan removes everything no container here uses.
        includeOrphans: level === "careful" && includeOrphans,
        // An empty list means "the server's defaults"; extras are added to them.
        allowRegistries: level === "careful" && extras.length > 0 ? [...defaultRegistries, ...extras] : [],
      },
      controller.signal,
    )
      .then((next) => {
        setPlan(next);
        setKnownBlocked((previous) => {
          const merged = { ...previous };
          for (const blocked of blockedRegistries(next)) merged[blocked.registry] = { count: blocked.count, bytes: blocked.bytes };
          return merged;
        });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) setPlanError(error instanceof Error ? error.message : String(error));
      })
      .finally(() => {
        if (!controller.signal.aborted) setPlanning(false);
      });
    return () => controller.abort();
  }, [enabled, level, includeOrphans, registriesKey, defaultRegistries]);

  return { plan, planning, planError, knownBlocked };
}
