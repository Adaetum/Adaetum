import { Report } from "../api";
import { BackupsState } from "./backupsApi";
import { Destination } from "../app/routes";
import { summarizeApps } from "./apps";
import { formatBytes, plural, shorten } from "./format";
import { argoConverged, certState, daysUntil, nodeProblem, toneForUsage, volumeProblem } from "./status";
import { pressureLabel, warningReason } from "./vocabulary";

export interface AttentionItem {
  id: string;
  severity: "critical" | "warning";
  title: string;
  detail?: string;
  // Where the operator can see the underlying data.
  to: Destination;
}

const RECENT_WARNING_SECONDS = 3600;

function names(values: string[], limit = 3): string {
  const shown = values.slice(0, limit).map((value) => shorten(value)).join(", ");
  return values.length > limit ? `${shown} and ${values.length - limit} more` : shown;
}

// summarizeAttention rolls every view up into the short list an operator should
// read first. Anything not listed here is, by these rules, fine. Critical items
// mean something is broken now; warnings mean something will need attention.
// Wording follows lib/vocabulary.ts: apps, servers, deployments.
//
// Backups are read separately from the report (they come from Longhorn through their own
// route), so they are passed in when known. Nothing is said while no backup target is set:
// that is a choice the Backups page explains, not a fault.
export function summarizeAttention(report: Report, backups?: BackupsState | null): AttentionItem[] {
  const items: AttentionItem[] = [];
  const now = new Date(report.collectedAt);
  const { host, rke2 } = report;

  // First, because a sealed OpenBao makes every app that needs a secret fail in its own
  // confusing way (crash loops, missing files); this is the one cause behind them.
  if (rke2.vault?.reachable && rke2.vault.sealed) {
    items.push({
      id: "vault-sealed",
      severity: "critical",
      title: "The private information store is locked",
      detail: "Apps that need private information may not work. Ask whoever looks after this server to unlock the secret store. For the person fixing it: kubectl -n openbao exec -it openbao-0 -- bao operator unseal (once per unseal key).",
      to: { path: "overview" },
    });
  }

  if (host.failedUnits?.length) {
    items.push({
      id: "failed-services",
      severity: "critical",
      title: `${plural(host.failedUnits.length, "server service")} stopped unexpectedly`,
      detail: `This may affect server features. Ask whoever looks after this server to check: ${names(host.failedUnits)}.`,
      to: { path: "cluster", params: { focus: "server" } },
    });
  }

  for (const node of rke2.nodes ?? []) {
    if (!node.ready) {
      items.push({ id: `node-${node.name}`, severity: "critical", title: `Server ${node.name} isn't ready`, detail: "Apps on this server may be affected. Ask whoever looks after this server to check it.", to: { path: "overview" } });
    } else if (nodeProblem(node)) {
      items.push({
        id: `node-${node.name}`,
        severity: "critical",
        title: `Server ${node.name} is running low on resources`,
        detail: `Apps on this server may slow down or stop. Ask whoever looks after this server to free up resources. Details: ${node.pressure?.map(pressureLabel).join(", ")}.`,
        to: { path: "overview" },
      });
    }
    if (node.cordoned) {
      items.push({ id: `cordon-${node.name}`, severity: "warning", title: `Server ${node.name} isn't taking on new work`, detail: "Existing apps may keep running, but new work will go elsewhere. Ask whoever looks after this server why.", to: { path: "overview" } });
    }
  }

  const troubled = summarizeApps(rke2.workloads ?? [], rke2.pods ?? []).filter((app) => !app.healthy);
  if (troubled.length) {
    items.push({
      id: "apps",
      severity: "critical",
      title: `${plural(troubled.length, "app")} isn't working as expected`,
      detail: `These apps may be unavailable or partly working. Ask whoever looks after them to check: ${names(troubled.map((app) => app.name))}.`,
      to: { path: "workloads", params: { problems: "1" } },
    });
  }

  const drifting = (rke2.argoApps ?? []).filter((app) => !argoConverged(app));
  if (drifting.length) {
    items.push({
      id: "deployments",
      severity: "warning",
      title: `${plural(drifting.length, "app")} needs an update or has a problem`,
      detail: `These apps may not match the latest approved settings. Ask whoever looks after them to check: ${names(drifting.map((app) => app.name))}.`,
      to: { path: "workloads", params: { focus: "deployments" } },
    });
  }

  const badVolumes = (rke2.volumes ?? []).filter(volumeProblem);
  if (badVolumes.length) {
    items.push({
      id: "volumes",
      severity: "critical",
      title: `${plural(badVolumes.length, "stored data area")} has a problem`,
      detail: `Apps may not be able to use this stored data. Ask whoever looks after this server to check: ${names(badVolumes.map((volume) => volume.name))}.`,
      to: { path: "workloads", params: { focus: "storage" } },
    });
  }

  // A full disk is what actually takes storage down, so each disk is judged on
  // its own: a healthy cluster total can hide one server that is nearly full.
  for (const disk of rke2.storageCapacity?.disks ?? []) {
    const fraction = disk.maxBytes > 0 ? (disk.maxBytes - disk.availableBytes) / disk.maxBytes : 0;
    const tone = toneForUsage(fraction);
    if (tone !== "green") {
      items.push({
        id: `disk-${disk.node}-${disk.path}`,
        severity: tone === "red" ? "critical" : "warning",
        title: `The disk on ${disk.node} is ${Math.round(fraction * 100)}% full`,
        detail: `There is ${formatBytes(disk.availableBytes)} free. Apps may stop saving data; ask whoever looks after this server to make space.`,
        to: { path: "workloads", params: { focus: "storage" } },
      });
    }
  }

  for (const certificate of rke2.certificates ?? []) {
    const state = certState(certificate, now);
    if (state === "not-ready") {
      items.push({
        id: `cert-${certificate.name}`,
        severity: "critical",
        title: `A security certificate for ${certificate.name} is missing`,
        detail: "The related app or connection may not work securely. Ask whoever looks after this server to check the certificate.",
        to: { path: "workloads", params: { focus: "certificates" } },
      });
    } else if (state === "expiring" && certificate.notAfter) {
      items.push({
        id: `cert-${certificate.name}`,
        severity: "warning",
        title: `A security certificate for ${certificate.name} expires in ${plural(daysUntil(certificate.notAfter, now), "day")}`,
        detail: "The related app or connection may stop working securely. Ask whoever looks after this server to renew it.",
        to: { path: "workloads", params: { focus: "certificates" } },
      });
    }
  }

  if (backups?.summary === "failing") {
    items.push({
      id: "backups-failing",
      severity: "critical",
      title: "Backups can't reach their storage",
      detail: "No new backup can finish, so recent changes may not be copied. Ask whoever looks after this server to check the backup storage.",
      to: { path: "backups" },
    });
  } else if (backups?.summary === "attention" || backups?.summary === "unprotected") {
    const behind = backups.volumes.filter((volume) => volume.state === "stale");
    const unprotected = backups.volumes.filter((volume) => volume.state === "unprotected");
    items.push({
      id: "backups-gaps",
      severity: "warning",
      title: behind.length > 0 ? `${plural(behind.length, "stored data area")} has an old backup` : `${plural(unprotected.length, "stored data area")} isn't backed up`,
      detail: `Recent changes may not be included in a backup. Ask whoever looks after this server to check: ${names((behind.length > 0 ? behind : unprotected).map((volume) => volume.name))}.`,
      to: { path: "backups" },
    });
  }

  const recent = (rke2.events ?? []).filter(
    (event) => (now.getTime() - new Date(event.lastSeen).getTime()) / 1000 <= RECENT_WARNING_SECONDS,
  );
  if (recent.length) {
    items.push({
      id: "warnings",
      severity: "warning",
      title: `${plural(recent.length, "new warning")} in the last hour`,
      detail: `Something may need attention. Ask whoever looks after this server to check: ${names([...new Set(recent.map((event) => warningReason(event.reason)))] )}.`,
      to: { path: "workloads", params: { focus: "warnings" } },
    });
  }

  if (report.errors?.length) {
    items.push({
      id: "collection",
      severity: "warning",
      title: "Some information is missing",
      detail: "This overview may be incomplete. Ask whoever looks after this server to check why.",
      to: { path: "cluster", params: { focus: "server" } },
    });
  }

  // Critical first, then by insertion order, which already follows impact.
  return items.sort((a, b) => Number(b.severity === "critical") - Number(a.severity === "critical"));
}
