import { AlertDialog, Button, Callout, Card, Checkbox, Code, Flex, Select, Text } from "@radix-ui/themes";
import { ServerStatus } from "../lib/clusterApi";
import { ReleaseCheck, UpdateSettings, hostUpdatePreview, modeText } from "../lib/releaseApi";
import { useReleaseCard } from "./useReleaseCard";

// Checking upstream is explicit and read-only. The link opens the existing
// rehearsal-first Ansible form; it never starts a host update itself.
export function ReleaseCard({ servers, nodesError }: { servers: ServerStatus[]; nodesError?: string }) {
  const card = useReleaseCard();
  const { channel, settings, settingsError, release, error, busy, proposalURL } = card;
  return (
    <Card size="2"><Flex direction="column" gap="3">
      <Text size="2">Check the published Adaetum agent, auth and embedding release. Checking changes nothing.</Text>
      <label><Text as="div" size="2" weight="medium">Release channel</Text><Select.Root value={channel} disabled={busy} onValueChange={card.chooseChannel}><Select.Trigger /><Select.Content><Select.Item value="stable">Stable</Select.Item><Select.Item value="beta">Beta</Select.Item></Select.Content></Select.Root></label>
      {settings && <ModeSelect settings={settings} onChange={(mode) => void card.saveSettings({ mode })} />}
      {settingsError && <Callout.Root color="red" role="alert"><Callout.Text>{settingsError}</Callout.Text></Callout.Root>}
      {settings && settings.mode !== "manual" && <AutomaticStatus settings={settings} />}
      {settings?.error && settings.mode !== "manual" && <Callout.Root color="amber"><Callout.Text>{settings.error}</Callout.Text></Callout.Root>}
      <div><Button variant="soft" onClick={card.check} disabled={busy}>{busy ? "Checking…" : "Check for updates"}</Button></div>
      {error && <Callout.Root color="red" role="alert"><Callout.Text>{error}</Callout.Text></Callout.Root>}
      {release && <ReleaseDetails release={release} servers={servers} nodesError={nodesError} busy={busy} proposalURL={proposalURL} onPropose={() => card.setConfirming(true)} arch={card.arch} setArch={card.setArch} includeAuth={card.includeAuth} setIncludeAuth={card.setIncludeAuth} />}
    </Flex>
      <AlertDialog.Root open={card.confirming} onOpenChange={card.setConfirming}>
        <AlertDialog.Content maxWidth="480px">
          <AlertDialog.Title>Propose this update?</AlertDialog.Title>
          <AlertDialog.Description size="2">Create a new branch and pull request for the agent, auth and embedding images and the host agent included in new installer media. Review and merge it separately to deploy. Host agents are updated through the preview below.</AlertDialog.Description>
          <Flex gap="3" mt="4" justify="end"><Button variant="soft" color="gray" onClick={() => card.setConfirming(false)}>Cancel</Button><Button disabled={busy} onClick={card.propose}>{busy ? "Creating…" : "Create pull request"}</Button></Flex>
        </AlertDialog.Content>
      </AlertDialog.Root>
    </Card>
  );
}

function ModeSelect({ settings, onChange }: { settings: UpdateSettings; onChange: (mode: UpdateSettings["mode"]) => void }) {
  return (
    <label><Text as="div" size="2" weight="medium">Updates</Text>
      <Select.Root value={settings.mode} onValueChange={(value) => onChange(value as UpdateSettings["mode"])}><Select.Trigger /><Select.Content>
        <Select.Item value="manual">Manual</Select.Item><Select.Item value="notify">Notify me</Select.Item><Select.Item value="auto">Automatic proposals</Select.Item>
      </Select.Content></Select.Root>
      <Text as="div" size="1" color="gray" mt="1">{modeText[settings.mode]}</Text>
    </label>
  );
}

function automaticOutcome(settings: UpdateSettings) {
  if (settings.updateAvailable) return `Update ${settings.latest} is available. `;
  return settings.checkedAt && !settings.error ? "You are up to date. " : "";
}

function AutomaticStatus({ settings }: { settings: UpdateSettings }) {
  return (
    <Text size="2" color="gray">
      {settings.checkedAt ? `Last automatic check ${new Date(settings.checkedAt).toLocaleString()}. ` : "Not checked yet. "}
      {automaticOutcome(settings)}
      {settings.proposal && <><a href={settings.proposal.url}>Pull request for {settings.proposal.version}</a>.</>}
    </Text>
  );
}

function ReleaseDetails({ release, servers, nodesError, busy, proposalURL, onPropose, arch, setArch, includeAuth, setIncludeAuth }: { release: ReleaseCheck; servers: ServerStatus[]; nodesError?: string; busy: boolean; proposalURL: string; onPropose: () => void; arch: string; setArch: (arch: string) => void; includeAuth: boolean; setIncludeAuth: (value: boolean) => void }) {
  const eligible = servers.filter((server) => server.status !== "stale").map((server) => server.server);
  return (
    <>
      <Text size="2">Running: {release.current}. Latest release: {release.release.version}{release.updateAvailable ? " — an update is available." : "."}</Text>
      <Text size="2" color="gray">The cluster images are pinned in GitOps. Create a pull request to review the three image updates; nothing is deployed until it is merged.</Text>
      {Object.entries(release.release.images).map(([name, image]) => <Text size="1" key={name}><strong>{name}</strong> <Code>{image}</Code></Text>)}
      <label><Text as="div" size="2" weight="medium">Host architecture</Text>
        <Select.Root value={arch} onValueChange={setArch}><Select.Trigger /><Select.Content>
          <Select.Item value="amd64">x86-64</Select.Item><Select.Item value="arm64">ARM64</Select.Item>
        </Select.Content></Select.Root>
      </label>
      <Text as="label" size="2"><Flex gap="2"><Checkbox checked={includeAuth} onCheckedChange={(checked) => setIncludeAuth(checked === true)} /> Include the host authentication service</Flex></Text>
      <Text size="2" weight="medium">Required order: update host agents and their sign-in service first, then update the cluster.</Text>
      <Text size="2" color="gray">Older sign-in replicas reject the newer account snapshot. Include the host sign-in service when the cluster release updates sign-in; keep it selected for the host step before deploying that cluster release.</Text>
      <Text size="1" color="gray">The host preview updates the host agent, plus the host sign-in service when selected. Select the architecture shared by the chosen servers. The next page starts in preview mode and lets you edit the server list.</Text>
      {servers.filter((server) => server.status === "stale").map((server) => (
        <Text size="1" color="amber" key={server.server}>
          Excluded as stale: {server.server}; last heard {server.lastSeen ? new Date(server.lastSeen).toLocaleString() : "unknown"}; version {server.version || "unknown"}.
        </Text>
      ))}
      <Text size="2" color="amber">Wait to update the cluster until every required host is reachable and on the same version.</Text>
      {nodesError || eligible.length === 0 ? <Text size="2" color="gray">A current cluster server list is needed to prepare a host update.</Text> :
        <div><Button asChild><a href={hostUpdatePreview(release, arch, includeAuth, eligible)}>Preview host update</a></Button></div>}
      <Text size="1" color="gray">After the run, check the version shown for each server. Rolling back is a separate reviewed change.</Text>
      {proposalURL ? <Text size="2"><a href={proposalURL}>Open the cluster update pull request</a></Text> : <div><Button variant="soft" disabled={busy} onClick={onPropose}>Propose cluster update</Button></div>}
    </>
  );
}
