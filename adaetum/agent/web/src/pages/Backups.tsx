import { Button, Card, Code, Flex, Select, Tabs, Text, TextField } from "@radix-ui/themes";
import { useEffect, useId, useState } from "react";
import { PageHeader } from "../components/PageHeader";
import { ConfirmDialog } from "../components/ConfirmDialog";
import { StatusBadge } from "../components/StatusBadge";
import { BackupVolume, BackupsState, DEFAULT_SYNC_SETTINGS, SYNC_INTERVALS, Schedule, SyncSettings, getDefaultRule, saveSchedules, saveSyncSettings, setDefaultRule, setVolumeMode, useBackups } from "../lib/backupsApi";
import { formatBytes } from "../lib/format";
import { Problem } from "./backups/Problem";
import { StorageCard } from "./backups/StorageCard";

// The Backups page. Stored data is copied in one of two ways, each with its own settings.
// Extra live copies on other disks can help when a disk fails, but are not backups.
const HEADLINE: Record<BackupsState["summary"], { tone: "green" | "amber" | "red" | "gray"; label: string; text: string }> = {
  off: { tone: "gray", label: "No backup storage", text: "Backup storage outside this server is not set, so stored data is not being copied on a schedule. Extra live copies on other disks can help if a disk or machine fails, but not if data is deleted or the whole server is lost." },
  failing: { tone: "red", label: "Storage unreachable", text: "Backup storage is set, but cannot be reached. No new backup can finish." },
  attention: { tone: "amber", label: "Copy overdue", text: "At least one item has a backup schedule, but its latest copy is not recent." },
  unprotected: { tone: "amber", label: "Some data not copied", text: "Backups run, but some stored data is not set to be copied on a schedule or automatically." },
  ok: { tone: "green", label: "Recent copies exist", text: "A recent copy exists for every item with a backup job. Restoring from these copies has not been tested." },
};

const VOLUME_TONE = { protected: "green", stale: "amber", unprotected: "gray" } as const;
const VOLUME_LABEL = { protected: "Recent copy exists", stale: "Copy overdue", unprotected: "Not copied" } as const;

function age(iso?: string): string {
  if (!iso) return "never";
  const hours = (Date.now() - new Date(iso).getTime()) / 3_600_000;
  if (hours < 1) return "under an hour ago";
  if (hours < 48) return `${Math.round(hours)} hours ago`;
  return `${Math.round(hours / 24)} days ago`;
}

// A wide table scrolls sideways inside its card on a narrow screen instead of being cut off.
function Scroll({ children }: { children: React.ReactNode }) {
  return <div style={{ overflowX: "auto" }}>{children}</div>;
}

export function Backups() {
  const { state, error, refresh } = useBackups();
  const header = <PageHeader title="Backups" description="How stored data is copied, and the settings for each way." />;
  if (state === null) return <>{header}<Text size="2" color="gray">This agent cannot read storage on this server, so there is nothing to show here.</Text></>;
  if (state === undefined) return <>{header}{error ? <Problem message={error} /> : <Text size="2" color="gray">Loading…</Text>}</>;
  const headline = HEADLINE[state.summary];
  return (
    <>
      {header}
      <Flex direction="column" gap="4" style={{ maxWidth: 860 }}>
        <Card size="3">
          <Flex direction="column" gap="2">
            <Flex gap="2" align="center"><Text size="3" weight="medium">Status</Text><StatusBadge tone={headline.tone}>{headline.label}</StatusBadge></Flex>
            <Text size="2" color="gray" style={{ overflowWrap: "anywhere" }}>{headline.text}</Text>
            {state.target.configured && <Text size="2" style={{ overflowWrap: "anywhere" }}>Backup storage outside this server: <Code style={{ overflowWrap: "anywhere" }}>{state.target.url}</Code>{state.target.message && !state.target.available ? ` (${state.target.message})` : ""}</Text>}
          </Flex>
        </Card>
        <Tabs.Root defaultValue="volumes">
          <Tabs.List mb="3">
            <Tabs.Trigger value="volumes">Stored data</Tabs.Trigger>
            <Tabs.Trigger value="scheduled">Scheduled backups</Tabs.Trigger>
            <Tabs.Trigger value="sync">Sync</Tabs.Trigger>
          </Tabs.List>
          <Tabs.Content value="volumes"><VolumesTab state={state} refresh={refresh} /></Tabs.Content>
          <Tabs.Content value="scheduled"><ScheduledTab state={state} refresh={refresh} /></Tabs.Content>
          <Tabs.Content value="sync"><SyncTab state={state} refresh={refresh} /></Tabs.Content>
        </Tabs.Root>
      </Flex>
    </>
  );
}

