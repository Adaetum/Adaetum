import { AppCard } from "../lib/apps";
import { formatBytes } from "../lib/format";
import { Amounts, Sizing, WorkloadSizing, formatCpu, formatMemory } from "../lib/sizing";
import { VolumeSizing } from "../lib/storageSizing";

const cpu = (value?: number) => (value ? formatCpu(value) : "not set");
const memory = (value?: number) => (value ? formatMemory(value) : "not set");

// One line per compute change worth making, "now → suggested".
export function changes(workload: WorkloadSizing): string[] {
  const { request, limit, suggestion } = workload;
  const lines: string[] = [];
  const add = (label: string, now: string, want?: number, show?: (value?: number) => string) => {
    if (want) lines.push(`${label}: ${now} → ${show!(want)}`);
  };
  add("Memory request", memory(request.memoryBytes), suggestion.request.memoryBytes, memory);
  add("Memory limit", memory(limit.memoryBytes), suggestion.limit.memoryBytes, memory);
  add("CPU request", cpu(request.cpuMillis), suggestion.request.cpuMillis, cpu);
  add("CPU limit", cpu(limit.cpuMillis), suggestion.limit.cpuMillis, cpu);
  return lines;
}

// What the usage figures are based on, in a few words.
export function basisText(sizing: Sizing): string {
  const recorded = sizing.workloads.filter((workload) => workload.basis.kind === "history");
  if (sizing.workloads.length === 0) return "";
  if (recorded.length === 0) return "Judged on one reading of right now: no usage history is recorded yet.";
  const hours = Math.min(...recorded.map((workload) => workload.basis.hours));
  const days = hours >= 48 ? `${(hours / 24).toFixed(1)} days` : `${hours} ${hours === 1 ? "hour" : "hours"}`;
  return hours >= 48 ? `Judged on ${days} of recorded use.` : `Judged on ${days} of recorded use so far (about two days are needed before values are suggested for shrinking).`;
}

export const volumeLine = (volume: VolumeSizing) => `${volume.name}: ${formatBytes(volume.usedBytes ?? 0)} of ${formatBytes(volume.capacityBytes)} used`;

// What to ask the assistant to do about one volume. Growing happens in place; shrinking
// never does, so it is a migration, and the old volume is not removed until a person says so.
export function volumeFixAsk(card: AppCard, volume: VolumeSizing): string {
  const fix = volume.suggestion;
  if (!fix) return "";
  const head = `The dashboard says the storage volume ${volume.name} for ${card.name} is the wrong size (${volumeLine(volume)}).`;
  const findings = volume.reasons.map((reason) => `- ${reason}`).join("\n");
  const task =
    fix.kind === "grow"
      ? `Please make it ${formatBytes(fix.newBytes)}. ${volume.expandable === false ? "Its storage class does NOT allow expansion in place, so tell me what the options are." : "Its storage class allows expansion, so this is a change to the claim's storage request in pods/ that Argo CD applies and Longhorn expands in place. Volumes can never be shrunk afterwards, so confirm the size with me."} Find where it is defined in pods/, show me the exact change, and rehearse it before anything is applied.`
      : `It is much bigger than it needs. A volume cannot be shrunk in place, so please plan a migration to a ${formatBytes(fix.newBytes)} volume: create the new volume, copy the data, switch the app over, and only remove the old volume after I confirm it works. Show me the plan and rehearse it before anything is applied.`;
  return [head, findings && `What it found:\n${findings}`, task].filter(Boolean).join("\n\n");
}

// The question the Fix button hands to the assistant: everything found for this app, the
// numbers, and where the change has to go. The assistant never edits the cluster; the fix
// lands in the app's definition under pods/ and Argo CD applies it, like every other change.
export function fixAsk(card: AppCard, sizing: Sizing): string {
  const parts = sizing.workloads
    .map((workload) => {
      const wanted = changes(workload);
      return wanted.length ? `- ${workload.name} (${workload.copies} ${workload.copies === 1 ? "copy" : "copies"}): ${wanted.join("; ")}` : "";
    })
    .filter(Boolean);
  const volumes = sizing.storage.volumes.filter((volume) => volume.suggestion).map((volume) => `- ${volumeLine(volume)} → ${volume.suggestion!.kind === "grow" ? "grow" : "shrink (needs a migration)"} to ${formatBytes(volume.suggestion!.newBytes)}`);
  const problems = sizing.sections.flatMap((section) => section.reasons.slice(0, 2).map((reason) => `- ${section.label}: ${reason}`));
  return [
    `The dashboard scores the setup of ${card.name} at ${sizing.points}/100 (${sizing.grade}). Can you help me fix it?`,
    problems.length ? `What it found:\n${problems.join("\n")}` : "",
    parts.length ? `Suggested resource settings per copy (${basisText(sizing).replace(/\.$/, "")}; please sanity-check them before applying):\n${parts.join("\n")}` : "",
    volumes.length ? `Suggested storage changes (volumes can only be grown in place, never shrunk):\n${volumes.join("\n")}` : "",
    `Please find where ${card.name} is defined in pods/ and show me the exact changes, then rehearse them before anything is applied.`,
  ]
    .filter(Boolean)
    .join("\n\n");
}

export const amounts = (value: Amounts) => `${cpu(value.cpuMillis)} CPU · ${memory(value.memoryBytes)}`;
