import { Box, Card, Flex, Heading, Link, Text } from "@radix-ui/themes";
import { hrefFor } from "../../app/routes";
import { StatusBadge } from "../../components/StatusBadge";
import { formatAgo, formatBytes, plural } from "../../lib/format";
import { Tone } from "../../lib/status";
import { BackupsState } from "../../lib/backupsApi";

type BackupVolume = BackupsState["volumes"][number];

const lastCopy = (volume: BackupVolume) => (volume.sync ? volume.lastSyncAt : volume.lastBackupAt);

const summaryTone: Record<string, Tone> = { failing: "red", ok: "green" };

function headlineFor(backups: BackupsState, behind: BackupVolume[], protectedCount: number): string {
  if (backups.summary === "failing") return "Backup storage can't be reached";
  if (behind.length > 0) return `${plural(behind.length, "stored data area")} has an old copy`;
  return protectedCount === backups.volumes.length ? "Every stored data area has a recent copy" : "Some stored data has no copy";
}

// The oldest and newest copy among volumes that are covered at all.
function copyRange(volumes: BackupVolume[]) {
  const copied = volumes
    .filter((volume) => volume.state !== "unprotected")
    .map((volume) => ({ volume, at: lastCopy(volume) }))
    .filter((item): item is { volume: BackupVolume; at: string } => Boolean(item.at));
  copied.sort((a, b) => new Date(a.at).getTime() - new Date(b.at).getTime());
  return { oldest: copied[0], newest: copied[copied.length - 1] };
}

function BehindList({ behind, now }: { behind: BackupVolume[]; now: Date }) {
  if (behind.length === 0) return null;
  return (
    <Box mt="3">
      {behind.slice(0, 5).map((volume) => {
        const copiedAt = lastCopy(volume);
        return (
          <Flex key={volume.name} justify="between" gap="3" py="1">
            <Text size="2" truncate>{volume.claim ?? volume.name}</Text>
            <Text size="2" color="amber">{copiedAt ? `last copied ${formatAgo(copiedAt, now)}` : "never copied"}</Text>
          </Flex>
        );
      })}
      {behind.length > 5 && <Text size="1" color="gray">and {behind.length - 5} more</Text>}
    </Box>
  );
}

// When each stored data area was last copied, and how much data that covers. The oldest copy is the
// number that matters: a server system is only as covered as its most out-of-date data area. Shown
// once a backup target exists; the Backups page has the controls.
export function BackupsCard({ backups, now }: { backups: BackupsState | null | undefined; now: Date }) {
  if (!backups || backups.summary === "off") return null;
  const { oldest, newest } = copyRange(backups.volumes);
  const protectedVolumes = backups.volumes.filter((volume) => volume.state === "protected");
  const behind = backups.volumes.filter((volume) => volume.state === "stale");
  const headline = headlineFor(backups, behind, protectedVolumes.length);
  const tone: Tone = summaryTone[backups.summary] ?? "amber";
  return (
    <Card size="3">
      <Flex justify="between" align="baseline" mb="3" wrap="wrap" gap="2">
        <Heading size="4" as="h2">Backups</Heading>
        <Flex gap="3" align="center">
          <StatusBadge tone={tone}>{headline}</StatusBadge>
          <Link href={hrefFor({ path: "backups" })} size="2">Manage</Link>
        </Flex>
      </Flex>
      <Flex gap="5" wrap="wrap">
        <Flex direction="column">
          <Text size="1" color="gray">Latest copy</Text>
          <Text size="3" weight="medium">{newest ? formatAgo(newest.at, now) : "none yet"}</Text>
        </Flex>
        <Flex direction="column">
          <Text size="1" color="gray">Oldest copy</Text>
          <Text size="3" weight="medium">{oldest ? formatAgo(oldest.at, now) : "none yet"}</Text>
          {oldest && <Text size="1" color="gray" truncate>{oldest.volume.claim ?? oldest.volume.name}</Text>}
        </Flex>
        <Flex direction="column">
          <Text size="1" color="gray">Data with recent copies</Text>
          <Text size="3" weight="medium">{formatBytes(protectedVolumes.reduce((sum, volume) => sum + volume.usedBytes, 0))}</Text>
          <Text size="1" color="gray">{protectedVolumes.length} of {backups.volumes.length} data areas</Text>
        </Flex>
      </Flex>
      <BehindList behind={behind} now={now} />
    </Card>
  );
}