// The two ways to copy stored data are different kinds of thing, so say so where the choice is made.
function ModeExplainer() {
  return (
    <Flex gap="3" align="start" wrap="wrap" mb="3">
      <Text size="2" color="gray" style={{ flex: "1 1 240px" }}>Scheduled: makes copies at times you choose.</Text>
      <Text size="2" color="gray" style={{ flex: "1 1 240px" }}>Sync: automatically copies changes every 15 minutes.</Text>
      <details style={{ flex: "1 1 180px" }}>
        <summary>How these differ</summary>
        <Text as="p" size="2" color="gray">Scheduled copies keep only the newest few, replacing the oldest; changes since the last copy may be lost. Sync uses encryption and may lose about 15 minutes of changes. Choosing sync needs approval before it takes effect.</Text>
      </details>
    </Flex>
  );
}

// Used is what a backup actually copies; the maximum is how large the stored data may grow.
function Sizes({ volume }: { volume: BackupVolume }) {
  return <span style={{ whiteSpace: "nowrap" }}>{formatBytes(volume.usedBytes)} <Text size="1" color="gray">of {formatBytes(volume.sizeBytes)}</Text></span>;
}

function claimName(volume: BackupVolume): string {
  return volume.namespace ? `${volume.namespace}/${volume.claim ?? volume.name}` : volume.name;
}

// The choices for one volume: off, each named schedule, or sync.
function ModeOptions({ schedules }: { schedules: Schedule[] }) {
  return (
    <Select.Content>
      <Select.Item value="off">Not backed up</Select.Item>
      {schedules.map((schedule) => <Select.Item key={schedule.name} value={`schedule:${schedule.name}`}>Schedule: {schedule.name}</Select.Item>)}
      <Select.Item value="sync">Sync: keeps copying changes automatically</Select.Item>
    </Select.Content>
  );
}

function VolumesTab({ state, refresh }: { state: BackupsState; refresh: () => void }) {
  return (
    <Card size="3">
      <Flex direction="column" gap="2">
        <ModeExplainer />
        <NewVolumeRule schedules={state.schedules} />
        {state.volumes.length === 0 ? <Text size="2" color="gray">There is no stored data to show.</Text> : (
          <Scroll><table className="sizing-table">
            <thead><tr><th>Stored data</th><th>Used / max</th><th>Copy method</th><th>Status</th><th>Last copy</th></tr></thead>
            <tbody>{state.volumes.map((volume) => <VolumeRow key={volume.name} volume={volume} schedules={state.schedules} onChanged={refresh} />)}</tbody>
          </table></Scroll>
        )}
      </Flex>
    </Card>
  );
}

