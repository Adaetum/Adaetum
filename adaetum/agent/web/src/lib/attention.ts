import { Report } from "../api";
import { BackupsState } from "./backupsApi";
import { Destination } from "../app/routes";
import { summarizeApps } from "./apps";
import { formatBytes, plural, shorten } from "./format";
import { argoConverged, certState, daysUntil, nodeProblem, volumeProblem } from "./status";
import { pressureLabel, warningReason } from "./vocabulary";

export interface AttentionItem {
  id: string;
  severity: "critical" | "warning";
  title: string;
  detail?: string;
  means?: string;
  affected?: string;
  next?: string;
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
      means: "The store for app passwords and keys is locked.",
      affected: "Apps that need stored passwords or keys may not work.",
      next: "Ask the server administrator to unlock the store.",
      to: { path: "overview" },
    });
  }

  if (host.failedUnits?.length) {
    items.push({
      id: "failed-services",
      severity: "critical",
      title: `${plural(host.failedUnits.length, "server service")} stopped unexpectedly`,
      detail: `This may affect server features. Ask whoever looks after this server to check: ${names(host.failedUnits)}.`,
      means: "One or more server services stopped unexpectedly.",
      affected: "Server features that rely on those services may not work.",
      next: `Ask the server administrator to check ${names(host.failedUnits)}.`,
      to: { path: "cluster", params: { focus: "server" } },
    });
  }

  for (const node of rke2.nodes ?? []) {
    if (!node.ready) {
      items.push({ id: `node-${node.name}`, severity: "critical", title: `Server ${node.name} isn't ready`, detail: "Apps on this server may be affected. Ask whoever looks after this server to check it.", means: "This server is not reporting that it is ready.", affected: "Apps running on this server may be affected.", next: "Ask the server administrator to check this server.", to: { path: "overview" } });
    } else if (nodeProblem(node)) {
      items.push({
        id: `node-${node.name}`,
        severity: "critical",
        title: `Server ${node.name} is running low on resources`,
        detail: `Apps on this server may slow down or stop. Ask whoever looks after this server to free up resources. Details: ${node.pressure?.map(pressureLabel).join(", ")}.`,
        means: "This server is running low on one or more resources.",
        affected: "Apps on this server may slow down or stop.",
        next: "Ask the server administrator to review resource use.",
        to: { path: "overview" },
      });
    }
    if (node.cordoned) {
      items.push({ id: `cordon-${node.name}`, severity: "warning", title: `Server ${node.name} isn't taking on new work`, detail: "Existing apps may keep running, but new work will go elsewhere. Ask whoever looks after this server why.", means: "This server is set aside from taking on new work.", affected: "Existing apps may keep running; new work will go elsewhere.", next: "Ask the server administrator why it was set aside.", to: { path: "overview" } });
    }
  }

  const troubled = summarizeApps(rke2.workloads ?? [], rke2.pods ?? []).filter((app) => !app.healthy);
  if (troubled.length) {
    items.push({
      id: "apps",
      severity: "critical",
      title: `${plural(troubled.length, "app")} isn't working as expected`,
      detail: `These apps may be unavailable or partly working. Ask whoever looks after them to check: ${names(troubled.map((app) => app.name))}.`,
      means: "One or more apps are not working as expected.",
      affected: `The affected apps are ${names(troubled.map((app) => app.name))}.`,
      next: "Ask the server administrator to check those apps.",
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
      means: "Some apps may not match their latest approved settings.",
      affected: `The apps to review are ${names(drifting.map((app) => app.name))}.`,
      next: "Ask the server administrator to check their update status.",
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
      means: "One or more stored data areas have a problem.",
      affected: "Apps using those data areas may not be able to access their data.",
      next: "Ask the server administrator to check the stored data areas.",
      to: { path: "workloads", params: { focus: "storage" } },
    });
  }

  // A full disk is what actually takes storage down, so each disk is judged on
  // its own: a healthy cluster total can hide one server that is nearly full.
  for (const disk of rke2.storageCapacity?.disks ?? []) {
    const fraction = disk.maxBytes > 0 ? (disk.maxBytes - disk.availableBytes) / disk.maxBytes : 0;
    if (fraction >= 0.8) {
      const urgent = fraction >= 0.9;
      items.push({
        id: `disk-${disk.node}-${disk.path}`,
        severity: urgent ? "critical" : "warning",
        title: `Cluster storage disk ${disk.path} on ${disk.node} is ${Math.round(fraction * 100)}% full`,
        detail: `Only ${formatBytes(disk.availableBytes)} is free. Apps may not be able to save data if it fills. Tell the server administrator.`,
        means: `This disk is ${Math.round(fraction * 100)}% full, with ${formatBytes(disk.availableBytes)} free.`,
        affected: "Apps may stop saving data if the disk fills.",
        next: "Tell the server administrator and ask them to review this disk and make space if needed.",
        to: { path: "workloads", params: { focus: "storage" } },
      });
    }
  }

  for (const volume of rke2.volumes ?? []) {
    if (volume.usedBytes === undefined || !volume.capacityBytes || volume.capacityBytes <= 0) continue;
    const fraction = volume.usedBytes / volume.capacityBytes;
    if (fraction < 0.8) continue;
    const urgent = fraction >= 0.9;
    const name = `${volume.namespace}/${volume.name}`;
    items.push({
      id: `volume-usage-${name}`,
      severity: urgent ? "critical" : "warning",
      title: `App volume ${name} is ${Math.round(fraction * 100)}% full`,
      detail: `The app volume has ${formatBytes(volume.capacityBytes - volume.usedBytes)} free. The app may not be able to save more data if it fills. Tell the server administrator.`,
      means: `This app volume is ${Math.round(fraction * 100)}% full, with ${formatBytes(volume.capacityBytes - volume.usedBytes)} free.`,
      affected: `The app using ${name} may not be able to save more data if the volume fills.`,
      next: "Tell the server administrator and ask them to review this app volume and make space or expand it if needed.",
      to: { path: "workloads", params: { focus: "storage" } },
    });
  }

  for (const certificate of rke2.certificates ?? []) {
    const state = certState(certificate, now);
    if (state === "not-ready") {
      items.push({
        id: `cert-${certificate.name}`,
        severity: "critical",
        title: `A security certificate for ${certificate.name} is missing`,
        detail: "A browser may show a security warning for the related app or connection. Do not click through it. Ask the server administrator to check the address and certificate.",
        means: "A required security certificate is missing.",
        affected: "The related app or connection may not work securely.",
        next: "Do not click through a browser warning. Ask the server administrator to check that you have the right address and that its certificate is valid.",
        to: { path: "workloads", params: { focus: "certificates" } },
      });
    } else if (state === "expiring" && certificate.notAfter) {
      items.push({
        id: `cert-${certificate.name}`,
        severity: "warning",
        title: `A security certificate for ${certificate.name} expires in ${plural(daysUntil(certificate.notAfter, now), "day")}`,
        detail: "A browser may show a security warning for the related app or connection when this certificate expires. Do not click through it. Ask the server administrator to check the address and certificate.",
        means: "A security certificate is nearing its expiry date.",
        affected: "The related app or connection may stop working securely.",
        next: "Do not click through a browser warning. Ask the server administrator to check that you have the right address and renew the certificate.",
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
      means: "Backup storage cannot currently be reached.",
      affected: "Recent changes may not be copied to backup.",
      next: "Ask the server administrator to check backup storage.",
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
      means: behind.length > 0 ? "Some stored data has an older backup." : "Some stored data is not backed up.",
      affected: "Recent changes to that data may not be available in a backup.",
      next: "Ask the server administrator to review backup coverage.",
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
      means: "The server reported recent warnings.",
      affected: "The warnings may point to a service or app that needs attention.",
      next: "Ask the server administrator to review the recent warnings.",
      to: { path: "workloads", params: { focus: "warnings" } },
    });
  }

  if (report.errors?.length) {
    items.push({
      id: "collection",
      severity: "warning",
      title: "Some information is missing",
      detail: "This overview may be incomplete. Ask whoever looks after this server to check why.",
      means: "Some checks could not provide information.",
      affected: "This overview may not show every current problem.",
      next: "Ask the server administrator to check the missing information.",
      to: { path: "cluster", params: { focus: "server" } },
    });
  }

  // Critical first, then by insertion order, which already follows impact.
  return items.sort((a, b) => Number(b.severity === "critical") - Number(a.severity === "critical"));
}
