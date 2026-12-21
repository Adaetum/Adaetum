import { DatabaseBackup, GitBranch, HardDrive, Layers, Server, ShieldCheck } from "lucide-react";
import { Report } from "../../api";
import { StatTile } from "../../components/StatTile";
import { summarizeApps } from "../../lib/apps";
import { formatBytes, plural } from "../../lib/format";
import { summarizeStorage } from "../../lib/storage";
import { Tone, argoConverged, certState, daysUntil, nodeProblem, toneForUsage, volumeProblem } from "../../lib/status";
import { BackupsState } from "../../lib/backupsApi";

type Rke2 = Report["rke2"];

// "All ready" when every one is fine, otherwise how many are not.
function countCaption(good: number, total: number, allGood: string): string {
  return good === total ? allGood : `${total - good} need attention`;
}

function ServersTile({ rke2 }: { rke2: Rke2 }) {
  const servers = rke2.nodes ?? [];
  const ready = servers.filter((server) => !nodeProblem(server)).length;
  return (
    <StatTile
      icon={<Server size={16} />}
      label="Servers"
      value={`${ready} of ${servers.length}`}
      caption={countCaption(ready, servers.length, "All ready")}
      tone={ready === servers.length ? "green" : "red"}
      to={{ path: "overview" }}
    />
  );
}

function AppsTile({ rke2 }: { rke2: Rke2 }) {
  const apps = summarizeApps(rke2.workloads ?? [], rke2.pods ?? []);
  const running = apps.filter((app) => app.healthy).length;
  return (
    <StatTile
      icon={<Layers size={16} />}
      label="Apps"
      value={`${running} of ${apps.length}`}
      caption={countCaption(running, apps.length, "All running")}
      tone={running === apps.length ? "green" : "red"}
      to={{ path: "workloads", params: { problems: "1" } }}
    />
  );
}

function DeploymentsTile({ rke2 }: { rke2: Rke2 }) {
  const deployments = rke2.argoApps ?? [];
  const ok = deployments.filter(argoConverged).length;
  return (
    <StatTile
      icon={<GitBranch size={16} />}
      label="App updates"
      value={`${ok} of ${deployments.length}`}
      caption={countCaption(ok, deployments.length, "All up to date")}
      tone={ok === deployments.length ? "green" : "amber"}
      to={{ path: "workloads", params: { focus: "deployments" } }}
    />
  );
}

function StorageTile({ rke2 }: { rke2: Rke2 }) {
  const volumes = rke2.volumes ?? [];
  const problems = volumes.filter(volumeProblem).length;
  const capacity = rke2.storageCapacity && rke2.storageCapacity.disks.length > 0 ? summarizeStorage(rke2.storageCapacity, volumes) : null;
  const to = { path: "workloads", params: { focus: "storage" } } as const;
  if (!capacity) {
    return (
      <StatTile
        icon={<HardDrive size={16} />}
        label="Stored data"
        value={plural(volumes.length, "stored data area")}
        caption={problems === 0 ? "App volumes · all healthy" : `App volumes · ${problems} with problems`}
        tone={problems === 0 ? "green" : "red"}
        to={to}
      />
    );
  }
  return (
    <StatTile
      icon={<HardDrive size={16} />}
      label="Stored data"
      value={`${Math.round(capacity.usedFraction * 100)}% used`}
      caption={problems > 0 ? `Cluster disk · ${plural(problems, "stored data area")} with problems` : `Cluster disk · ${formatBytes(capacity.usedBytes)} of ${formatBytes(capacity.totalBytes)}`}
      tone={problems > 0 ? "red" : toneForUsage(capacity.fullestFraction)}
      to={to}
    />
  );
}

// Any other summary reads as "needs attention".
const backupCaptions: Partial<Record<BackupsState["summary"], { caption: string; tone: Tone }>> = {
  ok: { caption: "Copies are being made", tone: "green" },
  failing: { caption: "Storage unreachable", tone: "red" },
  attention: { caption: "Recent copies exist; restore not tested", tone: "green" },
  unprotected: { caption: "Some data areas have no recent copy", tone: "amber" },
};
const backupAttention: { caption: string; tone: Tone } = { caption: "Backup status needs review", tone: "amber" };

function BackupsTile({ backups }: { backups: BackupsState }) {
  const protectedCount = backups.volumes.filter((volume) => volume.state === "protected").length;
  const { caption, tone } = backupCaptions[backups.summary] ?? backupAttention;
  return (
    <StatTile
      icon={<DatabaseBackup size={16} />}
      label="Backups"
      value={`${protectedCount} of ${backups.volumes.length}`}
      caption={caption}
      tone={tone}
      to={{ path: "backups" }}
    />
  );
}

function certificateCaption(problems: number, nextExpiry: number | undefined): string {
  if (problems > 0) return `${problems} need attention`;
  if (nextExpiry === undefined) return "None issued";
  return `Next renewal in ${plural(nextExpiry, "day")}`;
}

function CertificatesTile({ rke2, now }: { rke2: Rke2; now: Date }) {
  const certificates = rke2.certificates ?? [];
  const problems = certificates.filter((certificate) => certState(certificate, now) !== "ok").length;
  const nextExpiry = certificates
    .map((certificate) => certificate.notAfter)
    .filter((value): value is string => Boolean(value))
    .map((value) => daysUntil(value, now))
    .sort((a, b) => a - b)[0];
  return (
    <StatTile
      icon={<ShieldCheck size={16} />}
      label="Certificates"
      value={String(certificates.length)}
      caption={certificateCaption(problems, nextExpiry)}
      tone={problems === 0 ? "green" : "amber"}
      to={{ path: "workloads", params: { focus: "certificates" } }}
    />
  );
}

export function Tiles({ report, now, backups }: { report: Report; now: Date; backups: BackupsState | null | undefined }) {
  const { rke2 } = report;
  return (
    <div className="tile-grid">
      <ServersTile rke2={rke2} />
      <AppsTile rke2={rke2} />
      <DeploymentsTile rke2={rke2} />
      <StorageTile rke2={rke2} />
      {backups && backups.summary !== "off" && <BackupsTile backups={backups} />}
      <CertificatesTile rke2={rke2} now={now} />
    </div>
  );
}