function VolumeRow({ volume, schedules, onChanged }: { volume: BackupVolume; schedules: Schedule[]; onChanged: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const [proposal, setProposal] = useState<string | null>(null);
  const [pendingMode, setPendingMode] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // A volume mid-change (both modes at once) shows where it is going: sync.
  const current = volume.sync ? "sync" : volume.schedule ? `schedule:${volume.schedule}` : "off";
  async function choose(mode: string) {
    setPendingMode(mode);
  }
  async function confirmMode() {
    if (!pendingMode) return;
    setError(null);
    setBusy(true);
    try {
      const result = await setVolumeMode(volume.name, pendingMode);
      setProposal(result.proposalUrl ?? null);
      onChanged();
      setPendingMode(null);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      throw err;
    } finally {
      setBusy(false);
    }
  }
  const modeName = (mode: string) => mode === "off" ? "Not backed up" : mode === "sync" ? "Sync: keeps copying changes automatically" : `Schedule: ${mode.slice("schedule:".length)}`;
  return (
    <tr>
      <td>{claimName(volume)}</td>
      <td><Sizes volume={volume} /></td>
      <td>
        <Select.Root size="1" value={current} onValueChange={choose}>
          <Select.Trigger aria-label={`Backup mode for ${volume.claim ?? volume.name}`} />
          <ModeOptions schedules={schedules} />
        </Select.Root>
        {proposal && <Text as="div" size="1"><a href={proposal} target="_blank" rel="noreferrer">Review the proposed change</a> and approve it before it takes effect (pull request).</Text>}
        {volume.mode === "both" && <Text as="div" size="1" color="gray">Changing method: waiting for the proposed change to be approved.</Text>}
        {error && <Text as="div" size="1" color="red">{error}</Text>}
        <ConfirmDialog open={pendingMode !== null} onOpenChange={(open) => { if (!open) setPendingMode(null); }} title={`Change the copy method for ${claimName(volume)}?`} description={`The method will change from ${modeName(current)} to ${pendingMode ? modeName(pendingMode) : ""}.${pendingMode === "sync" ? " This change needs approval before it takes effect." : ""}`} confirmLabel="Change method" busy={busy} onConfirm={confirmMode} />
      </td>
      <td><StatusBadge tone={VOLUME_TONE[volume.state]}>{VOLUME_LABEL[volume.state]}</StatusBadge></td>
      <td style={{ whiteSpace: "nowrap" }}>{volume.state === "unprotected" ? "—" : age(volume.sync ? volume.lastSyncAt : volume.lastBackupAt)}</td>
    </tr>
  );
}

// What happens to a volume created later. It never changes volumes that already exist, and a
// volume you chose a mode for keeps it.
function NewVolumeRule({ schedules }: { schedules: Schedule[] }) {
  const [mode, setMode] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => { getDefaultRule().then((rule) => setMode(rule?.mode ?? null)); }, []);
  if (mode === null) return null;
  async function choose(next: string) {
    setError(null);
    try {
      setMode((await setDefaultRule(next)).mode);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }
  return (
    <Flex direction="column" gap="1" mb="2">
      <Flex gap="2" align="center" wrap="wrap">
        <Text size="2">New stored data added from now on:</Text>
        <Select.Root size="1" value={mode} onValueChange={choose}>
          <Select.Trigger aria-label="Backup mode for new volumes" />
          <Select.Content>
            <Select.Item value="off">Not backed up</Select.Item>
            {schedules.map((schedule) => <Select.Item key={schedule.name} value={`schedule:${schedule.name}`}>Schedule: {schedule.name}</Select.Item>)}
            {/* A rule naming a schedule that no longer exists does nothing; say so rather than show a blank. */}
            {mode.startsWith("schedule:") && !schedules.some((schedule) => `schedule:${schedule.name}` === mode) && <Select.Item value={mode}>{mode.slice(9)} (no longer exists)</Select.Item>}
          </Select.Content>
        </Select.Root>
      </Flex>
      <Text size="1" color="gray">Applies within a minute of stored data appearing. Existing items, and any with a method you chose, are left as they are. Automatic copying is chosen per item.</Text>
      {error && <Text size="1" color="red">{error}</Text>}
    </Flex>
  );
}

// ---- Scheduled backups ----

function ScheduledTab({ state, refresh }: { state: BackupsState; refresh: () => void }) {
  const info = state.storage?.scheduled;
  const chosen = state.volumes.filter((volume) => volume.schedule);
  return (
    <Flex direction="column" gap="3">
        <Text size="2" color="gray" style={{ overflowWrap: "anywhere" }}>At each schedule below, a copy is made in the storage here. The newest few are kept and older copies are replaced. No background part of the app is needed. Choose which stored data to copy on the Stored data tab.</Text>
      <Flex gap="3" wrap="wrap">
        <Facts items={[["Items on a schedule", String(chosen.length)], ["Stored data in use", formatBytes(chosen.reduce((sum, volume) => sum + volume.usedBytes, 0))], ["Schedules", String(state.schedules.length)]]} />
      </Flex>
      <StorageCard tier="scheduled" info={info} scheduledInfo={info} onDone={refresh} />
      <SchedulesCard schedules={state.schedules} ready={state.target.configured} onDone={refresh} />
    </Flex>
  );
}

// A row of small labelled figures.
function Facts({ items }: { items: [string, string][] }) {
  return (
    <>
      {items.map(([label, value]) => (
        <Card key={label} style={{ flex: "1 1 150px" }}>
          <Text as="div" size="1" color="gray">{label}</Text>
          <Text as="div" size="4" weight="medium">{value}</Text>
        </Card>
      ))}
    </>
  );
}

// The named schedules. Saving opens a pull request, because they are declared in the repository.
function SchedulesCard({ schedules, ready, onDone }: { schedules: Schedule[]; ready: boolean; onDone: () => void }) {
  const [rows, setRows] = useState<Schedule[]>(schedules);
  // Take on a refreshed list from the agent while rendering (not in an effect), exactly when the
  // prop changes, as the effect it replaces did.
  const [seen, setSeen] = useState(schedules);
  if (seen !== schedules) {
    setSeen(schedules);
    setRows(schedules);
  }
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [proposal, setProposal] = useState<string | null>(null);
  const changed = JSON.stringify(rows.map(({ name, cron, retain }) => ({ name, cron, retain }))) !== JSON.stringify(schedules.map(({ name, cron, retain }) => ({ name, cron, retain })));
  const edit = (index: number, patch: Partial<Schedule>) => setRows(rows.map((row, at) => (at === index ? { ...row, ...patch } : row)));
  async function save() {
    setBusy(true);
    setError(null);
    try {
      setProposal((await saveSchedules(rows)).proposalUrl);
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card size="3">
      <Flex direction="column" gap="2">
      <Text size="3" weight="medium">Schedules</Text>
        <Text size="2" color="gray">Each schedule has a name, a time, and how many copies to keep. Each one becomes a choice for stored data on the Stored data tab.</Text>
        {!ready && <Text size="2" color="gray">Choose backup storage outside this server and approve the proposed change first; the first schedule comes with it (pull request).</Text>}
        {ready && (
          <>
            <Scroll><table className="sizing-table">
              <thead><tr><th>Name</th><th>When</th><th>Keep</th><th>Items</th><th /></tr></thead>
              <tbody>
                {rows.map((row, index) => (
                  <tr key={index}>
                    <td><TextField.Root size="1" value={row.name} onChange={(event) => edit(index, { name: event.target.value })} aria-label="Schedule name" style={{ width: 110 }} /></td>
                    <td><TextField.Root size="1" value={row.cron} onChange={(event) => edit(index, { cron: event.target.value })} aria-label="Schedule time" style={{ width: 150 }} /><Text as="div" size="1" color="gray">Cron expression, for example 0 3 * * * means 03:00 every day.</Text></td>
                    <td><TextField.Root size="1" type="number" min={1} max={90} value={String(row.retain)} onChange={(event) => edit(index, { retain: Number(event.target.value) })} aria-label="Backups to keep" style={{ width: 70 }} /></td>
                    <td>{row.volumes ?? 0}</td>
                    <td><Button size="1" variant="soft" color="gray" disabled={rows.length === 1 || (row.volumes ?? 0) > 0} onClick={() => setRows(rows.filter((_, at) => at !== index))}>Remove</Button></td>
                  </tr>
                ))}
              </tbody>
            </table></Scroll>
            <Flex gap="2" align="center">
              <Button size="1" variant="soft" onClick={() => setRows([...rows, { name: "", cron: "0 4 * * 0", retain: 4 }])} disabled={rows.length >= 8}>Add a schedule</Button>
              <Button size="1" loading={busy} disabled={!changed} onClick={save}>Propose schedule change</Button>
            </Flex>
            {error && <Problem message={error} />}
            {proposal && <Text size="2">Review and approve <a href={proposal} target="_blank" rel="noreferrer">the proposed change</a> before it takes effect (pull request). The table shows what is approved.</Text>}
          </>
        )}
      </Flex>
    </Card>
  );
}

// ---- Sync ----

function SyncTab({ state, refresh }: { state: BackupsState; refresh: () => void }) {
  const synced = state.volumes.filter((volume) => volume.sync);
  const pod = !state.syncInstalled ? { tone: "gray" as const, label: "Not running", text: "No stored data is set to copy automatically, so this background part of the app is not running. Choosing automatic copying needs approval before it takes effect." }
    : state.sync.desired > 0 && state.sync.ready >= state.sync.desired ? { tone: "green" as const, label: "Copying changes", text: "The background part of the app is running and copying the stored data below. Restoring from a copy has not been tested." }
    : { tone: "amber" as const, label: "Starting", text: "The automatic-copying service is installed but is not ready yet." };
  return (
    <Flex direction="column" gap="3">
      <Text size="2" color="gray">Keeps copying changes automatically at the interval below, with encryption before data leaves this server. It starts after the first item is set to copy automatically and stops when none are.</Text>
      <Card size="3">
        <Flex direction="column" gap="3">
          <Flex gap="2" align="center"><Text size="3" weight="medium">Automatic copying</Text><StatusBadge tone={pod.tone}>{pod.label}</StatusBadge></Flex>
          <Text size="2" color="gray">{pod.text}</Text>
          <Flex gap="3" wrap="wrap">
            <Facts items={[["Background parts ready", state.syncInstalled ? `${state.sync.ready} of ${state.sync.desired}` : "—"], ["Copies every", SYNC_INTERVALS.find((item) => item.minutes === (state.syncSettings ?? DEFAULT_SYNC_SETTINGS).intervalMinutes)?.label ?? "—"], ["Items copying automatically", String(synced.length)], ["Stored data in use", formatBytes(synced.reduce((sum, volume) => sum + volume.usedBytes, 0))]]} />
          </Flex>
        </Flex>
      </Card>
      <StorageCard tier="sync" info={state.storage?.sync} scheduledInfo={state.storage?.scheduled} onDone={refresh} />
      <Card size="3">
        <Flex direction="column" gap="2">
          <Text size="3" weight="medium">Items copying automatically</Text>
          {synced.length === 0 ? <Text size="2" color="gray">Nothing is set to copy automatically. Choose this method on the Stored data tab.</Text> : (
            <Scroll><table className="sizing-table">
              <thead><tr><th>Stored data</th><th>Used / max</th><th>Last copy</th></tr></thead>
              <tbody>{synced.map((volume) => <tr key={volume.name}><td>{claimName(volume)}</td><td><Sizes volume={volume} /></td><td>{age(volume.lastSyncAt)}</td></tr>)}</tbody>
            </table></Scroll>
          )}
        </Flex>
      </Card>
      <SyncSettingsCard current={state.syncSettings ?? DEFAULT_SYNC_SETTINGS} ready={synced.length > 0} onDone={refresh} />
    </Flex>
  );
}

// How often synced volumes are copied and how many copies are kept. One setting for all of them;
// saving opens a pull request, because each volume's copy job is declared in the repository.
function SyncSettingsCard({ current, ready, onDone }: { current: SyncSettings; ready: boolean; onDone: () => void }) {
  const [draft, setDraft] = useState<SyncSettings>(current);
  // Take on refreshed settings while rendering, exactly when the prop changes.
  const [seen, setSeen] = useState(current);
  if (seen !== current) {
    setSeen(current);
    setDraft(current);
  }
  const keepIds = useId();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [proposal, setProposal] = useState<string | null>(null);
  const changed = JSON.stringify(draft) !== JSON.stringify(current);
  const setCount = (key: "hourly" | "daily" | "weekly", value: string) => setDraft({ ...draft, [key]: Math.max(0, Math.min(60, Math.floor(Number(value) || 0))) });
  async function save() {
    setBusy(true);
    setError(null);
    try {
      setProposal((await saveSyncSettings(draft)).proposalUrl);
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Card size="3">
      <Flex direction="column" gap="2">
        <Text size="3" weight="medium">Copy interval and copies kept</Text>
        <Text size="2" color="gray">These settings apply to every item copying automatically. Shorter intervals mean fewer changes could be missed, but send more data. Choose how many copies to keep per hour, day, and week.</Text>
        {!ready ? <Text size="2" color="gray">Set an item to copy automatically first; these settings apply to those items.</Text> : (
          <>
            <Flex gap="3" wrap="wrap" align="end">
              <label>
                <Text as="div" size="1" color="gray">Copy every</Text>
                <Select.Root size="1" value={String(draft.intervalMinutes)} onValueChange={(value) => setDraft({ ...draft, intervalMinutes: Number(value) })}>
                  <Select.Trigger aria-label="Copy interval" />
                  <Select.Content>{SYNC_INTERVALS.map((item) => <Select.Item key={item.minutes} value={String(item.minutes)}>{item.label}</Select.Item>)}</Select.Content>
                </Select.Root>
              </label>
              {(["hourly", "daily", "weekly"] as const).map((key) => (
                <label key={key} htmlFor={`${keepIds}-${key}`}>
                  <Text as="div" size="1" color="gray">Keep {key}</Text>
                  <TextField.Root id={`${keepIds}-${key}`} size="1" type="number" min={0} max={60} value={String(draft[key])} onChange={(event) => setCount(key, event.target.value)} aria-label={`Copies to keep, ${key}`} style={{ width: 80 }} />
                </label>
              ))}
              <Button size="1" loading={busy} disabled={!changed || draft.hourly + draft.daily + draft.weekly === 0} onClick={save}>Propose copy settings</Button>
            </Flex>
            {error && <Problem message={error} />}
            {proposal && <Text size="2">Review and approve <a href={proposal} target="_blank" rel="noreferrer">the proposed change</a> before it takes effect (pull request). The page shows what is approved.</Text>}
          </>
        )}
      </Flex>
    </Card>
  );
}
